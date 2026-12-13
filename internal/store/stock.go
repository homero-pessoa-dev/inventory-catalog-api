package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type MovementInput struct {
	ProductID   int64
	WarehouseID int64
	Delta       int
	Reason      string
	Note        *string
}

// RecordMovement appends a row to stock_movements and applies the delta to
// stock_levels in one transaction. The CHECK constraint on stock_levels
// guarantees the quantity can never go negative: if it would, the whole
// transaction (including the movement row) is rolled back.
func (s *Store) RecordMovement(ctx context.Context, in MovementInput) (MovementResult, error) {
	var res MovementResult

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	res.Movement, err = one[StockMovement](tx.Query(ctx, `
		INSERT INTO stock_movements (product_id, warehouse_id, delta, reason, note)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, product_id, warehouse_id, delta, reason, note, created_at`,
		in.ProductID, in.WarehouseID, in.Delta, in.Reason, in.Note))
	if err != nil {
		return res, err
	}

	// Update the existing row first. A CHECK constraint is validated against the
	// row being inserted *before* ON CONFLICT is resolved, so a single upsert
	// with a negative delta would always be rejected.
	err = tx.QueryRow(ctx, `
		UPDATE stock_levels SET quantity = quantity + $3
		WHERE product_id = $1 AND warehouse_id = $2
		RETURNING quantity`,
		in.ProductID, in.WarehouseID, in.Delta).Scan(&res.QuantityAfter)
	if errors.Is(err, pgx.ErrNoRows) {
		// First movement for this product in this warehouse. A negative delta
		// here violates the CHECK constraint, which is the correct outcome
		// (nothing to sell). The conflict clause covers a concurrent first insert.
		err = tx.QueryRow(ctx, `
			INSERT INTO stock_levels (product_id, warehouse_id, quantity)
			VALUES ($1, $2, $3)
			ON CONFLICT (product_id, warehouse_id)
			DO UPDATE SET quantity = stock_levels.quantity + EXCLUDED.quantity
			RETURNING quantity`,
			in.ProductID, in.WarehouseID, in.Delta).Scan(&res.QuantityAfter)
	}
	if err != nil {
		return res, err
	}
	return res, tx.Commit(ctx)
}

// ListMovements returns the audit trail of one product, newest first.
func (s *Store) ListMovements(ctx context.Context, productID int64, limit, offset int) ([]StockMovement, error) {
	return collect[StockMovement](s.query(ctx, `
		SELECT id, product_id, warehouse_id, delta, reason, note, created_at
		FROM stock_movements
		WHERE product_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, productID, limit, offset))
}

// SetReorderLevel creates the stock row if needed and sets its reorder level.
func (s *Store) SetReorderLevel(ctx context.Context, productID, warehouseID int64, level int) (StockLevel, error) {
	return one[StockLevel](s.query(ctx, `
		INSERT INTO stock_levels (product_id, warehouse_id, quantity, reorder_level)
		VALUES ($1, $2, 0, $3)
		ON CONFLICT (product_id, warehouse_id)
		DO UPDATE SET reorder_level = EXCLUDED.reorder_level
		RETURNING product_id, warehouse_id, quantity, reorder_level`,
		productID, warehouseID, level))
}
