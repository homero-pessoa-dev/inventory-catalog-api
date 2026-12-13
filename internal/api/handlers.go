package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/homero-pessoa-dev/inventory-catalog-api/internal/store"
)

// ---- categories -----------------------------------------------------------

func (a *API) createCategory(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		ParentID *int64 `json:"parent_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	c, err := a.store.CreateCategory(r.Context(), strings.TrimSpace(in.Name), in.ParentID)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (a *API) categoryTree(w http.ResponseWriter, r *http.Request) {
	nodes, err := a.store.CategoryTree(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, nodes)
}

// ---- suppliers ------------------------------------------------------------

func (a *API) createSupplier(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string  `json:"name"`
		Email *string `json:"email"`
		Phone *string `json:"phone"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	sup, err := a.store.CreateSupplier(r.Context(), strings.TrimSpace(in.Name), in.Email, in.Phone)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, sup)
}

func (a *API) listSuppliers(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListSuppliers(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- warehouses -----------------------------------------------------------

func (a *API) createWarehouse(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code     string  `json:"code"`
		Name     string  `json:"name"`
		Location *string `json:"location"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "code and name are required")
		return
	}
	wh, err := a.store.CreateWarehouse(r.Context(), strings.TrimSpace(in.Code), strings.TrimSpace(in.Name), in.Location)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, wh)
}

func (a *API) listWarehouses(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListWarehouses(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- products -------------------------------------------------------------

type productBody struct {
	SKU            string `json:"sku"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	CategoryID     int64  `json:"category_id"`
	BrandID        *int64 `json:"brand_id"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	Active         *bool  `json:"active"`
}

func (b productBody) validate() string {
	switch {
	case strings.TrimSpace(b.SKU) == "":
		return "sku is required"
	case strings.TrimSpace(b.Name) == "":
		return "name is required"
	case b.CategoryID <= 0:
		return "category_id is required"
	case b.UnitPriceCents < 0:
		return "unit_price_cents must not be negative"
	}
	return ""
}

func (b productBody) input() store.ProductInput {
	return store.ProductInput{
		SKU:            strings.TrimSpace(b.SKU),
		Name:           strings.TrimSpace(b.Name),
		Description:    b.Description,
		CategoryID:     b.CategoryID,
		BrandID:        b.BrandID,
		UnitPriceCents: b.UnitPriceCents,
		Active:         b.Active,
	}
}

func (a *API) createProduct(w http.ResponseWriter, r *http.Request) {
	var in productBody
	if !decode(w, r, &in) {
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	p, err := a.store.CreateProduct(r.Context(), in.input())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (a *API) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in productBody
	if !decode(w, r, &in) {
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	p, err := a.store.UpdateProduct(r.Context(), id, in.input())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *API) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := a.store.DeleteProduct(r.Context(), id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	d, err := a.store.GetProduct(r.Context(), id)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *API) listProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.ProductFilter{Q: strings.TrimSpace(q.Get("q"))}
	f.Limit, f.Offset = page(r)

	if v := q.Get("category_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "category_id must be an integer")
			return
		}
		f.CategoryID = &id
	}
	if v := q.Get("brand_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "brand_id must be an integer")
			return
		}
		f.BrandID = &id
	}
	if v := q.Get("supplier_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "supplier_id must be an integer")
			return
		}
		f.SupplierID = &id
	}
	if v := q.Get("active"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "active must be true or false")
			return
		}
		f.Active = &b
	}

	list, err := a.store.ListProducts(r.Context(), f)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) linkSupplier(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		SupplierID   int64   `json:"supplier_id"`
		SupplierSKU  *string `json:"supplier_sku"`
		CostCents    int64   `json:"cost_cents"`
		LeadTimeDays int     `json:"lead_time_days"`
		IsPreferred  bool    `json:"is_preferred"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.SupplierID <= 0 {
		writeError(w, http.StatusBadRequest, "supplier_id is required")
		return
	}
	ps, err := a.store.LinkSupplier(r.Context(), id, store.SupplierLinkInput{
		SupplierID:   in.SupplierID,
		SupplierSKU:  in.SupplierSKU,
		CostCents:    in.CostCents,
		LeadTimeDays: in.LeadTimeDays,
		IsPreferred:  in.IsPreferred,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (a *API) listMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	limit, offset := page(r)
	list, err := a.store.ListMovements(r.Context(), id, limit, offset)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- stock ----------------------------------------------------------------

var movementReasons = map[string]bool{
	"purchase": true, "sale": true, "adjustment": true,
	"return": true, "transfer_in": true, "transfer_out": true,
}

func (a *API) recordMovement(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProductID   int64   `json:"product_id"`
		WarehouseID int64   `json:"warehouse_id"`
		Delta       int     `json:"delta"`
		Reason      string  `json:"reason"`
		Note        *string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	switch {
	case in.ProductID <= 0 || in.WarehouseID <= 0:
		writeError(w, http.StatusBadRequest, "product_id and warehouse_id are required")
		return
	case in.Delta == 0:
		writeError(w, http.StatusBadRequest, "delta must not be zero")
		return
	case !movementReasons[in.Reason]:
		writeError(w, http.StatusBadRequest,
			"reason must be one of: purchase, sale, adjustment, return, transfer_in, transfer_out")
		return
	}
	res, err := a.store.RecordMovement(r.Context(), store.MovementInput{
		ProductID: in.ProductID, WarehouseID: in.WarehouseID,
		Delta: in.Delta, Reason: in.Reason, Note: in.Note,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (a *API) setReorderLevel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProductID    int64 `json:"product_id"`
		WarehouseID  int64 `json:"warehouse_id"`
		ReorderLevel int   `json:"reorder_level"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.ProductID <= 0 || in.WarehouseID <= 0 || in.ReorderLevel < 0 {
		writeError(w, http.StatusBadRequest,
			"product_id and warehouse_id are required and reorder_level must not be negative")
		return
	}
	sl, err := a.store.SetReorderLevel(r.Context(), in.ProductID, in.WarehouseID, in.ReorderLevel)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sl)
}

// ---- reports --------------------------------------------------------------

func (a *API) lowStock(w http.ResponseWriter, r *http.Request) {
	rows, err := a.store.LowStock(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) inventoryValue(w http.ResponseWriter, r *http.Request) {
	rows, err := a.store.InventoryValueByCategory(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (a *API) bestMargins(w http.ResponseWriter, r *http.Request) {
	rows, err := a.store.BestMargins(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// ---- brands ---------------------------------------------------------------

func (a *API) createBrand(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	b, err := a.store.CreateBrand(r.Context(), strings.TrimSpace(in.Name))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (a *API) listBrands(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.ListBrands(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) brandsWithoutProducts(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.BrandsWithoutProducts(r.Context())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// brandProductJoin runs the same brand x product query with a chosen join type
// so the difference between INNER, LEFT, RIGHT and FULL joins is easy to see.
func (a *API) brandProductJoin(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("type")
	if kind == "" {
		kind = "inner"
	}
	if !store.ValidJoinKind(kind) {
		writeError(w, http.StatusBadRequest, "type must be one of: inner, left, right, full")
		return
	}
	rows, err := a.store.BrandProductJoin(r.Context(), kind)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}
