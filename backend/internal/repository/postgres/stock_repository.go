package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type StockRepository struct {
	db DB
}

func NewStockRepository(db DB) *StockRepository {
	return &StockRepository{db: db}
}

func (r *StockRepository) Add(ctx context.Context, s *domain.Stock) error {
	const q = `INSERT INTO stocks (warehouse_id, product_id, quantity, reserved_quantity) VALUES ($1, $2, $3, $4)`
	_, err := r.db.Exec(ctx, q, s.WarehouseID, s.ProductID, s.Quantity, s.ReservedQuantity)
	if err != nil {
		if IsUniqueViolation(err) {
			return domain.ErrStockAlreadyExists
		}
		return fmt.Errorf("insert stock: %w", err)
	}
	return nil
}

func (r *StockRepository) Get(ctx context.Context, warehouseID, productID uuid.UUID) (*domain.Stock, error) {
	const q = `SELECT warehouse_id, product_id, quantity, reserved_quantity FROM stocks WHERE warehouse_id = $1 AND product_id = $2`
	return r.scanOne(r.db.QueryRow(ctx, q, warehouseID, productID))
}

func (r *StockRepository) GetForUpdate(ctx context.Context, warehouseID, productID uuid.UUID) (*domain.Stock, error) {
	const q = `SELECT warehouse_id, product_id, quantity, reserved_quantity FROM stocks WHERE warehouse_id = $1 AND product_id = $2 FOR UPDATE`
	return r.scanOne(r.db.QueryRow(ctx, q, warehouseID, productID))
}

func (r *StockRepository) GetManyForUpdate(ctx context.Context, warehouseID uuid.UUID, productIDs []uuid.UUID) ([]*domain.Stock, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	const q = `
		SELECT warehouse_id, product_id, quantity, reserved_quantity
		FROM stocks
		WHERE warehouse_id = $1 AND product_id = ANY($2)
		ORDER BY product_id
		FOR UPDATE`
	return r.scanMany(r.db.Query(ctx, q, warehouseID, productIDs))
}

func (r *StockRepository) Exists(ctx context.Context, warehouseID, productID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM stocks WHERE warehouse_id = $1 AND product_id = $2)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, warehouseID, productID).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists stock: %w", err)
	}
	return exists, nil
}

func (r *StockRepository) ListByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]*domain.Stock, error) {
	const q = `SELECT warehouse_id, product_id, quantity, reserved_quantity FROM stocks WHERE warehouse_id = $1`
	return r.scanMany(r.db.Query(ctx, q, warehouseID))
}

func (r *StockRepository) ListByWarehouseAndProducts(ctx context.Context, warehouseID uuid.UUID, productIDs []uuid.UUID) ([]*domain.Stock, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	const q = `SELECT warehouse_id, product_id, quantity, reserved_quantity FROM stocks WHERE warehouse_id = $1 AND product_id = ANY($2)`
	return r.scanMany(r.db.Query(ctx, q, warehouseID, productIDs))
}

func (r *StockRepository) GetStocksByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]*uow.ProductWithStock, error) {
	const q = `
		SELECT p.id, p.name, p.sku, p.price, p.volume, p.weight, p.items_in_box, p.photo_id,
		       c.id, c.name, c.is_active,
		       w.id, w.name,
		       s.quantity, s.reserved_quantity
		FROM stocks s
		JOIN products p ON p.id = s.product_id
		JOIN categories c ON c.id = p.category_id
		JOIN warehouses w ON w.id = s.warehouse_id
		WHERE s.warehouse_id = $1 AND p.is_active = TRUE
		ORDER BY p.name ASC`

	rows, err := r.db.Query(ctx, q, warehouseID)
	if err != nil {
		return nil, fmt.Errorf("get stocks by warehouse: %w", err)
	}
	defer rows.Close()

	var result []*uow.ProductWithStock
	for rows.Next() {
		var p uow.ProductWithStock
		var cat domain.Category
		var wh domain.WarehouseShort
		var qty, resQty int
		if err := rows.Scan(
			&p.ID, &p.Name, &p.SKU, &p.Price, &p.Volume, &p.Weight, &p.ItemsInBox, &p.PhotoID,
			&cat.ID, &cat.Name, &cat.IsActive,
			&wh.ID, &wh.Name,
			&qty, &resQty,
		); err != nil {
			return nil, fmt.Errorf("scan product with stock: %w", err)
		}
		p.Category = &cat
		p.Stock = &uow.StockSummary{
			Warehouse:         &wh,
			Quantity:          qty,
			ReservedQuantity:  resQty,
			AvailableQuantity: qty - resQty,
		}
		result = append(result, &p)
	}
	return result, rows.Err()
}

func (r *StockRepository) Update(ctx context.Context, s *domain.Stock) error {
	const q = `UPDATE stocks SET quantity = $3, reserved_quantity = $4 WHERE warehouse_id = $1 AND product_id = $2`
	_, err := r.db.Exec(ctx, q, s.WarehouseID, s.ProductID, s.Quantity, s.ReservedQuantity)
	if err != nil {
		return fmt.Errorf("update stock: %w", err)
	}
	return nil
}

func (r *StockRepository) Delete(ctx context.Context, warehouseID, productID uuid.UUID) error {
	const q = `DELETE FROM stocks WHERE warehouse_id = $1 AND product_id = $2`
	_, err := r.db.Exec(ctx, q, warehouseID, productID)
	if err != nil {
		return fmt.Errorf("delete stock: %w", err)
	}
	return nil
}

func (r *StockRepository) scanOne(row pgx.Row) (*domain.Stock, error) {
	var s domain.Stock
	err := row.Scan(&s.WarehouseID, &s.ProductID, &s.Quantity, &s.ReservedQuantity)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan stock: %w", err)
	}
	return &s, nil
}

func (r *StockRepository) scanMany(rows pgx.Rows, err error) ([]*domain.Stock, error) {
	if err != nil {
		return nil, fmt.Errorf("query stocks: %w", err)
	}
	defer rows.Close()

	var result []*domain.Stock
	for rows.Next() {
		var s domain.Stock
		if err := rows.Scan(&s.WarehouseID, &s.ProductID, &s.Quantity, &s.ReservedQuantity); err != nil {
			return nil, fmt.Errorf("scan stock: %w", err)
		}
		result = append(result, &s)
	}
	return result, rows.Err()
}
