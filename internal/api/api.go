// Package api exposes the catalog over HTTP using only the standard library.
package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/homero-pessoa-dev/inventory-catalog-api/internal/store"
)

type API struct {
	store *store.Store
}

func New(s *store.Store) *API { return &API{store: s} }

// Routes returns the fully wired handler (routes + middleware).
func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /categories", a.createCategory)
	mux.HandleFunc("GET /categories/tree", a.categoryTree)

	mux.HandleFunc("POST /brands", a.createBrand)
	mux.HandleFunc("GET /brands", a.listBrands)

	mux.HandleFunc("POST /suppliers", a.createSupplier)
	mux.HandleFunc("GET /suppliers", a.listSuppliers)

	mux.HandleFunc("POST /warehouses", a.createWarehouse)
	mux.HandleFunc("GET /warehouses", a.listWarehouses)

	mux.HandleFunc("POST /products", a.createProduct)
	mux.HandleFunc("GET /products", a.listProducts)
	mux.HandleFunc("GET /products/{id}", a.getProduct)
	mux.HandleFunc("PUT /products/{id}", a.updateProduct)
	mux.HandleFunc("DELETE /products/{id}", a.deleteProduct)
	mux.HandleFunc("POST /products/{id}/suppliers", a.linkSupplier)
	mux.HandleFunc("GET /products/{id}/movements", a.listMovements)

	mux.HandleFunc("POST /stock/movements", a.recordMovement)
	mux.HandleFunc("PUT /stock/levels", a.setReorderLevel)

	mux.HandleFunc("GET /reports/brands-without-products", a.brandsWithoutProducts)
	mux.HandleFunc("GET /reports/brand-product-join", a.brandProductJoin)
	mux.HandleFunc("GET /reports/low-stock", a.lowStock)
	mux.HandleFunc("GET /reports/inventory-value", a.inventoryValue)
	mux.HandleFunc("GET /reports/best-margins", a.bestMargins)

	return logging(recoverer(mux))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration", time.Since(start).String())
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("panic", "value", v)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
