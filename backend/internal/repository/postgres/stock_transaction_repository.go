package postgres

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type StockTransactionRepository struct {
	db DB
}

func NewStockTransactionRepository(db DB) *StockTransactionRepository {
	return &StockTransactionRepository{db: db}
}

func (r *StockTransactionRepository) Add(ctx context.Context, tx *domain.StockTransaction) error {
	const q = `
		INSERT INTO stock_transactions (id, warehouse_id, product_id, quantity_delta, transaction_type, reference_type, reference_id, actor_type, created_by_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	_, err := r.db.Exec(ctx, q,
		tx.ID, tx.WarehouseID, tx.ProductID, tx.QuantityDelta,
		toDBEnum(tx.TransactionType), string(tx.ReferenceType), tx.ReferenceID,
		toDBEnum(tx.ActorType), tx.CreatedByID, tx.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert stock transaction: %w", err)
	}
	return nil
}

func (r *StockTransactionRepository) AcquireReferenceLock(ctx context.Context, referenceID uuid.UUID) error {
	key := int64(binary.BigEndian.Uint64(referenceID[:8]))
	const q = `SELECT pg_advisory_xact_lock($1)`
	if _, err := r.db.Exec(ctx, q, key); err != nil {
		return fmt.Errorf("acquire reference lock: %w", err)
	}
	return nil
}

func (r *StockTransactionRepository) ListByReference(ctx context.Context, referenceID uuid.UUID) ([]*domain.StockTransaction, error) {
	const q = `
		SELECT id, warehouse_id, product_id, quantity_delta, transaction_type::text, reference_type, reference_id, actor_type::text, created_by_id, created_at
		FROM stock_transactions WHERE reference_id = $1 ORDER BY created_at ASC`
	return r.scanMany(r.db.Query(ctx, q, referenceID))
}

func (r *StockTransactionRepository) ListByProduct(ctx context.Context, productID uuid.UUID) ([]*domain.StockTransaction, error) {
	const q = `
		SELECT id, warehouse_id, product_id, quantity_delta, transaction_type::text, reference_type, reference_id, actor_type::text, created_by_id, created_at
		FROM stock_transactions WHERE product_id = $1 ORDER BY created_at DESC`
	return r.scanMany(r.db.Query(ctx, q, productID))
}

func (r *StockTransactionRepository) ListByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]*domain.StockTransaction, error) {
	const q = `
		SELECT id, warehouse_id, product_id, quantity_delta, transaction_type::text, reference_type, reference_id, actor_type::text, created_by_id, created_at
		FROM stock_transactions WHERE warehouse_id = $1 ORDER BY created_at DESC`
	return r.scanMany(r.db.Query(ctx, q, warehouseID))
}

func (r *StockTransactionRepository) ListAll(ctx context.Context) ([]*domain.StockTransaction, error) {
	const q = `
		SELECT id, warehouse_id, product_id, quantity_delta, transaction_type::text, reference_type, reference_id, actor_type::text, created_by_id, created_at
		FROM stock_transactions ORDER BY created_at DESC`
	return r.scanMany(r.db.Query(ctx, q))
}

func (r *StockTransactionRepository) scanMany(rows pgx.Rows, err error) ([]*domain.StockTransaction, error) {
	if err != nil {
		return nil, fmt.Errorf("query stock transactions: %w", err)
	}
	defer rows.Close()

	var result []*domain.StockTransaction
	for rows.Next() {
		var t domain.StockTransaction
		var txTypeStr, refTypeStr, actorStr string
		if err := rows.Scan(&t.ID, &t.WarehouseID, &t.ProductID, &t.QuantityDelta, &txTypeStr, &refTypeStr, &t.ReferenceID, &actorStr, &t.CreatedByID, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan stock transaction: %w", err)
		}
		t.TransactionType = fromDBEnum[domain.StockTransactionType](txTypeStr)
		t.ReferenceType = domain.StockReferenceType(refTypeStr)
		t.ActorType = fromDBEnum[domain.TransactionActorType](actorStr)
		result = append(result, &t)
	}
	return result, rows.Err()
}
