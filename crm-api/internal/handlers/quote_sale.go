package handlers

import (
	"fmt"
	"sort"

	"g4s-crm/api/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// An accepted quote can be revised, so one quote number may hold several
// accepted versions over its life. The newest is the sale: revenue, purchasing
// and price history read that one, and it stands until a later version is
// accepted in its place.
const isSale = `quotes.status = 'accepted' AND NOT EXISTS (SELECT 1 FROM quotes newer
	WHERE newer.quote_number = quotes.quote_number AND newer.status = 'accepted' AND newer.deleted_at IS NULL AND newer.version > quotes.version)`

// hasSale is true for any version of a quote number that has been accepted.
const hasSale = `EXISTS (SELECT 1 FROM quotes sold WHERE sold.quote_number = quotes.quote_number AND sold.status = 'accepted' AND sold.deleted_at IS NULL)`

// saleFor returns the accepted version in force for a quote number, or nil.
func saleFor(tx *gorm.DB, number string) (*models.Quote, error) {
	var sale models.Quote
	err := tx.Where("quote_number = ? AND status = ?", number, models.QuoteStatusAccepted).Order("version DESC").First(&sale).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &sale, err
}

// markAccepted fills AcceptedVersion on revisions whose sale is an older version.
func markAccepted(db *gorm.DB, quotes []models.Quote) error {
	numbers := []string{}
	for _, quote := range quotes {
		if quote.Status != models.QuoteStatusAccepted && quote.Version > 1 {
			numbers = append(numbers, quote.QuoteNumber)
		}
	}
	if len(numbers) == 0 {
		return nil
	}
	var found []struct {
		QuoteNumber string
		Version     int
	}
	if err := db.Model(&models.Quote{}).Select("quote_number, MAX(version) AS version").Where("quote_number IN ? AND status = ?", numbers, models.QuoteStatusAccepted).Group("quote_number").Scan(&found).Error; err != nil {
		return err
	}
	versions := map[string]int{}
	for _, row := range found {
		versions[row.QuoteNumber] = row.Version
	}
	for i := range quotes {
		if version, ok := versions[quotes[i].QuoteNumber]; ok && quotes[i].Status != models.QuoteStatusAccepted {
			quotes[i].AcceptedVersion = &version
		}
	}
	return nil
}

func lineOrigin(line models.QuoteLineItem) uuid.UUID {
	if line.OriginLineID != nil {
		return *line.OriginLineID
	}
	return line.ID
}

// takesGoods reports whether stock and orders can be committed to a line.
func takesGoods(line models.QuoteLineItem) bool {
	return line.ProductID != nil && (line.RowType == "" || line.RowType == "item") && (!line.IsOptional || line.IsSelected) &&
		(line.FulfilmentSource == nil || *line.FulfilmentSource != "service")
}

// matchLines pairs each line of the sale with the line that replaces it: the
// one copied from it, or, when that was deleted and typed in again, the only
// remaining line for the same product.
func matchLines(old, next []models.QuoteLineItem) map[uuid.UUID]models.QuoteLineItem {
	matched, taken := map[uuid.UUID]models.QuoteLineItem{}, map[uuid.UUID]bool{}
	byOrigin := map[uuid.UUID]models.QuoteLineItem{}
	for _, line := range next {
		if takesGoods(line) {
			byOrigin[lineOrigin(line)] = line
		}
	}
	for _, line := range old {
		if to, ok := byOrigin[lineOrigin(line)]; ok && sameID(to.ProductID, line.ProductID) {
			matched[line.ID] = to
			taken[to.ID] = true
		}
	}
	for _, line := range old {
		if _, ok := matched[line.ID]; ok || line.ProductID == nil {
			continue
		}
		var only *models.QuoteLineItem
		count := 0
		for i := range next {
			if takesGoods(next[i]) && !taken[next[i].ID] && sameID(next[i].ProductID, line.ProductID) {
				only = &next[i]
				count++
			}
		}
		if count == 1 {
			matched[line.ID] = *only
			taken[only.ID] = true
		}
	}
	return matched
}

// checkCommitments refuses a revision that drops or cuts a line below what is
// already held in stock or on order for it, naming what has to be freed first.
func checkCommitments(tx *gorm.DB, old []models.QuoteLineItem, matched map[uuid.UUID]models.QuoteLineItem) error {
	for _, line := range old {
		if line.ProductID == nil {
			continue
		}
		held, outstanding, err := lineCommitted(tx, line.ID, uuid.Nil)
		if err != nil {
			return err
		}
		needed := 0
		if to, ok := matched[line.ID]; ok {
			needed = lineNeed(to)
		}
		if held+outstanding > needed {
			return invalid(fmt.Sprintf("“%s” already has %d units held or on order, but this version needs %d. Release the stock or cancel the order first, or keep the quantity", line.Description, held+outstanding, needed))
		}
	}
	return nil
}

// checkRevisedSale is the same check without moving anything, so the problem
// shows when the revision is submitted rather than when the customer accepts.
func checkRevisedSale(tx *gorm.DB, quote *models.Quote) error {
	sale, err := saleFor(tx, quote.QuoteNumber)
	if err != nil || sale == nil || sale.ID == quote.ID {
		return err
	}
	var old []models.QuoteLineItem
	if err := tx.Where("quote_id = ?", sale.ID).Find(&old).Error; err != nil {
		return err
	}
	return checkCommitments(tx, old, matchLines(old, quote.LineItems))
}

// replaceSale moves the stock holds and orders of the version in force onto the
// revision being accepted, so nothing already bought for the job is bought
// again. It runs before the revision's status changes.
func replaceSale(tx *gorm.DB, quote *models.Quote) error {
	sale, err := saleFor(tx, quote.QuoteNumber)
	if err != nil || sale == nil || sale.ID == quote.ID {
		return err
	}
	var old []models.QuoteLineItem
	if err := tx.Where("quote_id = ?", sale.ID).Find(&old).Error; err != nil {
		return err
	}
	// The same product locks buyers and storekeepers take, in the same order.
	products := map[string]uuid.UUID{}
	for _, line := range old {
		if line.ProductID != nil {
			products[line.ProductID.String()] = *line.ProductID
		}
	}
	keys := make([]string, 0, len(products))
	for key := range products {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := lockProduct(tx, products[key]); err != nil {
			return err
		}
	}
	matched := matchLines(old, quote.LineItems)
	if err := checkCommitments(tx, old, matched); err != nil {
		return err
	}
	for from, to := range matched {
		if err := tx.Model(&models.StockReservation{}).Where("quote_line_item_id = ? AND status IN ('active', 'fulfilled')", from).
			Updates(map[string]any{"quote_line_item_id": to.ID, "source_ref": quoteRef(*quote)}).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.PurchaseOrderItem{}).Where("quote_line_item_id = ? AND purchase_order_id IN (SELECT id FROM purchase_orders WHERE status <> 'cancelled')", from).
			Update("quote_line_item_id", to.ID).Error; err != nil {
			return err
		}
	}
	return tx.Model(&models.PurchaseOrder{}).Where("source_quote_id = ? AND status <> 'cancelled'", sale.ID).Update("source_quote_id", quote.ID).Error
}
