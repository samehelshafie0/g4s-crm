package handlers

import (
	"g4s-crm/api/internal/models"
	"g4s-crm/api/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DashboardHandler struct{ db *gorm.DB }

func NewDashboardHandler(db *gorm.DB) *DashboardHandler { return &DashboardHandler{db: db} }

// Money on the dashboard is SAR. A USD quote counts at the rate pinned to its
// version, and a quote number counts once: as its accepted version in force if
// it has one, otherwise as its current version while that is still open.
func (h *DashboardHandler) KPIs(c *gin.Context) {
	var totalRevenue, openQuotesValue, undeliveredValue float64
	var activeOpps, openQuotes, activeContracts, expiringContracts, undelivered int64

	quoteScope(h.db, c).Model(&models.Quote{}).Where(isSale).Select("COALESCE(SUM(total * fx_rate), 0)").Scan(&totalRevenue)
	h.db.Model(&models.Opportunity{}).Where("stage NOT IN ('closed-won','closed-lost')").Count(&activeOpps)
	quoteScope(h.db, c).Model(&models.Quote{}).Where("is_current AND status IN ('draft','pending-approval','approved','sent') AND NOT " + hasSale).Count(&openQuotes)
	quoteScope(h.db, c).Model(&models.Quote{}).Where("is_current AND status IN ('draft','pending-approval','approved','sent') AND NOT " + hasSale).Select("COALESCE(SUM(total * fx_rate), 0)").Scan(&openQuotesValue)
	// Won but not yet handed over: what the business owes its customers.
	h.db.Model(&models.Opportunity{}).Where("stage = 'closed-won' AND delivery_status NOT IN ('completed','cancelled')").Count(&undelivered)
	quoteScope(h.db, c).Model(&models.Quote{}).Joins("JOIN opportunities o ON o.id = quotes.opportunity_id AND o.deleted_at IS NULL").
		Where(isSale).Where("o.stage = 'closed-won' AND o.delivery_status NOT IN ('completed','cancelled')").
		Select("COALESCE(SUM(quotes.total * quotes.fx_rate), 0)").Scan(&undeliveredValue)
	h.db.Model(&models.Contract{}).Where("status = 'active'").Count(&activeContracts)
	h.db.Model(&models.Contract{}).Where("status = 'active' AND end_date >= CURRENT_DATE AND end_date <= CURRENT_DATE + INTERVAL '30 days'").Count(&expiringContracts)

	response.OK(c, gin.H{
		"totalRevenue":        gin.H{"value": totalRevenue},
		"activeOpportunities": gin.H{"value": activeOpps},
		"openQuotes":          gin.H{"value": openQuotes, "totalValue": openQuotesValue},
		"activeContracts":     gin.H{"value": activeContracts, "expiringIn30Days": expiringContracts},
		"wonNotDelivered":     gin.H{"value": undelivered, "totalValue": undeliveredValue},
	})
}

func (h *DashboardHandler) Pipeline(c *gin.Context) {
	type StageResult struct {
		Stage models.OpportunityStage `json:"stage"`
		Count int64                   `json:"count"`
		Value float64                 `json:"value"`
	}
	var stages []StageResult
	h.db.Model(&models.Opportunity{}).
		Select("stage, COUNT(*) as count, COALESCE(SUM(estimated_value),0) as value").
		Group("stage").
		Find(&stages)
	response.OK(c, gin.H{"stages": stages})
}

func (h *DashboardHandler) RecentActivity(c *gin.Context) {
	limit := 20
	var activities []models.ActivityLog
	h.db.Preload("User").Order("created_at DESC").Limit(limit).Find(&activities)
	response.OK(c, activities)
}

func (h *DashboardHandler) TopCustomers(c *gin.Context) {
	type TopCustomer struct {
		CustomerID   string  `json:"customerId"`
		CompanyName  string  `json:"companyName"`
		TotalRevenue float64 `json:"totalRevenue"`
		QuoteCount   int64   `json:"quoteCount"`
	}
	var results []TopCustomer
	quoteScope(h.db, c).Model(&models.Quote{}).
		Select("customer_id, customers.company_name, SUM(total * fx_rate) as total_revenue, COUNT(*) as quote_count").
		Joins("JOIN customers ON customers.id = quotes.customer_id").
		Where(isSale).Where("customers.deleted_at IS NULL").
		Group("quotes.customer_id, customers.company_name").
		Order("total_revenue DESC").
		Limit(10).
		Scan(&results)
	response.OK(c, results)
}

func (h *DashboardHandler) Alerts(c *gin.Context) {
	var alerts []gin.H

	var expiringContracts int64
	h.db.Model(&models.Contract{}).
		Where("status = 'active' AND end_date >= CURRENT_DATE AND end_date <= CURRENT_DATE + INTERVAL '30 days'").
		Count(&expiringContracts)
	if expiringContracts > 0 {
		alerts = append(alerts, gin.H{
			"type": "contract_expiring", "severity": "warning",
			"message": "contracts expiring in the next 30 days", "count": expiringContracts,
		})
	}

	var pendingApprovals int64
	quoteScope(h.db, c).Model(&models.Quote{}).Where("is_current AND status = 'pending-approval'").Count(&pendingApprovals)
	if pendingApprovals > 0 {
		alerts = append(alerts, gin.H{
			"type": "pending_approvals", "severity": "action",
			"message": "quotes awaiting approval", "count": pendingApprovals,
		})
	}

	if alerts == nil {
		alerts = []gin.H{}
	}
	response.OK(c, alerts)
}

func (h *DashboardHandler) RecentQuotes(c *gin.Context) {
	items := []models.Quote{}
	if err := h.db.Preload("Customer").Where("is_current").Order("updated_at DESC").Limit(10).Find(&items).Error; err != nil {
		apiError(c, err)
		return
	}
	response.OK(c, items)
}
func (h *DashboardHandler) ExpiringQuotes(c *gin.Context) {
	items := []models.Quote{}
	if err := h.db.Preload("Customer").Where("is_current AND status IN ('approved','sent') AND valid_until >= CURRENT_DATE AND valid_until <= CURRENT_DATE + INTERVAL '30 days'").Order("valid_until").Find(&items).Error; err != nil {
		apiError(c, err)
		return
	}
	response.OK(c, items)
}
func (h *DashboardHandler) SalesPerformance(c *gin.Context) {
	type entry struct {
		Name          string  `json:"name"`
		QuotesCreated int     `json:"quotesCreated"`
		QuotesWon     int     `json:"quotesWon"`
		Revenue       float64 `json:"revenue"`
		WinRate       float64 `json:"winRate"`
	}
	items := []entry{}
	err := quoteScope(h.db, c).Model(&models.Quote{}).Select("users.first_name || ' ' || users.last_name AS name, COUNT(DISTINCT quotes.quote_number) AS quotes_created, COUNT(*) FILTER (WHERE quotes.status = 'accepted') AS quotes_won, COALESCE(SUM(quotes.total * quotes.fx_rate) FILTER (WHERE quotes.status = 'accepted'),0) AS revenue").Joins("JOIN users ON users.id=quotes.created_by_id AND users.deleted_at IS NULL").Where("(quotes.is_current OR (" + isSale + ")) AND quotes.created_at >= date_trunc('quarter', CURRENT_DATE)").Group("users.id,users.first_name,users.last_name").Order("revenue DESC").Scan(&items).Error
	if err != nil {
		apiError(c, err)
		return
	}
	for i := range items {
		if items[i].QuotesCreated > 0 {
			items[i].WinRate = float64(items[i].QuotesWon) / float64(items[i].QuotesCreated) * 100
		}
	}
	response.OK(c, items)
}
