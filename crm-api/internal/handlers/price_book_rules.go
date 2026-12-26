package handlers

import (
	"fmt"
	"strings"
	"time"

	"g4s-crm/api/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// quoteProject is the job a quote prices: its opportunity, or, for a quote
// raised inside a contract, the job that contract (or the one it renewed) was
// signed for.
func quoteProject(tx *gorm.DB, opportunityID, contractID *uuid.UUID) (*uuid.UUID, error) {
	if opportunityID != nil || contractID == nil {
		return opportunityID, nil
	}
	var ids []uuid.UUID
	err := tx.Raw(`WITH RECURSIVE chain AS (
		SELECT id, quote_id, renewed_from_id FROM contracts WHERE id = ?
		UNION SELECT c.id, c.quote_id, c.renewed_from_id FROM contracts c JOIN chain ON c.id = chain.renewed_from_id)
		SELECT quotes.opportunity_id FROM chain JOIN quotes ON quotes.id = chain.quote_id WHERE quotes.opportunity_id IS NOT NULL LIMIT 1`, contractID).Scan(&ids).Error
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return &ids[0], nil
}

// eligiblePriceBook says whether a quote may be priced from a list, and why not.
func eligiblePriceBook(tx *gorm.DB, id *uuid.UUID, customerID uuid.UUID, opportunityID, contractID *uuid.UUID) error {
	if id == nil {
		return nil
	}
	var book models.PriceBook
	if err := tx.Preload("Opportunity").First(&book, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return invalid("That price book no longer exists")
		}
		return err
	}
	today := time.Now().Truncate(24 * time.Hour)
	switch {
	case !book.IsActive:
		return invalid(fmt.Sprintf("Price book “%s” is not active", book.Name))
	case book.ValidFrom != nil && book.ValidFrom.After(today):
		return invalid(fmt.Sprintf("Price book “%s” is not in force until %s", book.Name, book.ValidFrom.Format("2006-01-02")))
	case book.ValidTo != nil && book.ValidTo.Before(today):
		return invalid(fmt.Sprintf("Price book “%s” expired on %s", book.Name, book.ValidTo.Format("2006-01-02")))
	case book.CustomerID != nil && *book.CustomerID != customerID:
		return invalid(fmt.Sprintf("Price book “%s” belongs to another customer", book.Name))
	}
	if book.OpportunityID == nil {
		return nil
	}
	project, err := quoteProject(tx, opportunityID, contractID)
	if err != nil {
		return err
	}
	if !sameID(project, book.OpportunityID) {
		name := "another project"
		if book.Opportunity != nil {
			name = book.Opportunity.OpportunityNumber
		}
		return invalid(fmt.Sprintf("Price book “%s” is fixed for %s and cannot price another project", book.Name, name))
	}
	return nil
}

func itemKey(kind string, id uuid.UUID) string { return kind + ":" + id.String() }

// applyFixedPrices puts the project's fixed prices on every line the list
// covers and clears line discounts. The server is the authority here, so a
// fixed price holds whatever a client sends. Lines the list does not cover,
// such as items quoted before the list was chosen, are left alone.
func applyFixedPrices(tx *gorm.DB, quote *models.Quote, lines []models.QuoteLineItem) error {
	if quote.PriceBookID == nil {
		return nil
	}
	var book models.PriceBook
	if err := tx.Preload("Entries").First(&book, "id = ?", quote.PriceBookID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		return err
	}
	if book.OpportunityID == nil {
		return nil
	}
	project, err := quoteProject(tx, quote.OpportunityID, quote.ContractID)
	if err != nil {
		return err
	}
	if !sameID(project, book.OpportunityID) {
		return nil
	}
	prices := map[string]float64{}
	for _, entry := range book.Entries {
		if id := entry.ItemID(); id != nil {
			prices[itemKey(entry.Kind, *id)] = entry.CustomPrice
		}
	}
	for i := range lines {
		line := &lines[i]
		id := line.ItemID()
		if id == nil || (line.RowType != "" && line.RowType != "item") {
			continue
		}
		price, ok := prices[itemKey(line.Source, *id)]
		if !ok {
			continue
		}
		if quote.Currency != models.CurrencySAR && quote.Currency != "" {
			price = models.RoundMoney(price / quote.FXRate)
		}
		line.UnitPrice = price
		line.DiscountPercent = 0
		line.Calculate()
	}
	return nil
}

// bindProject ties a price book to one project and takes its customer. A list
// that drafts of other jobs are being priced from cannot be taken from them.
func bindProject(tx *gorm.DB, book *models.PriceBook) error {
	if book.OpportunityID == nil {
		return nil
	}
	var opportunity models.Opportunity
	if err := tx.First(&opportunity, "id = ?", book.OpportunityID).Error; err != nil {
		return invalid("The project does not exist")
	}
	book.CustomerID = &opportunity.CustomerID
	if book.ID == uuid.Nil {
		return nil
	}
	var drafts []models.Quote
	if err := tx.Where("price_book_id = ? AND is_current AND status = ?", book.ID, models.QuoteStatusDraft).Order("quote_number").Find(&drafts).Error; err != nil {
		return err
	}
	for _, quote := range drafts {
		project, err := quoteProject(tx, quote.OpportunityID, quote.ContractID)
		if err != nil {
			return err
		}
		if !sameID(project, book.OpportunityID) {
			return invalid(fmt.Sprintf("Draft %s for another project is priced from this list; change its price book first", quote.QuoteNumber))
		}
	}
	return nil
}

type kitInput struct {
	Name  string `json:"name" validate:"required,max=200"`
	Items []struct {
		Kind     string    `json:"kind" validate:"required,oneof=product service recurring"`
		ItemID   uuid.UUID `json:"itemId" validate:"required"`
		Quantity float64   `json:"quantity" validate:"gte=0.01,lte=1000000"`
	} `json:"items" validate:"required,min=1,max=200,dive"`
}

// replaceKits writes the book's kits as given.
func replaceKits(tx *gorm.DB, bookID uuid.UUID, kits []kitInput) error {
	if err := tx.Where("price_book_id = ?", bookID).Delete(&models.PriceBookKit{}).Error; err != nil {
		return err
	}
	names := map[string]bool{}
	for index, input := range kits {
		name := strings.Join(strings.Fields(input.Name), " ")
		if name == "" {
			return invalid("Give every kit a name")
		}
		if names[strings.ToLower(name)] {
			return invalid(fmt.Sprintf("Two kits are named “%s”", name))
		}
		names[strings.ToLower(name)] = true
		kit := models.PriceBookKit{PriceBookID: bookID, Name: name, SortOrder: index}
		seen := map[string]bool{}
		for order, item := range input.Items {
			key := itemKey(item.Kind, item.ItemID)
			if seen[key] {
				return invalid(fmt.Sprintf("Kit “%s” lists an item twice; raise its quantity instead", name))
			}
			seen[key] = true
			id := item.ItemID
			row := models.PriceBookKitItem{Kind: item.Kind, Quantity: item.Quantity, SortOrder: order}
			switch item.Kind {
			case "product":
				row.ProductID = &id
			case "service":
				row.ServiceID = &id
			case "recurring":
				row.RecurringServiceID = &id
			}
			kit.Items = append(kit.Items, row)
		}
		if err := tx.Create(&kit).Error; err != nil {
			return err
		}
	}
	return nil
}

// checkKits keeps every kit priced: an item cannot leave the list while a kit
// still contains it.
func checkKits(tx *gorm.DB, bookID uuid.UUID) error {
	var names []string
	if err := tx.Raw(`SELECT DISTINCT kit.name FROM price_book_kits kit JOIN price_book_kit_items item ON item.kit_id = kit.id
		WHERE kit.price_book_id = ? AND NOT EXISTS (SELECT 1 FROM price_book_entries entry
			WHERE entry.price_book_id = kit.price_book_id AND entry.deleted_at IS NULL AND entry.kind = item.kind
			AND COALESCE(entry.product_id, entry.service_id, entry.recurring_service_id) = COALESCE(item.product_id, item.service_id, item.recurring_service_id))
		ORDER BY kit.name`, bookID).Scan(&names).Error; err != nil {
		return err
	}
	if len(names) > 0 {
		return invalid(fmt.Sprintf("Kit “%s” contains an item that is not in this price list; take it out of the kit first", strings.Join(names, "”, “")))
	}
	return nil
}

// bookDetail loads everything a price book shows.
func bookDetail(db *gorm.DB) *gorm.DB {
	return db.Preload("Entries.Product").Preload("Entries.Service").Preload("Entries.RecurringService").Preload("Customer").Preload("Opportunity").
		Preload("Kits", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order") }).
		Preload("Kits.Items", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order") })
}
