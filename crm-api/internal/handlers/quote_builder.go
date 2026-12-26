package handlers

import (
	"encoding/json"
	"errors"
	"g4s-crm/api/internal/middleware"
	"g4s-crm/api/internal/models"
	"g4s-crm/api/pkg/response"
	"g4s-crm/api/pkg/seqgen"
	v "g4s-crm/api/pkg/validator"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type builderRow struct {
	SupplierQuoteItemID *uuid.UUID `json:"supplierQuoteItemId"`
	ID                  string     `json:"id"`
	RowType             string     `json:"rowType" validate:"required,oneof=item heading comment subtotal discount"`
	Source              string     `json:"source" validate:"required,oneof=product service recurring write-in"`
	ProductID           *uuid.UUID `json:"productId"`
	ServiceID           *uuid.UUID `json:"serviceId"`
	RecurringServiceID  *uuid.UUID `json:"recurringServiceId"`
	SKU                 string     `json:"sku" validate:"max=100"`
	Description         string     `json:"description" validate:"max=2000"`
	Manufacturer        string     `json:"manufacturer" validate:"max=255"`
	StockAvailable      *int       `json:"stockAvailable"`
	LeadTimeDays        *int       `json:"leadTimeDays"`
	Quantity            float64    `json:"quantity" validate:"gte=0,lte=1000000"`
	Multiplier          float64    `json:"multiplier" validate:"gt=0,lte=1000000"`
	UnitCost            float64    `json:"unitCost" validate:"gte=0,lte=1000000000"`
	UnitPrice           float64    `json:"unitPrice" validate:"gte=0,lte=1000000000"`
	DiscountPercent     float64    `json:"discountPercent" validate:"gte=0,lte=100"`
	IsOptional          bool       `json:"isOptional"`
	IsSelected          bool       `json:"isSelected"`
	IsPrintable         bool       `json:"isPrintable"`
	HeadingText         string     `json:"headingText" validate:"max=2000"`
	CommentText         string     `json:"commentText" validate:"max=20000"`
	RateType            string     `json:"rateType" validate:"max=100"`
	BillingCycle        string     `json:"billingCycle" validate:"max=100"`
	SiteID              *uuid.UUID `json:"siteId"`
	FulfilmentSource    *string    `json:"fulfilmentSource" validate:"omitempty,oneof=stock purchase service"`
}

var errStaleQuote = errors.New("quote changed")

func (h *QuoteHandler) SaveBuilder(c *gin.Context) {
	var req struct {
		Appendices       *[]appendixInput    `json:"appendices" validate:"omitempty,max=20,dive"`
		LockVersion      int                 `json:"lockVersion" validate:"required,gt=0"`
		CustomerID       uuid.UUID           `json:"customerId" validate:"required"`
		OpportunityID    *uuid.UUID          `json:"opportunityId"`
		Currency         models.Currency     `json:"currency" validate:"required,oneof=SAR USD"`
		ValidUntil       *string             `json:"validUntil"`
		DiscountPercent  float64             `json:"discountPercent" validate:"gte=0,lte=100"`
		VATPercent       float64             `json:"vatPercent" validate:"gte=0,lte=100"`
		Notes            string              `json:"notes" validate:"max=20000"`
		PurchasingNotes  string              `json:"purchasingNotes" validate:"max=20000"`
		StatementOfWork  string              `json:"statementOfWork" validate:"max=20000"`
		InternalNotes    string              `json:"internalNotes" validate:"max=20000"`
		PaymentTerms     string              `json:"paymentTerms" validate:"max=20000"`
		DeliveryTerms    string              `json:"deliveryTerms" validate:"max=20000"`
		IntroductionText string              `json:"introductionText" validate:"max=20000"`
		ClosingText      string              `json:"closingText" validate:"max=20000"`
		SoldTo           models.QuoteAddress `json:"soldTo"`
		ShipTo           models.QuoteAddress `json:"shipTo"`
		Rows             []builderRow        `json:"rows" validate:"max=1000,dive"`
		// Absent leaves the price book as it is; null means standard pricing.
		PriceBookID json.RawMessage `json:"priceBookId"`
		TeamID      json.RawMessage `json:"teamId"`
	}
	if !v.BindStrict(c, &req) {
		return
	}
	date, err := parseDate(req.ValidUntil)
	if err != nil {
		apiError(c, err)
		return
	}
	changeBook := len(req.PriceBookID) > 0
	var priceBookID *uuid.UUID
	if changeBook && string(req.PriceBookID) != "null" {
		var id uuid.UUID
		if err := json.Unmarshal(req.PriceBookID, &id); err != nil {
			response.BadRequest(c, "Invalid price book")
			return
		}
		priceBookID = &id
	}
	var quote models.Quote
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&quote, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if !quote.IsCurrent {
			return errQuoteSuperseded
		}
		if quote.Status != models.QuoteStatusDraft {
			return errQuoteState
		}
		if quote.LockVersion != req.LockVersion {
			return errStaleQuote
		}
		// The quote is bound to its job and customer; the builder cannot move it.
		if req.CustomerID != quote.CustomerID {
			return invalid("A quote cannot move to another customer")
		}
		if req.OpportunityID != nil && (quote.OpportunityID == nil || *req.OpportunityID != *quote.OpportunityID) {
			return invalid("A quote cannot move to another opportunity")
		}
		if req.Currency != quote.Currency {
			return invalid("Change the currency with the currency switch, so prices are converted at a pinned rate")
		}
		if len(req.TeamID) > 0 {
			var teamID *uuid.UUID
			if err := json.Unmarshal(req.TeamID, &teamID); err != nil {
				return invalid("Invalid team")
			}
			if quote.TeamID != nil && teamID == nil && middleware.GetCurrentUserRole(c) != models.RoleAdmin {
				return errQuotePermission
			}
			if err := validateQuoteTeam(tx, c, teamID); err != nil {
				return err
			}
			quote.TeamID = teamID
		}
		if !middleware.Can(c, "quotes:pricing") && (req.DiscountPercent != quote.DiscountPercent || req.VATPercent != quote.VATPercent || (changeBook && !sameID(quote.PriceBookID, priceBookID))) {
			return errQuotePermission
		}
		// A list is checked when it is chosen or when items are added from it, so
		// a quote already priced from a list that has since expired still saves.
		if changeBook && !sameID(quote.PriceBookID, priceBookID) {
			if err := eligiblePriceBook(tx, priceBookID, quote.CustomerID, quote.OpportunityID, quote.ContractID); err != nil {
				return err
			}
			quote.PriceBookID = priceBookID
		}
		bookChecked := false
		allowedSites, err := quoteSites(tx, &quote)
		if err != nil {
			return err
		}
		if req.Appendices != nil && !middleware.Can(c, "quotes:documents") {
			var current []models.QuoteAppendix
			if err := tx.Where("quote_id = ?", quote.ID).Order("sort_order ASC").Find(&current).Error; err != nil {
				return err
			}
			if len(current) != len(*req.Appendices) {
				return errQuotePermission
			}
			for i, item := range *req.Appendices {
				if current[i].DocumentVersionID != item.DocumentVersionID || current[i].Label != item.Label {
					return errQuotePermission
				}
			}
		}
		if req.Appendices != nil {
			if err := replaceAppendices(tx, c, &quote, *req.Appendices); err != nil {
				return err
			}
		}
		var previous []models.QuoteLineItem
		if err := tx.Where("quote_id = ?", quote.ID).Find(&previous).Error; err != nil {
			return err
		}
		oldRows := map[string]models.QuoteLineItem{}
		for _, row := range previous {
			oldRows[row.ID.String()] = row
		}
		lines := []models.QuoteLineItem{}
		for index, row := range req.Rows {
			if row.RowType == "item" && (row.Quantity <= 0 || row.Description == "") {
				return invalid("Item rows need a description and positive quantity")
			}
			if (row.Source != "product" && row.ProductID != nil) || (row.Source != "service" && row.ServiceID != nil) || (row.Source != "recurring" && row.RecurringServiceID != nil) {
				return invalid("Catalog reference must match the row source")
			}
			if err := optionalExists(tx, &models.Product{}, row.ProductID); err != nil {
				return err
			}
			if err := optionalExists(tx, &models.CatalogService{}, row.ServiceID); err != nil {
				return err
			}
			if err := optionalExists(tx, &models.RecurringService{}, row.RecurringServiceID); err != nil {
				return err
			}
			if row.SiteID != nil && !allowedSites[*row.SiteID] {
				return invalid("A line names a site this job does not cover")
			}
			category := models.QuoteLineMaterials
			if row.Source == "service" {
				category = models.QuoteLineManpower
			} else if row.Source != "product" {
				category = models.QuoteLineMiscellaneous
			}
			line := models.QuoteLineItem{SupplierQuoteItemID: row.SupplierQuoteItemID, QuoteID: quote.ID, Category: category, RowType: row.RowType, Source: row.Source, ProductID: row.ProductID, ServiceID: row.ServiceID, RecurringServiceID: row.RecurringServiceID, SKU: row.SKU, Description: row.Description, ManufacturerName: row.Manufacturer, Quantity: row.Quantity, Multiplier: row.Multiplier, UnitCost: row.UnitCost, UnitPrice: row.UnitPrice, DiscountPercent: row.DiscountPercent, IsOptional: row.IsOptional, IsSelected: row.IsSelected, IsPrintable: row.IsPrintable, HeadingText: row.HeadingText, CommentText: row.CommentText, RateType: row.RateType, BillingCycle: row.BillingCycle, LeadTimeDays: row.LeadTimeDays, SortOrder: index, SiteID: row.SiteID, FulfilmentSource: row.FulfilmentSource}
			old, exists := oldRows[row.ID]
			sameItem := exists && old.Source == row.Source && sameID(old.ProductID, row.ProductID) && sameID(old.ServiceID, row.ServiceID) && sameID(old.RecurringServiceID, row.RecurringServiceID)
			if sameItem {
				line.ID = old.ID
				line.OriginLineID = old.OriginLineID
				// Cost is a snapshot. Editing selling price or margin never changes it.
				line.UnitCost = old.UnitCost
				line.SupplierQuoteItemID = old.SupplierQuoteItemID
				if !middleware.Can(c, "quotes:pricing") && (line.UnitPrice != old.UnitPrice || line.DiscountPercent != old.DiscountPercent) {
					return errQuotePermission
				}
			} else if row.RowType == "item" {
				if !bookChecked {
					if err := eligiblePriceBook(tx, quote.PriceBookID, quote.CustomerID, quote.OpportunityID, quote.ContractID); err != nil {
						return err
					}
					bookChecked = true
				}
				if err := validateBookItem(tx, quote.PriceBookID, row.Source, row.ProductID, row.ServiceID, row.RecurringServiceID); err != nil {
					return err
				}
				if !middleware.Can(c, "quotes:view-margins") || !middleware.Can(c, "quotes:pricing") {
					cost, price, err := quoteCatalogPrice(tx, &quote, &line)
					if err != nil {
						return err
					}
					line.UnitCost = cost
					if !middleware.Can(c, "quotes:pricing") {
						line.UnitPrice = price
						line.DiscountPercent = 0
					}
				}
			}
			if row.RowType == "item" && !sameItem && row.SupplierQuoteItemID != nil {
				if !middleware.Can(c, "quotes:pricing") || !middleware.Can(c, "quotes:view-margins") {
					return errQuotePermission
				}
				var item models.SupplierQuoteItem
				if err := tx.First(&item, "id = ?", row.SupplierQuoteItemID).Error; err != nil {
					return invalid("Supplier line no longer exists; choose a current offer")
				}
				if !sameID(item.ProductID, row.ProductID) || row.ProductID == nil {
					return invalid("Supplier offer does not match this product")
				}
				var supplier models.SupplierQuote
				if err := tx.First(&supplier, "id = ? AND source_quote_id IN (SELECT id FROM quotes WHERE quote_number = ? AND deleted_at IS NULL)", item.SupplierQuoteID, quote.QuoteNumber).Error; err != nil {
					return invalid("Link the supplier quotation to this job first")
				}
				rate := 1.0
				if supplier.Currency != models.CurrencySAR {
					var fx models.ExchangeRate
					if err := tx.Where("from_currency = ? AND to_currency = 'SAR'", supplier.Currency).First(&fx).Error; err != nil {
						return invalid("Add an exchange rate for the supplier currency first")
					}
					rate = fx.CurrentRate
				}
				line.UnitCost = models.RoundMoney(item.UnitCost * rate / quote.FXRate)
			}
			line.Calculate()
			lines = append(lines, line)
		}
		if err := applyFixedPrices(tx, &quote, lines); err != nil {
			return err
		}
		if err := tx.Where("quote_id = ?", quote.ID).Unscoped().Delete(&models.QuoteLineItem{}).Error; err != nil {
			return err
		}
		// Explicit field selection preserves false optional/print flags despite GORM defaults.
		for i := range lines {
			selected, printable := lines[i].IsSelected, lines[i].IsPrintable
			if err := tx.Create(&lines[i]).Error; err != nil {
				return err
			}
			if err := tx.Model(&lines[i]).Updates(map[string]any{"is_selected": selected, "is_printable": printable}).Error; err != nil {
				return err
			}
			lines[i].IsSelected = selected
			lines[i].IsPrintable = printable
		}
		quote.ValidUntil = date
		quote.DiscountPercent = req.DiscountPercent
		quote.VATPercent = req.VATPercent
		quote.Notes = req.Notes
		quote.InternalNotes = req.InternalNotes
		quote.PurchasingNotes = req.PurchasingNotes
		quote.StatementOfWork = req.StatementOfWork
		quote.PaymentTerms = req.PaymentTerms
		quote.DeliveryTerms = req.DeliveryTerms
		quote.IntroductionText = req.IntroductionText
		quote.ClosingText = req.ClosingText
		quote.SoldTo = req.SoldTo
		quote.ShipTo = req.ShipTo
		quote.LineItems = lines
		quote.LockVersion++
		quote.Recalculate()
		if err := tx.Omit(clause.Associations).Save(&quote).Error; err != nil {
			return err
		}
		return recordActivity(tx, c, "quote", quote.ID, "saved builder")
	})
	if errors.Is(err, errQuoteSuperseded) {
		response.UnprocessableEntity(c, "This version is superseded and read-only; edit the current version")
		return
	}
	if errors.Is(err, errQuoteState) {
		response.UnprocessableEntity(c, "Only draft quotes can be edited")
		return
	}
	if errors.Is(err, errStaleQuote) {
		response.Conflict(c, "Quote changed in another session; reload before saving")
		return
	}
	if err != nil {
		apiError(c, err)
		return
	}
	h.Get(c)
}
func (h *QuoteHandler) ConvertToContract(c *gin.Context) {
	var req struct {
		Title     string              `json:"title" validate:"required,max=255"`
		Type      models.ContractType `json:"type" validate:"required,oneof=sales maintenance service project subscription"`
		StartDate string              `json:"startDate" validate:"required,datetime=2006-01-02"`
		EndDate   string              `json:"endDate" validate:"required,datetime=2006-01-02"`
		Terms     string              `json:"terms" validate:"max=20000"`
	}
	if !v.BindStrict(c, &req) {
		return
	}
	start, _ := time.Parse("2006-01-02", req.StartDate)
	end, _ := time.Parse("2006-01-02", req.EndDate)
	if !end.After(start) {
		response.BadRequest(c, "End date must be after start date")
		return
	}
	var result models.Contract
	reused := false
	err := h.db.Transaction(func(tx *gorm.DB) error {
		var quote models.Quote
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&quote, "id = ?", c.Param("id")).Error; err != nil {
			return err
		}
		if quote.Status != models.QuoteStatusAccepted {
			return errQuoteState
		}
		// One contract per quote number: a revised sale keeps the contract its
		// first accepted version was converted into.
		err := tx.Where("quote_id IN (SELECT id FROM quotes WHERE quote_number = ?)", quote.QuoteNumber).Order("created_at").First(&result).Error
		if err == nil {
			reused = true
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		sale, err := saleFor(tx, quote.QuoteNumber)
		if err != nil {
			return err
		}
		if sale != nil && sale.ID != quote.ID {
			return invalid("A later version of this quote has been accepted; convert that version")
		}
		number, err := seqgen.NextNumber(tx, "contract")
		if err != nil {
			return err
		}
		result = models.Contract{Currency: quote.Currency, ContractNumber: number, Title: req.Title, CustomerID: quote.CustomerID, QuoteID: &quote.ID, Type: req.Type, Status: models.ContractStatusDraft, StartDate: &start, EndDate: &end, Value: quote.Total, Terms: req.Terms}
		if err := tx.Create(&result).Error; err != nil {
			return err
		}
		return recordActivity(tx, c, "contract", result.ID, "created from "+quote.QuoteNumber)
	})
	if errors.Is(err, errQuoteState) {
		response.UnprocessableEntity(c, "Only accepted quotes can become contracts")
		return
	}
	if err != nil {
		apiError(c, err)
		return
	}
	if reused {
		response.OK(c, result)
	} else {
		response.Created(c, result)
	}
}
