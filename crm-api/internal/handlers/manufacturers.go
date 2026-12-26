package handlers

import (
	"g4s-crm/api/internal/models"
	"g4s-crm/api/pkg/pagination"
	"g4s-crm/api/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type ManufacturerHandler struct{ db *gorm.DB }

func NewManufacturerHandler(db *gorm.DB) *ManufacturerHandler { return &ManufacturerHandler{db} }
func (h *ManufacturerHandler) List(c *gin.Context) {
	params := pagination.GetParams(c, "name", "code", "country")
	items := []models.Manufacturer{}
	var total int64
	q := h.db.Model(&models.Manufacturer{})
	if term := c.Query("q"); term != "" {
		q = q.Where("name ILIKE ? OR code ILIKE ?", "%"+term+"%", "%"+term+"%")
	}
	if kind := c.Query("vendorType"); kind != "" {
		q = q.Where("vendor_type IN ?", []string{kind, "both"})
	}
	if err := q.Count(&total).Error; err != nil {
		apiError(c, err)
		return
	}
	if err := q.Preload("Categories").Order(params.Sort + " " + params.Order).Scopes(pagination.Paginate(params)).Find(&items).Error; err != nil {
		apiError(c, err)
		return
	}
	response.OKWithMeta(c, items, pagination.BuildMeta(params, total))
}
func (h *ManufacturerHandler) Get(c *gin.Context) {
	var item models.Manufacturer
	if err := h.db.Preload("Categories").First(&item, "id = ?", c.Param("id")).Error; err != nil {
		apiError(c, err)
		return
	}
	response.OK(c, item)
}
func (h *ManufacturerHandler) Create(c *gin.Context) { h.save(c, true) }
func (h *ManufacturerHandler) Update(c *gin.Context) { h.save(c, false) }
func (h *ManufacturerHandler) save(c *gin.Context, create bool) {
	item := models.Manufacturer{VendorType: models.VendorTypeManufacturer, IsActive: true}
	if !create {
		if err := h.db.First(&item, "id = ?", c.Param("id")).Error; err != nil {
			apiError(c, err)
			return
		}
	}
	if !bindFields(c, &item, map[string]string{"name": "required,max=255", "code": "required,max=50", "country": "max=100", "contactEmail": "omitempty,email,max=255", "contactPhone": "max=100", "website": "omitempty,http_url", "vendorType": "required,oneof=manufacturer supplier both", "isActive": ""}) {
		return
	}
	item.Name = strings.Join(strings.Fields(item.Name), " ")
	if item.Name == "" {
		response.BadRequest(c, "Name is required")
		return
	}
	item.Code = strings.TrimSpace(item.Code)
	if item.Code == "" {
		response.BadRequest(c, "Vendor code is required")
		return
	}
	active := item.IsActive
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "vendor:"+strings.ToLower(item.Name)).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&models.Manufacturer{}).Where("lower(regexp_replace(btrim(name), '\\s+', ' ', 'g')) = lower(?) AND id <> ?", item.Name, item.ID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errDuplicateVendor
		}
		// The code tells suppliers apart, so it is unique whatever its case. A
		// deleted vendor still holds its code: old documents may carry it.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "vendor-code:"+strings.ToLower(item.Code)).Error; err != nil {
			return err
		}
		var holder models.Manufacturer
		err := tx.Unscoped().Where("lower(btrim(code)) = lower(?) AND id <> ?", item.Code, item.ID).First(&holder).Error
		if err == nil {
			if holder.DeletedAt.Valid {
				return conflict("Vendor code " + item.Code + " belonged to " + holder.Name + ", which was deleted; choose another code")
			}
			return conflict("Vendor code " + item.Code + " is already used by " + holder.Name)
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		if err := tx.Omit(clause.Associations).Save(&item).Error; err != nil {
			return err
		}
		return tx.Model(&item).Update("is_active", active).Error
	}); err != nil {
		apiError(c, err)
		return
	}

	if create {
		response.Created(c, item)
	} else {
		h.Get(c)
	}
}
func (h *ManufacturerHandler) Delete(c *gin.Context) { deleteRecord(c, h.db, &models.Manufacturer{}) }
func (h *ManufacturerHandler) Categories(c *gin.Context) {
	var parent models.Manufacturer
	if err := h.db.Preload("Categories").First(&parent, "id = ?", c.Param("id")).Error; err != nil {
		apiError(c, err)
		return
	}
	if parent.Categories == nil {
		parent.Categories = []models.ManufacturerCategory{}
	}
	response.OK(c, parent.Categories)
}
func (h *ManufacturerHandler) SaveCategory(c *gin.Context) {
	var parent models.Manufacturer
	if err := h.db.First(&parent, "id = ?", c.Param("id")).Error; err != nil {
		apiError(c, err)
		return
	}
	item := models.ManufacturerCategory{ManufacturerID: parent.ID}
	create := c.Param("categoryId") == ""
	if !create {
		if err := h.db.First(&item, "id = ? AND manufacturer_id = ?", c.Param("categoryId"), parent.ID).Error; err != nil {
			apiError(c, err)
			return
		}
	}
	if !bindFields(c, &item, map[string]string{"name": "required,max=255", "description": "max=2000"}) {
		return
	}
	item.Name = strings.Join(strings.Fields(item.Name), " ")
	// One name per manufacturer: imports and templates match categories by name.
	var clash int64
	if err := h.db.Model(&models.ManufacturerCategory{}).Where("manufacturer_id = ? AND lower(name) = lower(?) AND id <> ?", parent.ID, item.Name, item.ID).Count(&clash).Error; err != nil {
		apiError(c, err)
		return
	}
	if clash > 0 {
		response.Conflict(c, "This manufacturer already has a category named "+item.Name)
		return
	}
	if err := h.db.Save(&item).Error; err != nil {
		apiError(c, err)
		return
	}
	if create {
		response.Created(c, item)
	} else {
		response.OK(c, item)
	}
}
func (h *ManufacturerHandler) DeleteCategory(c *gin.Context) {
	var item models.ManufacturerCategory
	if err := h.db.First(&item, "id = ? AND manufacturer_id = ?", c.Param("categoryId"), c.Param("id")).Error; err != nil {
		apiError(c, err)
		return
	}
	var count int64
	if err := h.db.Model(&models.Product{}).Where("category_id = ?", item.ID).Count(&count).Error; err != nil {
		apiError(c, err)
		return
	}
	if count > 0 {
		response.Conflict(c, "Category is used by products")
		return
	}
	if err := h.db.Delete(&item).Error; err != nil {
		apiError(c, err)
		return
	}
	response.NoContent(c)
}
