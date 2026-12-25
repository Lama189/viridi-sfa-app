package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type OrderItemRepository struct {
	db DB
}

func NewOrderItemRepository(db DB) *OrderItemRepository {
	return &OrderItemRepository{db: db}
}

func (r *OrderItemRepository) Add(ctx context.Context, item *domain.OrderItem) error {
	const q = `
		INSERT INTO order_items (id, order_id, product_id, quantity, price_at_order, total_volume)
		VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.db.Exec(ctx, q, item.ID, item.OrderID, item.ProductID, item.Quantity, item.PriceAtOrder, item.TotalVolume)
	if err != nil {
		return fmt.Errorf("insert order item: %w", err)
	}
	return nil
}

func (r *OrderItemRepository) ListByOrder(ctx context.Context, orderID uuid.UUID) ([]*domain.OrderItem, error) {
	return r.listByOrders(ctx, []uuid.UUID{orderID})
}

func (r *OrderItemRepository) listByOrders(ctx context.Context, orderIDs []uuid.UUID) ([]*domain.OrderItem, error) {
	const q = `
		SELECT oi.id, oi.order_id, oi.product_id, oi.quantity, oi.price_at_order, oi.total_volume, p.name, p.sku
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = ANY($1)
		ORDER BY p.name, oi.id`
	rows, err := r.db.Query(ctx, q, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	defer rows.Close()

	var result []*domain.OrderItem
	for rows.Next() {
		var item domain.OrderItem
		var prodName string
		var prodSKU *string
		if err := rows.Scan(&item.ID, &item.OrderID, &item.ProductID, &item.Quantity, &item.PriceAtOrder, &item.TotalVolume, &prodName, &prodSKU); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		item.ProductName = &prodName
		item.Product = &domain.ProductShort{
			ID:   item.ProductID,
			Name: prodName,
			Code: prodSKU,
		}
		result = append(result, &item)
	}
	return result, rows.Err()
}

func (r *OrderItemRepository) DeleteByOrder(ctx context.Context, orderID uuid.UUID) error {
	const q = `DELETE FROM order_items WHERE order_id = $1`
	_, err := r.db.Exec(ctx, q, orderID)
	if err != nil {
		return fmt.Errorf("delete order items: %w", err)
	}
	return nil
}
