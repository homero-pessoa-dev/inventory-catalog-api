-- Product catalog + inventory schema.
--
-- Relationships modelled here:
--   categories      1 --< categories        (self-reference: category tree)
--   categories      1 --< products
--   products        >--< suppliers          (via product_suppliers)
--   products        >--< warehouses         (via stock_levels)
--   stock_levels    1 --< stock_movements   (audit trail, per product + warehouse)

CREATE TABLE categories (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL CHECK (length(trim(name)) > 0),
    parent_id  BIGINT      REFERENCES categories (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Sibling categories must have unique names; COALESCE makes root categories
-- (parent_id IS NULL) participate in the uniqueness check as well.
CREATE UNIQUE INDEX categories_parent_name_key
    ON categories (COALESCE(parent_id, 0), lower(name));
CREATE INDEX categories_parent_idx ON categories (parent_id);

CREATE TABLE suppliers (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL CHECK (length(trim(name)) > 0),
    email      TEXT,
    phone      TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX suppliers_name_key ON suppliers (lower(name));

CREATE TABLE products (
    id               BIGSERIAL PRIMARY KEY,
    sku              TEXT        NOT NULL UNIQUE CHECK (length(trim(sku)) > 0),
    name             TEXT        NOT NULL CHECK (length(trim(name)) > 0),
    description      TEXT        NOT NULL DEFAULT '',
    category_id      BIGINT      NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    unit_price_cents BIGINT      NOT NULL CHECK (unit_price_cents >= 0),
    active           BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX products_category_idx ON products (category_id);

-- Many-to-many: a product can be bought from several suppliers, each with its
-- own cost and lead time. The relationship itself carries data.
CREATE TABLE product_suppliers (
    product_id     BIGINT  NOT NULL REFERENCES products (id)  ON DELETE CASCADE,
    supplier_id    BIGINT  NOT NULL REFERENCES suppliers (id) ON DELETE RESTRICT,
    supplier_sku   TEXT,
    cost_cents     BIGINT  NOT NULL CHECK (cost_cents >= 0),
    lead_time_days INTEGER NOT NULL DEFAULT 0 CHECK (lead_time_days >= 0),
    is_preferred   BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (product_id, supplier_id)
);
CREATE INDEX product_suppliers_supplier_idx ON product_suppliers (supplier_id);
-- At most one preferred supplier per product (partial unique index).
CREATE UNIQUE INDEX product_suppliers_one_preferred
    ON product_suppliers (product_id) WHERE is_preferred;

CREATE TABLE warehouses (
    id         BIGSERIAL PRIMARY KEY,
    code       TEXT        NOT NULL UNIQUE CHECK (length(trim(code)) > 0),
    name       TEXT        NOT NULL CHECK (length(trim(name)) > 0),
    location   TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Many-to-many between products and warehouses, carrying the current quantity.
CREATE TABLE stock_levels (
    product_id    BIGINT  NOT NULL REFERENCES products (id)   ON DELETE CASCADE,
    warehouse_id  BIGINT  NOT NULL REFERENCES warehouses (id) ON DELETE RESTRICT,
    quantity      INTEGER NOT NULL DEFAULT 0,
    reorder_level INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (product_id, warehouse_id),
    CONSTRAINT stock_levels_quantity_nonnegative CHECK (quantity >= 0),
    CONSTRAINT stock_levels_reorder_nonnegative  CHECK (reorder_level >= 0)
);
CREATE INDEX stock_levels_warehouse_idx ON stock_levels (warehouse_id);

-- Append-only history. stock_levels.quantity is always the sum of the deltas.
CREATE TABLE stock_movements (
    id           BIGSERIAL PRIMARY KEY,
    product_id   BIGINT      NOT NULL REFERENCES products (id)   ON DELETE RESTRICT,
    warehouse_id BIGINT      NOT NULL REFERENCES warehouses (id) ON DELETE RESTRICT,
    delta        INTEGER     NOT NULL CHECK (delta <> 0),
    reason       TEXT        NOT NULL
        CHECK (reason IN ('purchase', 'sale', 'adjustment', 'return', 'transfer_in', 'transfer_out')),
    note         TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX stock_movements_product_idx ON stock_movements (product_id, created_at DESC);
