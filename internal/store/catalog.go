package store

import (
	"context"
	"fmt"
	"strings"
)

// ---- categories -----------------------------------------------------------

func (s *Store) CreateCategory(ctx context.Context, name string, parentID *int64) (Category, error) {
	return one[Category](s.query(ctx,
		`INSERT INTO categories (name, parent_id) VALUES ($1, $2)
		 RETURNING id, name, parent_id`, name, parentID))
}

// CategoryTree returns the whole category hierarchy, flattened depth-first,
// using a recursive CTE that walks from the roots down.
func (s *Store) CategoryTree(ctx context.Context) ([]CategoryNode, error) {
	return collect[CategoryNode](s.query(ctx, `
		WITH RECURSIVE tree AS (
			SELECT id, name, parent_id, 0 AS depth, name AS path
			FROM categories
			WHERE parent_id IS NULL
			UNION ALL
			SELECT c.id, c.name, c.parent_id, t.depth + 1, t.path || ' > ' || c.name
			FROM categories c
			JOIN tree t ON c.parent_id = t.id
		)
		SELECT id, name, parent_id, depth, path
		FROM tree
		ORDER BY path`))
}

// ---- suppliers ------------------------------------------------------------

func (s *Store) CreateSupplier(ctx context.Context, name string, email, phone *string) (Supplier, error) {
	return one[Supplier](s.query(ctx,
		`INSERT INTO suppliers (name, email, phone) VALUES ($1, $2, $3)
		 RETURNING id, name, email, phone, created_at`, name, email, phone))
}

func (s *Store) ListSuppliers(ctx context.Context) ([]Supplier, error) {
	return collect[Supplier](s.query(ctx,
		`SELECT id, name, email, phone, created_at FROM suppliers ORDER BY name`))
}

// ---- warehouses -----------------------------------------------------------

func (s *Store) CreateWarehouse(ctx context.Context, code, name string, location *string) (Warehouse, error) {
	return one[Warehouse](s.query(ctx,
		`INSERT INTO warehouses (code, name, location) VALUES ($1, $2, $3)
		 RETURNING id, code, name, location`, code, name, location))
}

func (s *Store) ListWarehouses(ctx context.Context) ([]Warehouse, error) {
	return collect[Warehouse](s.query(ctx,
		`SELECT id, code, name, location FROM warehouses ORDER BY code`))
}

// ---- products -------------------------------------------------------------

const productColumns = `id, sku, name, description, category_id, brand_id, unit_price_cents, active, created_at, updated_at`

type ProductInput struct {
	SKU            string
	Name           string
	Description    string
	CategoryID     int64
	BrandID        *int64
	UnitPriceCents int64
	Active         *bool
}

func (s *Store) CreateProduct(ctx context.Context, in ProductInput) (Product, error) {
	return one[Product](s.query(ctx,
		`INSERT INTO products (sku, name, description, category_id, unit_price_cents, active, brand_id)
		 VALUES ($1, $2, $3, $4, $5, COALESCE($6, TRUE), $7)
		 RETURNING `+productColumns,
		in.SKU, in.Name, in.Description, in.CategoryID, in.UnitPriceCents, in.Active, in.BrandID))
}

func (s *Store) UpdateProduct(ctx context.Context, id int64, in ProductInput) (Product, error) {
	return one[Product](s.query(ctx,
		`UPDATE products
		    SET sku = $2, name = $3, description = $4, category_id = $5,
		        unit_price_cents = $6, active = COALESCE($7, active), brand_id = $8,
		        updated_at = now()
		  WHERE id = $1
		  RETURNING `+productColumns,
		id, in.SKU, in.Name, in.Description, in.CategoryID, in.UnitPriceCents, in.Active, in.BrandID))
}

func (s *Store) DeleteProduct(ctx context.Context, id int64) error {
	return s.delete(ctx, `DELETE FROM products WHERE id = $1`, id)
}

type ProductFilter struct {
	Q          string // matches name or SKU, case-insensitive
	CategoryID *int64 // includes every descendant category
	BrandID    *int64
	SupplierID *int64
	Active     *bool
	Limit      int
	Offset     int
}

// ListProducts joins products with their category and aggregated stock.
// When a category filter is set, a recursive CTE expands it to the whole
// subtree so that "Electronics" also returns products filed under "Laptops".
func (s *Store) ListProducts(ctx context.Context, f ProductFilter) ([]ProductSummary, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	var sb strings.Builder
	var where []string

	if f.CategoryID != nil {
		sb.WriteString(`WITH RECURSIVE subtree AS (
			SELECT id FROM categories WHERE id = ` + arg(*f.CategoryID) + `
			UNION ALL
			SELECT c.id FROM categories c JOIN subtree st ON c.parent_id = st.id
		) `)
		where = append(where, "p.category_id IN (SELECT id FROM subtree)")
	}
	if f.Q != "" {
		ph := arg("%" + f.Q + "%")
		where = append(where, "(p.name ILIKE "+ph+" OR p.sku ILIKE "+ph+")")
	}
	if f.BrandID != nil {
		where = append(where, "p.brand_id = "+arg(*f.BrandID))
	}
	if f.SupplierID != nil {
		where = append(where, `EXISTS (SELECT 1 FROM product_suppliers ps
			WHERE ps.product_id = p.id AND ps.supplier_id = `+arg(*f.SupplierID)+`)`)
	}
	if f.Active != nil {
		where = append(where, "p.active = "+arg(*f.Active))
	}

	sb.WriteString(`SELECT p.id, p.sku, p.name, p.description, p.category_id,
			c.name AS category_name, p.brand_id, b.name AS brand_name,
			p.unit_price_cents, p.active,
			COALESCE(st.total, 0)::bigint AS total_stock,
			p.created_at, p.updated_at
		FROM products p
		JOIN categories c ON c.id = p.category_id
		LEFT JOIN brands b ON b.id = p.brand_id
		LEFT JOIN (
			SELECT product_id, SUM(quantity) AS total
			FROM stock_levels
			GROUP BY product_id
		) st ON st.product_id = p.id`)
	if len(where) > 0 {
		sb.WriteString(" WHERE " + strings.Join(where, " AND "))
	}
	sb.WriteString(" ORDER BY p.name, p.id LIMIT " + arg(f.Limit) + " OFFSET " + arg(f.Offset))

	return collect[ProductSummary](s.query(ctx, sb.String(), args...))
}

// GetProduct returns a product with its category path, suppliers and stock.
func (s *Store) GetProduct(ctx context.Context, id int64) (ProductDetail, error) {
	var d ProductDetail

	p, err := one[Product](s.query(ctx,
		`SELECT `+productColumns+` FROM products WHERE id = $1`, id))
	if err != nil {
		return d, err
	}
	d.Product = p

	if p.BrandID != nil {
		if err := s.pool.QueryRow(ctx, `SELECT name FROM brands WHERE id = $1`, *p.BrandID).
			Scan(&d.BrandName); err != nil {
			return d, err
		}
	}

	// Walk from the product's category up to the root, then join the names
	// root-first: "Electronics > Computers > Laptops".
	err = s.pool.QueryRow(ctx, `
		WITH RECURSIVE ancestors AS (
			SELECT id, parent_id, name, 1 AS lvl FROM categories WHERE id = $1
			UNION ALL
			SELECT c.id, c.parent_id, c.name, a.lvl + 1
			FROM categories c JOIN ancestors a ON c.id = a.parent_id
		)
		SELECT string_agg(name, ' > ' ORDER BY lvl DESC) FROM ancestors`,
		p.CategoryID).Scan(&d.CategoryPath)
	if err != nil {
		return d, err
	}

	d.Suppliers, err = collect[ProductSupplier](s.query(ctx, `
		SELECT s.id AS supplier_id, s.name AS supplier_name, ps.supplier_sku,
		       ps.cost_cents, ps.lead_time_days, ps.is_preferred
		FROM product_suppliers ps
		JOIN suppliers s ON s.id = ps.supplier_id
		WHERE ps.product_id = $1
		ORDER BY ps.is_preferred DESC, ps.cost_cents, s.name`, id))
	if err != nil {
		return d, err
	}

	d.Stock, err = collect[StockLine](s.query(ctx, `
		SELECT w.id AS warehouse_id, w.code AS warehouse_code, sl.quantity, sl.reorder_level
		FROM stock_levels sl
		JOIN warehouses w ON w.id = sl.warehouse_id
		WHERE sl.product_id = $1
		ORDER BY w.code`, id))
	return d, err
}

type SupplierLinkInput struct {
	SupplierID   int64
	SupplierSKU  *string
	CostCents    int64
	LeadTimeDays int
	IsPreferred  bool
}

// LinkSupplier creates or updates the product <-> supplier relationship.
// Marking a supplier as preferred demotes the previous preferred one inside
// the same transaction, so the partial unique index is never violated.
func (s *Store) LinkSupplier(ctx context.Context, productID int64, in SupplierLinkInput) (ProductSupplier, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ProductSupplier{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if in.IsPreferred {
		if _, err := tx.Exec(ctx,
			`UPDATE product_suppliers SET is_preferred = FALSE
			  WHERE product_id = $1 AND supplier_id <> $2`, productID, in.SupplierID); err != nil {
			return ProductSupplier{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO product_suppliers (product_id, supplier_id, supplier_sku, cost_cents, lead_time_days, is_preferred)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (product_id, supplier_id) DO UPDATE
		   SET supplier_sku   = EXCLUDED.supplier_sku,
		       cost_cents     = EXCLUDED.cost_cents,
		       lead_time_days = EXCLUDED.lead_time_days,
		       is_preferred   = EXCLUDED.is_preferred`,
		productID, in.SupplierID, in.SupplierSKU, in.CostCents, in.LeadTimeDays, in.IsPreferred); err != nil {
		return ProductSupplier{}, err
	}

	ps, err := one[ProductSupplier](tx.Query(ctx, `
		SELECT s.id AS supplier_id, s.name AS supplier_name, ps.supplier_sku,
		       ps.cost_cents, ps.lead_time_days, ps.is_preferred
		FROM product_suppliers ps
		JOIN suppliers s ON s.id = ps.supplier_id
		WHERE ps.product_id = $1 AND ps.supplier_id = $2`, productID, in.SupplierID))
	if err != nil {
		return ProductSupplier{}, err
	}
	return ps, tx.Commit(ctx)
}
