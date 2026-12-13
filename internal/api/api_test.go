package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/homero-pessoa-dev/inventory-catalog-api/internal/api"
	"github.com/homero-pessoa-dev/inventory-catalog-api/internal/db"
	"github.com/homero-pessoa-dev/inventory-catalog-api/internal/store"
)

// These are integration tests: they need a real PostgreSQL database.
// Set DATABASE_URL to run them (CI and `make test` do this).
func newHandler(t *testing.T) http.Handler {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping integration tests")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Wait(ctx, pool, 20*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return api.New(store.New(pool)).Routes()
}

type client struct {
	t *testing.T
	h http.Handler
}

// do sends a request and decodes the JSON response into out (if not nil).
func (c client) do(method, path string, body any, out any) int {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			c.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	if out != nil && rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: cannot decode %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code
}

func (c client) expect(want int, method, path string, body any, out any) {
	c.t.Helper()
	if got := c.do(method, path, body, out); got != want {
		c.t.Fatalf("%s %s: status = %d, want %d", method, path, got, want)
	}
}

type obj = map[string]any

func TestCatalogFlow(t *testing.T) {
	c := client{t: t, h: newHandler(t)}
	sfx := fmt.Sprint(time.Now().UnixNano())

	// Category tree: root > child > grandchild.
	var root, child, grand struct {
		ID int64 `json:"id"`
	}
	c.expect(201, "POST", "/categories", obj{"name": "Root " + sfx}, &root)
	c.expect(201, "POST", "/categories", obj{"name": "Child", "parent_id": root.ID}, &child)
	c.expect(201, "POST", "/categories", obj{"name": "Grand", "parent_id": child.ID}, &grand)
	// Sibling names are unique, ignoring case.
	c.expect(409, "POST", "/categories", obj{"name": "child", "parent_id": root.ID}, nil)
	c.expect(422, "POST", "/categories", obj{"name": "Orphan", "parent_id": 999999999}, nil)

	var tree []struct {
		ID   int64  `json:"id"`
		Path string `json:"path"`
	}
	c.expect(200, "GET", "/categories/tree", nil, &tree)
	wantPath := "Root " + sfx + " > Child > Grand"
	found := false
	for _, n := range tree {
		if n.ID == grand.ID && n.Path == wantPath {
			found = true
		}
	}
	if !found {
		t.Fatalf("category tree does not contain %q", wantPath)
	}

	// Supplier + warehouse.
	var sup, wh struct {
		ID int64 `json:"id"`
	}
	c.expect(201, "POST", "/suppliers", obj{"name": "Supplier " + sfx}, &sup)
	c.expect(201, "POST", "/warehouses", obj{"code": "W" + sfx, "name": "Test warehouse"}, &wh)

	// Product in the deepest category.
	var prod struct {
		ID int64 `json:"id"`
	}
	sku := "SKU-" + sfx
	body := obj{"sku": sku, "name": "Test Widget", "category_id": grand.ID, "unit_price_cents": 10000}
	c.expect(201, "POST", "/products", body, &prod)
	// Duplicate SKU, then a category that does not exist.
	c.expect(409, "POST", "/products", body, nil)
	c.expect(422, "POST", "/products", obj{"sku": "X" + sfx, "name": "n", "category_id": 999999999}, nil)
	c.expect(400, "POST", "/products", obj{"sku": "", "name": "n", "category_id": 1}, nil)

	// Many-to-many: product <-> supplier with cost data.
	pid := fmt.Sprint(prod.ID)
	c.expect(200, "POST", "/products/"+pid+"/suppliers",
		obj{"supplier_id": sup.ID, "cost_cents": 6000, "lead_time_days": 4, "is_preferred": true}, nil)
	c.expect(422, "POST", "/products/"+pid+"/suppliers", obj{"supplier_id": 999999999, "cost_cents": 1}, nil)

	// Stock: cannot go negative, then receive and sell.
	mv := func(delta int, reason string) obj {
		return obj{"product_id": prod.ID, "warehouse_id": wh.ID, "delta": delta, "reason": reason}
	}
	c.expect(409, "POST", "/stock/movements", mv(-5, "sale"), nil)
	var res struct {
		QuantityAfter int `json:"quantity_after"`
	}
	c.expect(201, "POST", "/stock/movements", mv(10, "purchase"), &res)
	if res.QuantityAfter != 10 {
		t.Fatalf("quantity after purchase = %d, want 10", res.QuantityAfter)
	}
	c.expect(201, "POST", "/stock/movements", mv(-3, "sale"), &res)
	if res.QuantityAfter != 7 {
		t.Fatalf("quantity after sale = %d, want 7", res.QuantityAfter)
	}
	c.expect(409, "POST", "/stock/movements", mv(-8, "sale"), nil)
	c.expect(400, "POST", "/stock/movements", mv(1, "gift"), nil)

	// The failed movements must have been rolled back: only 2 rows in history.
	var history []obj
	c.expect(200, "GET", "/products/"+pid+"/movements", nil, &history)
	if len(history) != 2 {
		t.Fatalf("movement history has %d rows, want 2", len(history))
	}

	// Low-stock report: quantity 7 <= reorder level 10.
	c.expect(200, "PUT", "/stock/levels", obj{"product_id": prod.ID, "warehouse_id": wh.ID, "reorder_level": 10}, nil)
	var low []struct {
		ProductID         int64   `json:"product_id"`
		Shortfall         int     `json:"shortfall"`
		SuggestedSupplier *string `json:"suggested_supplier"`
	}
	c.expect(200, "GET", "/reports/low-stock", nil, &low)
	foundLow := false
	for _, r := range low {
		if r.ProductID == prod.ID {
			foundLow = true
			if r.Shortfall != 3 || r.SuggestedSupplier == nil || *r.SuggestedSupplier != "Supplier "+sfx {
				t.Fatalf("unexpected low-stock row: %+v", r)
			}
		}
	}
	if !foundLow {
		t.Fatal("product missing from low-stock report")
	}

	// Filtering by the ROOT category must include products in descendants.
	var list []struct {
		ID         int64 `json:"id"`
		TotalStock int64 `json:"total_stock"`
	}
	c.expect(200, "GET", fmt.Sprintf("/products?category_id=%d", root.ID), nil, &list)
	if len(list) != 1 || list[0].ID != prod.ID || list[0].TotalStock != 7 {
		t.Fatalf("unexpected product list: %+v", list)
	}
	c.expect(200, "GET", fmt.Sprintf("/products?supplier_id=%d&q=widget", sup.ID), nil, &list)
	if len(list) != 1 {
		t.Fatalf("supplier filter returned %d products, want 1", len(list))
	}

	// Detail view.
	var detail struct {
		CategoryPath string `json:"category_path"`
		Suppliers    []obj  `json:"suppliers"`
		Stock        []obj  `json:"stock"`
	}
	c.expect(200, "GET", "/products/"+pid, nil, &detail)
	if detail.CategoryPath != wantPath || len(detail.Suppliers) != 1 || len(detail.Stock) != 1 {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	// Reports that aggregate across the tree must run and include our root.
	var value []struct {
		CategoryID       int64 `json:"category_id"`
		UnitsInStock     int64 `json:"units_in_stock"`
		RetailValueCents int64 `json:"retail_value_cents"`
	}
	c.expect(200, "GET", "/reports/inventory-value", nil, &value)
	foundValue := false
	for _, v := range value {
		if v.CategoryID == root.ID {
			foundValue = true
			if v.UnitsInStock != 7 || v.RetailValueCents != 70000 {
				t.Fatalf("unexpected inventory value: %+v", v)
			}
		}
	}
	if !foundValue {
		t.Fatal("root category missing from inventory-value report")
	}

	var margins []struct {
		ProductID     int64    `json:"product_id"`
		MarginPercent *float64 `json:"margin_percent"`
	}
	c.expect(200, "GET", "/reports/best-margins", nil, &margins)
	foundMargin := false
	for _, m := range margins {
		if m.ProductID == prod.ID {
			foundMargin = true
			if m.MarginPercent == nil || *m.MarginPercent != 40.0 {
				t.Fatalf("unexpected margin: %+v", m)
			}
		}
	}
	if !foundMargin {
		t.Fatal("product missing from best-margins report")
	}

	// Referential integrity on delete: product has movements, so it is protected.
	c.expect(409, "DELETE", "/products/"+pid, nil, nil)
	c.expect(404, "GET", "/products/999999999", nil, nil)
}
