package handlers

import (
	"g4s-crm/api/internal/middleware"
	"g4s-crm/api/internal/models"
	"g4s-crm/api/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type notification struct {
	Type     string `json:"type"`
	Severity string `json:"severity"`
	Count    int64  `json:"count"`
	// Reference names the record when there is exactly one, so the alert can say which.
	Reference string `json:"reference,omitempty"`
}

// Notifications lists what is waiting on the signed-in user. Each line is
// counted only if they hold the permission to act on it, so nobody is told
// about work they cannot do, and it clears by itself once the work is done.
func (h *DashboardHandler) Notifications(c *gin.Context) {
	items := []notification{}
	var failed error
	add := func(allowed bool, kind, severity, reference string, query func() *gorm.DB) {
		if !allowed || failed != nil {
			return
		}
		var count int64
		if failed = query().Count(&count).Error; failed != nil || count == 0 {
			return
		}
		item := notification{Type: kind, Severity: severity, Count: count}
		if count == 1 && reference != "" {
			var names []string
			if failed = query().Limit(1).Pluck(reference, &names).Error; failed != nil {
				return
			}
			if len(names) == 1 {
				item.Reference = names[0]
			}
		}
		items = append(items, item)
	}
	can := func(permission string) bool { return middleware.Can(c, permission) }
	quotes := func() *gorm.DB { return quoteScope(h.db, c).Model(&models.Quote{}).Where("quotes.is_current") }
	reads := can("quotes:read")

	add(reads && can("quotes:approve"), "quotes-to-approve", "action", "quotes.quote_number", func() *gorm.DB {
		q := quotes().Where("quotes.status = 'pending-approval'")
		// A team's quotes are approved by its leader; anyone with the permission approves the rest.
		if middleware.GetCurrentUserRole(c) != models.RoleAdmin {
			q = q.Where("(quotes.team_id IS NULL OR quotes.team_id IN (SELECT id FROM teams WHERE leader_id = ? AND is_active AND deleted_at IS NULL))", middleware.GetCurrentUserID(c))
		}
		return q
	})
	add(reads && can("quotes:send"), "quotes-to-send", "action", "quotes.quote_number", func() *gorm.DB {
		return quotes().Where("quotes.status = 'approved'")
	})
	add(reads && can("quotes:update"), "quotes-expired", "danger", "quotes.quote_number", func() *gorm.DB {
		return quotes().Where("quotes.status = 'sent' AND quotes.valid_until < CURRENT_DATE")
	})
	add(reads && can("quotes:update"), "quotes-expiring", "warning", "quotes.quote_number", func() *gorm.DB {
		return quotes().Where("quotes.status = 'sent' AND quotes.valid_until >= CURRENT_DATE AND quotes.valid_until <= CURRENT_DATE + INTERVAL '7 days'")
	})
	add(can("procurement:approve"), "orders-to-approve", "action", "po_number", func() *gorm.DB {
		return h.db.Model(&models.PurchaseOrder{}).Where("status = 'pending-approval'")
	})
	add(can("procurement:update"), "orders-late", "danger", "po_number", func() *gorm.DB {
		return h.db.Model(&models.PurchaseOrder{}).Where("status IN ('ordered', 'partial-received') AND expected_delivery < CURRENT_DATE")
	})
	add(can("inventory:update"), "stock-low", "warning", "", func() *gorm.DB {
		return h.db.Model(&models.WarehouseStock{}).Where("reorder_level IS NOT NULL AND available_qty <= reorder_level")
	})
	add(can("projects:update"), "jobs-unassigned", "action", "opportunity_number", func() *gorm.DB {
		return h.db.Model(&models.Opportunity{}).Where("stage = 'closed-won' AND project_manager_id IS NULL AND delivery_status NOT IN ('completed', 'cancelled')")
	})
	add(can("projects:update"), "jobs-overdue", "danger", "opportunity_number", func() *gorm.DB {
		return h.db.Model(&models.Opportunity{}).Where("stage = 'closed-won' AND target_end_date < CURRENT_DATE AND delivery_status NOT IN ('completed', 'cancelled')")
	})
	add(can("contracts:approve"), "contracts-to-activate", "action", "contract_number", func() *gorm.DB {
		return h.db.Model(&models.Contract{}).Where("status = 'pending-approval'")
	})
	add(can("contracts:update"), "contracts-expiring", "warning", "contract_number", func() *gorm.DB {
		return h.db.Model(&models.Contract{}).Where("status = 'active' AND end_date >= CURRENT_DATE AND end_date <= CURRENT_DATE + INTERVAL '30 days'")
	})
	if failed != nil {
		apiError(c, failed)
		return
	}
	response.OK(c, items)
}
