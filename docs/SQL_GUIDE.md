# SQL guide

A tour of the queries that make this project interesting. Everything below can be run with `make psql` after `make up` (the demo data is loaded). All of it lives in [`internal/store`](../internal/store).

## 0. Joins: INNER, LEFT, RIGHT and FULL

The schema has two "orphan" situations on purpose: a **brand with no products** and a **product with no brand** (`products.brand_id` is nullable). With the demo data, the brand *Orbit* has no products and the *Standing Desk* has no brand. The same query returns different rows depending on the join:

```sql
SELECT b.name AS brand, p.name AS product
FROM brands b
<JOIN> products p ON p.brand_id = b.id
ORDER BY b.name NULLS LAST, p.name;
```

| Join | Rows returned | Orbit (no products) | Standing Desk (no brand) |
|---|---|---|---|
| `INNER JOIN` | only pairs that match on both sides | missing | missing |
| `LEFT JOIN` | every brand, matched or not | `Orbit, NULL` | missing |
| `RIGHT JOIN` | every product, matched or not | missing | `NULL, Standing Desk` |
| `FULL OUTER JOIN` | everything from both sides | `Orbit, NULL` | `NULL, Standing Desk` |

Try them live: `GET /reports/brand-product-join?type=inner|left|right|full`.

Two related patterns:

```sql
-- Anti-join: brands that have no products (LEFT JOIN, then keep the unmatched rows)
SELECT b.* FROM brands b LEFT JOIN products p ON p.brand_id = b.id WHERE p.id IS NULL;

-- Counting with a LEFT JOIN: COUNT(p.id) ignores the NULL row, COUNT(*) would report 1 for Orbit
SELECT b.name, COUNT(p.id) AS products
FROM brands b LEFT JOIN products p ON p.brand_id = b.id
GROUP BY b.id, b.name;
```

Searching products by brand and category is an `INNER JOIN` with categories plus a `LEFT JOIN` with brands (a product without a brand must still be listed): see `ListProducts` in `internal/store/catalog.go`.

## 1. A category tree with a recursive CTE

Categories reference themselves through `parent_id`. To list the whole tree with a readable path:

```sql
WITH RECURSIVE tree AS (
    SELECT id, name, parent_id, 0 AS depth, name AS path
    FROM categories
    WHERE parent_id IS NULL                       -- anchor: the roots
    UNION ALL
    SELECT c.id, c.name, c.parent_id, t.depth + 1, t.path || ' > ' || c.name
    FROM categories c
    JOIN tree t ON c.parent_id = t.id             -- step: children of what we have
)
SELECT * FROM tree ORDER BY path;
```

Result with demo data: `Electronics`, `Electronics > Accessories`, `Electronics > Computers`, `Electronics > Computers > Laptops`, `Office`, `Office > Furniture`.

## 2. "Everything under Electronics": walking down the tree

`GET /products?category_id=1` must also return products filed under *Laptops*. The same recursive idea expands one category into its whole subtree:

```sql
WITH RECURSIVE subtree AS (
    SELECT id FROM categories WHERE id = 1
    UNION ALL
    SELECT c.id FROM categories c JOIN subtree st ON c.parent_id = st.id
)
SELECT p.* FROM products p WHERE p.category_id IN (SELECT id FROM subtree);
```

## 3. The category path of a product: walking up the tree

```sql
WITH RECURSIVE ancestors AS (
    SELECT id, parent_id, name, 1 AS lvl FROM categories WHERE id = 5
    UNION ALL
    SELECT c.id, c.parent_id, c.name, a.lvl + 1
    FROM categories c JOIN ancestors a ON c.id = a.parent_id
)
SELECT string_agg(name, ' > ' ORDER BY lvl DESC) FROM ancestors;
-- Electronics > Computers > Laptops
```

## 4. Many-to-many with data on the relationship

`product_suppliers` is not just a join table: it stores `cost_cents`, `lead_time_days` and `is_preferred`. Two rules are enforced by the schema:

- the primary key `(product_id, supplier_id)` prevents duplicate links;
- a **partial unique index** allows at most one preferred supplier per product:

```sql
CREATE UNIQUE INDEX product_suppliers_one_preferred
    ON product_suppliers (product_id) WHERE is_preferred;
```

## 5. Low stock with the best supplier: `LATERAL`

For every stock row at or below its reorder level, pick the supplier to buy from (preferred first, then cheapest). A `LATERAL` subquery can reference the outer row, which a plain join cannot:

```sql
SELECT p.sku, w.code, sl.quantity, sl.reorder_level, best.name AS supplier, best.cost_cents
FROM stock_levels sl
JOIN products p   ON p.id = sl.product_id
JOIN warehouses w ON w.id = sl.warehouse_id
LEFT JOIN LATERAL (
    SELECT s.name, ps.cost_cents
    FROM product_suppliers ps JOIN suppliers s ON s.id = ps.supplier_id
    WHERE ps.product_id = p.id
    ORDER BY ps.is_preferred DESC, ps.cost_cents
    LIMIT 1
) best ON TRUE
WHERE p.active AND sl.quantity <= sl.reorder_level;
```

## 6. Rolling stock value up to top-level categories

A recursive CTE maps *every* category to its root; then ordinary joins and `GROUP BY` do the rest. Products in *Laptops* count towards *Electronics*:

```sql
WITH RECURSIVE category_roots AS (
    SELECT id, id AS root_id FROM categories WHERE parent_id IS NULL
    UNION ALL
    SELECT c.id, cr.root_id FROM categories c JOIN category_roots cr ON c.parent_id = cr.id
)
SELECT root.name,
       COUNT(DISTINCT p.id)                              AS products,
       COALESCE(SUM(sl.quantity), 0)                     AS units,
       COALESCE(SUM(sl.quantity::bigint * p.unit_price_cents), 0) AS retail_value_cents
FROM categories root
JOIN category_roots cr ON cr.root_id = root.id
LEFT JOIN products p       ON p.category_id = cr.id
LEFT JOIN stock_levels sl  ON sl.product_id = p.id
GROUP BY root.id, root.name
ORDER BY retail_value_cents DESC;
```

`LEFT JOIN`s keep categories without products or stock in the result (with zeros) instead of silently dropping them.

## 7. Cheapest supplier per product: window functions

`ROW_NUMBER() OVER (PARTITION BY ...)` numbers each product's suppliers by cost; keeping `rn = 1` leaves one row per product:

```sql
SELECT * FROM (
    SELECT p.sku, s.name AS supplier, ps.cost_cents,
           ROW_NUMBER() OVER (PARTITION BY p.id ORDER BY ps.cost_cents, s.name) AS rn
    FROM products p
    JOIN product_suppliers ps ON ps.product_id = p.id
    JOIN suppliers s ON s.id = ps.supplier_id
) ranked
WHERE rn = 1;
```

## 8. Atomic stock movements

Two steps run in one transaction (`internal/store/stock.go`):

```sql
INSERT INTO stock_movements (product_id, warehouse_id, delta, reason) VALUES ($1, $2, $3, $4);

UPDATE stock_levels SET quantity = quantity + $3
WHERE product_id = $1 AND warehouse_id = $2;
-- if no row was updated (first movement in this warehouse):
INSERT INTO stock_levels (product_id, warehouse_id, quantity) VALUES ($1, $2, $3);
```

A single `INSERT ... ON CONFLICT DO UPDATE` looks tempting, but PostgreSQL validates `CHECK` constraints against the row being *inserted* before it resolves the conflict, so a negative delta (a sale) would always be rejected. Updating first avoids that.

The `CHECK (quantity >= 0)` on `stock_levels` rejects an oversell. Because both statements share the transaction, the rejected movement is rolled back too, so `stock_levels.quantity` always equals the sum of `stock_movements.delta` for that product and warehouse. You can verify that invariant with:

```sql
SELECT sl.product_id, sl.warehouse_id, sl.quantity, COALESCE(SUM(m.delta), 0) AS from_history
FROM stock_levels sl
LEFT JOIN stock_movements m USING (product_id, warehouse_id)
GROUP BY sl.product_id, sl.warehouse_id, sl.quantity
HAVING sl.quantity <> COALESCE(SUM(m.delta), 0);   -- should return no rows
```

(The demo data inserts one initial `purchase` movement per stock row so this holds from the start.)

## Exercises

Ideas to practise on top of this schema:

1. Products with no supplier at all (`LEFT JOIN ... WHERE ps.product_id IS NULL`).
2. Suppliers ranked by how many products they are the *only* source for.
3. Monthly sales per category using `date_trunc('month', created_at)` over `stock_movements WHERE reason = 'sale'`.
4. Products whose stock is spread across every warehouse vs. concentrated in one.
