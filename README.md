# Inventory Catalog API

[![CI](https://github.com/homero-pessoa-dev/inventory-catalog-api/actions/workflows/ci.yml/badge.svg)](https://github.com/homero-pessoa-dev/inventory-catalog-api/actions/workflows/ci.yml)

A product catalog and stock API written in **Go** on top of **PostgreSQL**, runnable with a single `docker compose up`.

The goal of this project is **relational modelling and hand-written SQL**: there is no ORM, every query lives in [`internal/store`](internal/store) and the business rules (non-negative stock, unique SKUs, one preferred supplier per product...) are enforced by the database schema itself, not just by application code.

## What it demonstrates

| Topic | Where |
|---|---|
| Self-referencing hierarchy (category tree) | `categories.parent_id`, recursive CTEs |
| One-to-many | category → products, product → stock movements |
| Optional relationships and join types | `products.brand_id` is nullable; brands may have no products. `INNER`, `LEFT`, `RIGHT` and `FULL` joins return different rows (`/reports/brand-product-join`) |
| Many-to-many **with attributes** | `product_suppliers` (cost, lead time), `stock_levels` (quantity, reorder level) |
| Constraints as business rules | `CHECK`, `UNIQUE`, partial unique index, composite primary keys, `ON DELETE RESTRICT/CASCADE` |
| Transactions | stock movement + stock level update are atomic |
| Advanced queries | recursive CTEs (up and down), `LATERAL` joins, window functions, conditional aggregation |
| Testing against a real database | integration tests run in CI with a PostgreSQL service |

See [docs/SQL_GUIDE.md](docs/SQL_GUIDE.md) for a walkthrough of the most interesting queries.

## Data model

```mermaid
erDiagram
    categories ||--o{ categories : "parent_id"
    categories ||--o{ products : "category_id"
    brands |o--o{ products : "brand_id (optional)"
    products ||--o{ product_suppliers : ""
    suppliers ||--o{ product_suppliers : ""
    products ||--o{ stock_levels : ""
    warehouses ||--o{ stock_levels : ""
    products ||--o{ stock_movements : ""
    warehouses ||--o{ stock_movements : ""

    categories {
        bigint id PK
        text name
        bigint parent_id FK
    }
    products {
        bigint id PK
        text sku UK
        text name
        bigint category_id FK
        bigint brand_id FK "nullable"
        bigint unit_price_cents
        boolean active
    }
    brands {
        bigint id PK
        text name UK
    }
    suppliers {
        bigint id PK
        text name UK
    }
    product_suppliers {
        bigint product_id PK,FK
        bigint supplier_id PK,FK
        bigint cost_cents
        int lead_time_days
        boolean is_preferred
    }
    warehouses {
        bigint id PK
        text code UK
        text name
    }
    stock_levels {
        bigint product_id PK,FK
        bigint warehouse_id PK,FK
        int quantity
        int reorder_level
    }
    stock_movements {
        bigint id PK
        bigint product_id FK
        bigint warehouse_id FK
        int delta
        text reason
    }
```

The full DDL, with comments, is in [`internal/db/migrations/001_init.sql`](internal/db/migrations/001_init.sql) and [`002_brands.sql`](internal/db/migrations/002_brands.sql). Prices are stored as integer cents to avoid floating-point errors.

## Running it

Requirements: Docker with Compose.

```bash
make up          # builds the API, starts PostgreSQL, applies migrations, loads demo data
curl localhost:8080/healthz
```

Demo data (categories, suppliers, warehouses, products, stock) is loaded because `SEED_DATA=true` in `docker-compose.yml`. Remove it to start with an empty catalog.

Other commands: `make logs`, `make psql` (SQL shell in the database), `make down`, `make reset` (also deletes the data).

### Configuration

| Variable | Default | Description |
|---|---|---|
| `DATABASE_URL` | – (required) | PostgreSQL connection string |
| `PORT` | `8080` | HTTP port |
| `SEED_DATA` | `false` | Load demo data when the catalog is empty |

## API

All bodies are JSON. Money values are in cents. Errors look like `{"error": "..."}`.

| Method | Path | Description |
|---|---|---|
| GET | `/healthz` | Liveness check |
| POST | `/categories` | Create a category (`name`, optional `parent_id`) |
| GET | `/categories/tree` | Whole hierarchy, flattened depth-first, with `path` and `depth` |
| POST / GET | `/brands` | Create a brand / list brands with their `product_count` (brands without products show 0) |
| POST / GET | `/suppliers` | Create / list suppliers |
| POST / GET | `/warehouses` | Create / list warehouses |
| POST | `/products` | Create a product (`brand_id` is optional) |
| GET | `/products` | List with filters: `q`, `category_id` (includes subcategories), `brand_id`, `supplier_id`, `active`, `limit`, `offset` |
| GET | `/products/{id}` | Detail: category path, suppliers, stock per warehouse |
| PUT | `/products/{id}` | Replace a product |
| DELETE | `/products/{id}` | Delete (409 if it has stock history) |
| POST | `/products/{id}/suppliers` | Link/update a supplier with cost and lead time |
| GET | `/products/{id}/movements` | Stock history, newest first |
| POST | `/stock/movements` | Record a movement (`delta` ≠ 0, `reason`); 409 if stock would go negative |
| PUT | `/stock/levels` | Set the reorder level for a product in a warehouse |
| GET | `/reports/brands-without-products` | Brands nobody uses yet (anti-join) |
| GET | `/reports/brand-product-join?type=` | Brands x products with `inner`, `left`, `right` or `full` join, to compare them |
| GET | `/reports/low-stock` | Items at or below reorder level, with the supplier to buy from |
| GET | `/reports/inventory-value` | Retail value of stock rolled up to top-level categories |
| GET | `/reports/best-margins` | Margin of each product using its cheapest supplier |

### Example session

```bash
# Everything under "Electronics", including Computers > Laptops
curl "localhost:8080/products?category_id=1"

# Compare join types (demo data: brand "Orbit" has no products, the desk has no brand)
curl "localhost:8080/reports/brand-product-join?type=inner"   # only matched pairs
curl "localhost:8080/reports/brand-product-join?type=left"    # + brands without products
curl "localhost:8080/reports/brand-product-join?type=right"   # + products without a brand
curl "localhost:8080/reports/brand-product-join?type=full"    # both

# Products of one brand
curl "localhost:8080/products?brand_id=1"

# One product with its category path, suppliers and stock
curl localhost:8080/products/1

# Sell 30 units of product 3 from warehouse 1
curl -X POST localhost:8080/stock/movements \
  -H 'Content-Type: application/json' \
  -d '{"product_id":3,"warehouse_id":1,"delta":-30,"reason":"sale"}'

# What should be reordered?
curl localhost:8080/reports/low-stock
```

Trying to sell more than is in stock returns `409 Conflict` and leaves no trace in the movement history, because the movement and the stock update share one transaction.

## Project layout

```
cmd/api/                  entrypoint: config, migrations, graceful shutdown
internal/db/              embedded SQL migrations, seed data, migration runner
internal/store/           all SQL queries (pgx, no ORM)
internal/api/             HTTP handlers (net/http), error mapping, integration tests
docs/SQL_GUIDE.md         annotated tour of the queries
```

## Tests

Integration tests need a database. With Docker:

```bash
make test
```

CI (GitHub Actions) runs `gofmt`, `go vet`, the tests with the race detector against a PostgreSQL service, and a Docker Compose smoke test.

## License

[MIT](LICENSE)
