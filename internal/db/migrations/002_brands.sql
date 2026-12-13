-- Brands. A product may belong to one brand (brand_id is nullable on purpose),
-- and a brand may exist without any product. Those two "orphan" cases are what
-- make INNER / LEFT / RIGHT / FULL joins return different results.

CREATE TABLE brands (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL CHECK (length(trim(name)) > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX brands_name_key ON brands (lower(name));

ALTER TABLE products
    ADD COLUMN brand_id BIGINT REFERENCES brands (id) ON DELETE RESTRICT;
CREATE INDEX products_brand_idx ON products (brand_id);
