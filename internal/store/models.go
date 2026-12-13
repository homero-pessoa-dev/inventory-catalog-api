package store

import "time"

type Category struct {
	ID       int64  `db:"id" json:"id"`
	Name     string `db:"name" json:"name"`
	ParentID *int64 `db:"parent_id" json:"parent_id"`
}

// CategoryNode is one row of the flattened category tree.
type CategoryNode struct {
	ID       int64  `db:"id" json:"id"`
	Name     string `db:"name" json:"name"`
	ParentID *int64 `db:"parent_id" json:"parent_id"`
	Depth    int    `db:"depth" json:"depth"`
	Path     string `db:"path" json:"path"`
}

type Supplier struct {
	ID        int64     `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	Email     *string   `db:"email" json:"email"`
	Phone     *string   `db:"phone" json:"phone"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

type Warehouse struct {
	ID       int64   `db:"id" json:"id"`
	Code     string  `db:"code" json:"code"`
	Name     string  `db:"name" json:"name"`
	Location *string `db:"location" json:"location"`
}

type Brand struct {
	ID   int64  `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

// BrandSummary is a brand with the number of products that reference it.
type BrandSummary struct {
	ID           int64  `db:"id" json:"id"`
	Name         string `db:"name" json:"name"`
	ProductCount int64  `db:"product_count" json:"product_count"`
}

type Product struct {
	ID             int64     `db:"id" json:"id"`
	SKU            string    `db:"sku" json:"sku"`
	Name           string    `db:"name" json:"name"`
	Description    string    `db:"description" json:"description"`
	CategoryID     int64     `db:"category_id" json:"category_id"`
	BrandID        *int64    `db:"brand_id" json:"brand_id"`
	UnitPriceCents int64     `db:"unit_price_cents" json:"unit_price_cents"`
	Active         bool      `db:"active" json:"active"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time `db:"updated_at" json:"updated_at"`
}

// ProductSummary is a product row enriched with data from related tables.
type ProductSummary struct {
	ID             int64     `db:"id" json:"id"`
	SKU            string    `db:"sku" json:"sku"`
	Name           string    `db:"name" json:"name"`
	Description    string    `db:"description" json:"description"`
	CategoryID     int64     `db:"category_id" json:"category_id"`
	CategoryName   string    `db:"category_name" json:"category_name"`
	BrandID        *int64    `db:"brand_id" json:"brand_id"`
	BrandName      *string   `db:"brand_name" json:"brand_name"`
	UnitPriceCents int64     `db:"unit_price_cents" json:"unit_price_cents"`
	Active         bool      `db:"active" json:"active"`
	TotalStock     int64     `db:"total_stock" json:"total_stock"`
	CreatedAt      time.Time `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time `db:"updated_at" json:"updated_at"`
}

type ProductSupplier struct {
	SupplierID   int64   `db:"supplier_id" json:"supplier_id"`
	SupplierName string  `db:"supplier_name" json:"supplier_name"`
	SupplierSKU  *string `db:"supplier_sku" json:"supplier_sku"`
	CostCents    int64   `db:"cost_cents" json:"cost_cents"`
	LeadTimeDays int     `db:"lead_time_days" json:"lead_time_days"`
	IsPreferred  bool    `db:"is_preferred" json:"is_preferred"`
}

type StockLine struct {
	WarehouseID   int64  `db:"warehouse_id" json:"warehouse_id"`
	WarehouseCode string `db:"warehouse_code" json:"warehouse_code"`
	Quantity      int    `db:"quantity" json:"quantity"`
	ReorderLevel  int    `db:"reorder_level" json:"reorder_level"`
}

// ProductDetail is the full view of one product.
type ProductDetail struct {
	Product
	CategoryPath string            `json:"category_path"`
	BrandName    *string           `json:"brand_name"`
	Suppliers    []ProductSupplier `json:"suppliers"`
	Stock        []StockLine       `json:"stock"`
}

type StockMovement struct {
	ID          int64     `db:"id" json:"id"`
	ProductID   int64     `db:"product_id" json:"product_id"`
	WarehouseID int64     `db:"warehouse_id" json:"warehouse_id"`
	Delta       int       `db:"delta" json:"delta"`
	Reason      string    `db:"reason" json:"reason"`
	Note        *string   `db:"note" json:"note"`
	CreatedAt   time.Time `db:"created_at" json:"created_at"`
}

type MovementResult struct {
	Movement      StockMovement `json:"movement"`
	QuantityAfter int           `json:"quantity_after"`
}

type StockLevel struct {
	ProductID    int64 `db:"product_id" json:"product_id"`
	WarehouseID  int64 `db:"warehouse_id" json:"warehouse_id"`
	Quantity     int   `db:"quantity" json:"quantity"`
	ReorderLevel int   `db:"reorder_level" json:"reorder_level"`
}

// Report rows ---------------------------------------------------------------

type LowStockRow struct {
	ProductID         int64   `db:"product_id" json:"product_id"`
	SKU               string  `db:"sku" json:"sku"`
	Name              string  `db:"name" json:"name"`
	WarehouseCode     string  `db:"warehouse_code" json:"warehouse_code"`
	Quantity          int     `db:"quantity" json:"quantity"`
	ReorderLevel      int     `db:"reorder_level" json:"reorder_level"`
	Shortfall         int     `db:"shortfall" json:"shortfall"`
	SuggestedSupplier *string `db:"suggested_supplier" json:"suggested_supplier"`
	SupplierCostCents *int64  `db:"supplier_cost_cents" json:"supplier_cost_cents"`
	LeadTimeDays      *int    `db:"lead_time_days" json:"lead_time_days"`
}

type CategoryValueRow struct {
	CategoryID       int64  `db:"category_id" json:"category_id"`
	CategoryName     string `db:"category_name" json:"category_name"`
	ProductCount     int64  `db:"product_count" json:"product_count"`
	UnitsInStock     int64  `db:"units_in_stock" json:"units_in_stock"`
	RetailValueCents int64  `db:"retail_value_cents" json:"retail_value_cents"`
}

type MarginRow struct {
	ProductID      int64    `db:"product_id" json:"product_id"`
	SKU            string   `db:"sku" json:"sku"`
	Name           string   `db:"name" json:"name"`
	SupplierName   string   `db:"supplier_name" json:"cheapest_supplier"`
	CostCents      int64    `db:"cost_cents" json:"cost_cents"`
	UnitPriceCents int64    `db:"unit_price_cents" json:"unit_price_cents"`
	MarginPercent  *float64 `db:"margin_percent" json:"margin_percent"`
}

// BrandProductRow is one row of the brand x product join report. Every column
// except the join kind can be NULL, depending on which side had no match.
type BrandProductRow struct {
	BrandID      *int64  `db:"brand_id" json:"brand_id"`
	BrandName    *string `db:"brand_name" json:"brand_name"`
	ProductID    *int64  `db:"product_id" json:"product_id"`
	ProductSKU   *string `db:"product_sku" json:"product_sku"`
	ProductName  *string `db:"product_name" json:"product_name"`
	CategoryName *string `db:"category_name" json:"category_name"`
}
