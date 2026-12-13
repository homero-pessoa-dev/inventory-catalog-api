package store

import "context"

// LowStock lists stock rows at or below their reorder level, together with the
// supplier we would reorder from. The LATERAL join picks, per row, the
// preferred supplier (or the cheapest one when none is preferred).
func (s *Store) LowStock(ctx context.Context) ([]LowStockRow, error) {
	return collect[LowStockRow](s.query(ctx, `
		SELECT p.id AS product_id, p.sku, p.name,
		       w.code AS warehouse_code,
		       sl.quantity, sl.reorder_level,
		       (sl.reorder_level - sl.quantity) AS shortfall,
		       best.name AS suggested_supplier,
		       best.cost_cents AS supplier_cost_cents,
		       best.lead_time_days
		FROM stock_levels sl
		JOIN products p   ON p.id = sl.product_id
		JOIN warehouses w ON w.id = sl.warehouse_id
		LEFT JOIN LATERAL (
			SELECT s.name, ps.cost_cents, ps.lead_time_days
			FROM product_suppliers ps
			JOIN suppliers s ON s.id = ps.supplier_id
			WHERE ps.product_id = p.id
			ORDER BY ps.is_preferred DESC, ps.cost_cents ASC
			LIMIT 1
		) best ON TRUE
		WHERE p.active AND sl.quantity <= sl.reorder_level
		ORDER BY shortfall DESC, p.sku, w.code`))
}

// InventoryValueByCategory rolls the retail value of the stock up to each
// top-level category. A recursive CTE maps every category to its root, so a
// laptop filed under Electronics > Computers > Laptops counts for Electronics.
func (s *Store) InventoryValueByCategory(ctx context.Context) ([]CategoryValueRow, error) {
	return collect[CategoryValueRow](s.query(ctx, `
		WITH RECURSIVE category_roots AS (
			SELECT id, id AS root_id FROM categories WHERE parent_id IS NULL
			UNION ALL
			SELECT c.id, cr.root_id
			FROM categories c
			JOIN category_roots cr ON c.parent_id = cr.id
		)
		SELECT root.id AS category_id,
		       root.name AS category_name,
		       COUNT(DISTINCT p.id) AS product_count,
		       COALESCE(SUM(sl.quantity), 0)::bigint AS units_in_stock,
		       COALESCE(SUM(sl.quantity::bigint * p.unit_price_cents), 0)::bigint AS retail_value_cents
		FROM categories root
		JOIN category_roots cr ON cr.root_id = root.id
		LEFT JOIN products p ON p.category_id = cr.id
		LEFT JOIN stock_levels sl ON sl.product_id = p.id
		GROUP BY root.id, root.name
		ORDER BY retail_value_cents DESC, root.name`))
}

// BestMargins compares each product's selling price with the cost from its
// cheapest supplier. ROW_NUMBER() OVER (PARTITION BY ...) keeps one row per
// product.
func (s *Store) BestMargins(ctx context.Context) ([]MarginRow, error) {
	return collect[MarginRow](s.query(ctx, `
		SELECT product_id, sku, name, supplier_name, cost_cents, unit_price_cents,
		       ROUND(100.0 * (unit_price_cents - cost_cents) / NULLIF(unit_price_cents, 0), 1)::float8 AS margin_percent
		FROM (
			SELECT p.id AS product_id, p.sku, p.name, p.unit_price_cents,
			       s.name AS supplier_name, ps.cost_cents,
			       ROW_NUMBER() OVER (PARTITION BY p.id ORDER BY ps.cost_cents, s.name) AS rn
			FROM products p
			JOIN product_suppliers ps ON ps.product_id = p.id
			JOIN suppliers s ON s.id = ps.supplier_id
		) ranked
		WHERE rn = 1
		ORDER BY margin_percent DESC NULLS LAST, sku`))
}
