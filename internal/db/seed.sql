-- Demo data. Only loaded when SEED_DATA=true and the catalog is still empty.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM categories) THEN
        RETURN;
    END IF;

    INSERT INTO categories (name, parent_id) VALUES ('Electronics', NULL), ('Office', NULL);
    INSERT INTO categories (name, parent_id)
        SELECT 'Computers', id FROM categories WHERE name = 'Electronics' AND parent_id IS NULL;
    INSERT INTO categories (name, parent_id)
        SELECT 'Accessories', id FROM categories WHERE name = 'Electronics' AND parent_id IS NULL;
    INSERT INTO categories (name, parent_id)
        SELECT 'Furniture', id FROM categories WHERE name = 'Office' AND parent_id IS NULL;
    INSERT INTO categories (name, parent_id)
        SELECT 'Laptops', id FROM categories WHERE name = 'Computers';

    INSERT INTO suppliers (name, email, phone) VALUES
        ('Acme Distribution', 'sales@acme.example', '+1-555-0100'),
        ('Globex Wholesale',  'orders@globex.example', '+1-555-0101'),
        ('Initech Supply',    NULL, NULL);

    INSERT INTO warehouses (code, name, location) VALUES
        ('MAIN', 'Main Warehouse', 'Sao Paulo, BR'),
        ('EAST', 'East Hub',       'Recife, BR');

    INSERT INTO products (sku, name, description, category_id, unit_price_cents)
    SELECT v.sku, v.name, v.description, c.id, v.price
    FROM (VALUES
        ('LAP-001', 'Ultrabook 14',      '14" ultrabook, 16 GB RAM',   'Laptops',     349900),
        ('LAP-002', 'Gaming Laptop 16',  '16" laptop, dedicated GPU',  'Laptops',     799900),
        ('ACC-001', 'Wireless Mouse',    'Ergonomic 2.4 GHz mouse',    'Accessories',   7900),
        ('ACC-002', 'USB-C Hub 7-in-1',  'HDMI, USB-A, SD card reader','Accessories',  19900),
        ('FUR-001', 'Standing Desk',     'Electric height-adjustable', 'Furniture',   129900)
    ) AS v (sku, name, description, cat, price)
    JOIN categories c ON c.name = v.cat;

    -- Brands: "Orbit" has no products, and the Standing Desk has no brand.
    -- Both are intentional, to show how the join types differ.
    INSERT INTO brands (name) VALUES ('Zentek'), ('Nimbus'), ('Orbit');
    UPDATE products p SET brand_id = b.id
    FROM (VALUES
        ('LAP-001', 'Zentek'),
        ('LAP-002', 'Zentek'),
        ('ACC-001', 'Nimbus'),
        ('ACC-002', 'Nimbus')
    ) AS v (sku, brand)
    JOIN brands b ON b.name = v.brand
    WHERE p.sku = v.sku;

    INSERT INTO product_suppliers (product_id, supplier_id, supplier_sku, cost_cents, lead_time_days, is_preferred)
    SELECT p.id, s.id, v.ssku, v.cost, v.lead, v.pref
    FROM (VALUES
        ('LAP-001', 'Acme Distribution', 'AC-UB14',  280000, 7,  TRUE),
        ('LAP-001', 'Globex Wholesale',  'GX-U14',   272000, 14, FALSE),
        ('LAP-002', 'Globex Wholesale',  'GX-G16',   650000, 10, TRUE),
        ('ACC-001', 'Acme Distribution', 'AC-MS1',     4200, 3,  TRUE),
        ('ACC-001', 'Initech Supply',    'IN-M-77',    3900, 5,  FALSE),
        ('ACC-002', 'Initech Supply',    'IN-HUB7',   11000, 5,  TRUE),
        ('FUR-001', 'Initech Supply',    'IN-DESK',   90000, 21, TRUE)
    ) AS v (sku, sup, ssku, cost, lead, pref)
    JOIN products p ON p.sku = v.sku
    JOIN suppliers s ON s.name = v.sup;

    INSERT INTO stock_levels (product_id, warehouse_id, quantity, reorder_level)
    SELECT p.id, w.id, v.qty, v.reorder
    FROM (VALUES
        ('LAP-001', 'MAIN', 25, 10),
        ('LAP-001', 'EAST',  3, 10),
        ('LAP-002', 'MAIN',  4,  5),
        ('ACC-001', 'MAIN',120, 50),
        ('ACC-001', 'EAST', 40, 50),
        ('ACC-002', 'MAIN', 60, 20),
        ('FUR-001', 'MAIN',  0,  5)
    ) AS v (sku, wh, qty, reorder)
    JOIN products p ON p.sku = v.sku
    JOIN warehouses w ON w.code = v.wh;

    -- One "purchase" movement per stock level so the history matches the quantities.
    INSERT INTO stock_movements (product_id, warehouse_id, delta, reason, note)
    SELECT product_id, warehouse_id, quantity, 'purchase', 'Initial stock (seed data)'
    FROM stock_levels WHERE quantity > 0;
END
$$;
