package store

import (
	"context"
	"fmt"
)

func (s *Store) CreateBrand(ctx context.Context, name string) (Brand, error) {
	return one[Brand](s.query(ctx,
		`INSERT INTO brands (name) VALUES ($1) RETURNING id, name`, name))
}

// ListBrands returns every brand with its product count. The LEFT JOIN keeps
// brands that have no products (count 0); an INNER JOIN would drop them.
// COUNT(p.id) counts only matched products, while COUNT(*) would count the
// NULL-filled row of an unmatched brand as 1.
func (s *Store) ListBrands(ctx context.Context) ([]BrandSummary, error) {
	return collect[BrandSummary](s.query(ctx, `
		SELECT b.id, b.name, COUNT(p.id) AS product_count
		FROM brands b
		LEFT JOIN products p ON p.brand_id = b.id
		GROUP BY b.id, b.name
		ORDER BY b.name`))
}

// BrandsWithoutProducts is the classic anti-join: LEFT JOIN, then keep only the
// rows where the right side did not match.
func (s *Store) BrandsWithoutProducts(ctx context.Context) ([]Brand, error) {
	return collect[Brand](s.query(ctx, `
		SELECT b.id, b.name
		FROM brands b
		LEFT JOIN products p ON p.brand_id = b.id
		WHERE p.id IS NULL
		ORDER BY b.name`))
}

// joinKinds maps the public "type" parameter to a SQL join keyword. The SQL
// text only ever comes from this whitelist, never from user input.
var joinKinds = map[string]string{
	"inner": "INNER JOIN",
	"left":  "LEFT JOIN",
	"right": "RIGHT JOIN",
	"full":  "FULL OUTER JOIN",
}

// ValidJoinKind reports whether kind is one of inner, left, right or full.
func ValidJoinKind(kind string) bool {
	_, ok := joinKinds[kind]
	return ok
}

// BrandProductJoin joins brands (left side) with products (right side):
//
//	inner: only brands that have products
//	left:  every brand; brands without products have NULL product columns
//	right: every product; products without a brand have NULL brand columns
//	full:  both of the above
func (s *Store) BrandProductJoin(ctx context.Context, kind string) ([]BrandProductRow, error) {
	join, ok := joinKinds[kind]
	if !ok {
		return nil, fmt.Errorf("unknown join kind %q", kind)
	}
	return collect[BrandProductRow](s.query(ctx, `
		SELECT b.id AS brand_id, b.name AS brand_name,
		       p.id AS product_id, p.sku AS product_sku, p.name AS product_name,
		       c.name AS category_name
		FROM brands b
		`+join+` products p ON p.brand_id = b.id
		LEFT JOIN categories c ON c.id = p.category_id
		ORDER BY b.name NULLS LAST, p.name NULLS LAST`))
}
