package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type OrderRepository struct {
	db DB
}

func NewOrderRepository(db DB) *OrderRepository {
	return &OrderRepository{db: db}
}

func (r *OrderRepository) Add(ctx context.Context, o *domain.Order) error {
	const q = `
		INSERT INTO orders (
			id, warehouse_id, created_by_id, retail_point_id, source_visit_id,
			planned_visit_id, actual_visit_id, status, payment_method, payment_status,
			payment_provider, payment_ref, paid_at, total_amount, total_volume, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`
	var payProv *string
	if o.PaymentProvider != nil {
		s := string(*o.PaymentProvider)
		payProv = &s
	}
	_, err := r.db.Exec(ctx, q,
		o.ID, o.WarehouseID, o.CreatedByID, o.RetailPointID, o.SourceVisitID,
		o.PlannedVisitID, o.ActualVisitID, toDBEnum(o.Status),
		string(o.PaymentMethod), string(o.PaymentStatus), payProv, o.PaymentRef, o.PaidAt,
		o.TotalAmount, o.TotalVolume, o.CreatedAt, o.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	return nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	const q = `
		SELECT id, warehouse_id, created_by_id, retail_point_id, source_visit_id,
		       planned_visit_id, actual_visit_id, status::text, payment_method, payment_status,
		       payment_provider, payment_ref, paid_at, total_amount, total_volume, created_at, updated_at
		FROM orders WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *OrderRepository) GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	const q = `
		SELECT id, warehouse_id, created_by_id, retail_point_id, source_visit_id,
		       planned_visit_id, actual_visit_id, status::text, payment_method, payment_status,
		       payment_provider, payment_ref, paid_at, total_amount, total_volume, created_at, updated_at
		FROM orders WHERE id = $1 FOR UPDATE`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *OrderRepository) GetByIDHydrated(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	o, err := r.GetByID(ctx, id)
	if err != nil || o == nil {
		return nil, err
	}
	if err := r.Hydrate(ctx, []*domain.Order{o}); err != nil {
		return nil, err
	}
	return o, nil
}

func (r *OrderRepository) Hydrate(ctx context.Context, orders []*domain.Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(orders))
	byID := make(map[uuid.UUID]*domain.Order, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
		byID[o.ID] = o
	}
	if err := r.hydrateRelations(ctx, ids, byID); err != nil {
		return err
	}
	items, err := NewOrderItemRepository(r.db).listByOrders(ctx, ids)
	if err != nil {
		return err
	}
	for _, o := range orders {
		o.Items = make([]*domain.OrderItem, 0)
	}
	for _, item := range items {
		o := byID[item.OrderID]
		o.Items = append(o.Items, item)
	}
	return nil
}

func (r *OrderRepository) hydrateRelations(ctx context.Context, ids []uuid.UUID, byID map[uuid.UUID]*domain.Order) error {
	const q = `
		SELECT o.id,
		       rp.id, rp.name, rp.address,
		       w.id, w.name,
		       COALESCE(c.id, e.id), COALESCE(c.full_name, e.full_name),
		       vp.plan_date, agent.full_name
		FROM orders o
		JOIN retail_points rp ON rp.id = o.retail_point_id
		JOIN warehouses w ON w.id = o.warehouse_id
		LEFT JOIN clients c ON c.id = o.created_by_id
		LEFT JOIN employees e ON e.id = o.created_by_id
		LEFT JOIN visit_plans vp ON vp.id = o.planned_visit_id
		LEFT JOIN employees agent ON agent.id = vp.employee_id
		WHERE o.id = ANY($1)`
	rows, err := r.db.Query(ctx, q, ids)
	if err != nil {
		return fmt.Errorf("query order relations: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var rp domain.RetailPointShort
		var wh domain.WarehouseShort
		var creatorID *uuid.UUID
		var creatorName, agentName *string
		var planDate *time.Time
		if err := rows.Scan(
			&id,
			&rp.ID, &rp.Name, &rp.Address,
			&wh.ID, &wh.Name,
			&creatorID, &creatorName,
			&planDate, &agentName,
		); err != nil {
			return fmt.Errorf("scan order relations: %w", err)
		}
		o := byID[id]
		o.RetailPoint = &rp
		o.Warehouse = &wh
		o.CreatedBy = nil
		if creatorID != nil && creatorName != nil {
			o.CreatedBy = &domain.UserShort{ID: *creatorID, FullName: *creatorName}
		}
		o.PlannedDeliveryDate = planDate
		o.DeliveryAgentName = agentName
	}
	return rows.Err()
}

func (r *OrderRepository) List(ctx context.Context, statuses []domain.OrderStatus, limit, offset int) ([]*domain.Order, error) {
	var args []any
	q := `
		SELECT id, warehouse_id, created_by_id, retail_point_id, source_visit_id,
		       planned_visit_id, actual_visit_id, status::text, payment_method, payment_status,
		       payment_provider, payment_ref, paid_at, total_amount, total_volume, created_at, updated_at
		FROM orders`
	if len(statuses) > 0 {
		dbStatuses := make([]string, len(statuses))
		for i, s := range statuses {
			dbStatuses[i] = toDBEnum(s)
		}
		q += ` WHERE status::text = ANY($1)`
		args = append(args, dbStatuses)
		q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	} else {
		q += ` ORDER BY created_at DESC LIMIT $1 OFFSET $2`
	}
	args = append(args, limit, offset)
	return r.scanMany(r.db.Query(ctx, q, args...))
}

func (r *OrderRepository) ListByClient(ctx context.Context, clientID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	return r.listByColumn(ctx, "created_by_id", clientID, statuses)
}

func (r *OrderRepository) ExistsByCreator(ctx context.Context, creatorID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM orders WHERE created_by_id = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, creatorID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check orders by creator: %w", err)
	}
	return exists, nil
}

func (r *OrderRepository) ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	return r.listByColumn(ctx, "retail_point_id", retailPointID, statuses)
}

func (r *OrderRepository) ListByRetailPoints(ctx context.Context, retailPointIDs []uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	if len(retailPointIDs) == 0 {
		return nil, nil
	}
	args := []any{retailPointIDs}
	q := `
		SELECT id, warehouse_id, created_by_id, retail_point_id, source_visit_id,
		       planned_visit_id, actual_visit_id, status::text, payment_method, payment_status,
		       payment_provider, payment_ref, paid_at, total_amount, total_volume, created_at, updated_at
		FROM orders WHERE retail_point_id = ANY($1)`
	if len(statuses) > 0 {
		dbStatuses := make([]string, len(statuses))
		for i, s := range statuses {
			dbStatuses[i] = toDBEnum(s)
		}
		q += ` AND status::text = ANY($2)`
		args = append(args, dbStatuses)
	}
	q += ` ORDER BY created_at DESC`
	return r.scanMany(r.db.Query(ctx, q, args...))
}

func (r *OrderRepository) ListByPlannedVisit(ctx context.Context, plannedVisitID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	return r.listByColumn(ctx, "planned_visit_id", plannedVisitID, statuses)
}

func (r *OrderRepository) ListBySourceVisit(ctx context.Context, sourceVisitID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	return r.listByColumn(ctx, "source_visit_id", sourceVisitID, statuses)
}

func (r *OrderRepository) ListByActualVisit(ctx context.Context, actualVisitID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	return r.listByColumn(ctx, "actual_visit_id", actualVisitID, statuses)
}

func (r *OrderRepository) listByColumn(ctx context.Context, col string, val uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error) {
	args := []any{val}
	q := fmt.Sprintf(`
		SELECT id, warehouse_id, created_by_id, retail_point_id, source_visit_id,
		       planned_visit_id, actual_visit_id, status::text, payment_method, payment_status,
		       payment_provider, payment_ref, paid_at, total_amount, total_volume, created_at, updated_at
		FROM orders WHERE %s = $1`, col)
	if len(statuses) > 0 {
		dbStatuses := make([]string, len(statuses))
		for i, s := range statuses {
			dbStatuses[i] = toDBEnum(s)
		}
		q += ` AND status::text = ANY($2)`
		args = append(args, dbStatuses)
	}
	q += ` ORDER BY created_at DESC`
	return r.scanMany(r.db.Query(ctx, q, args...))
}

func (r *OrderRepository) Update(ctx context.Context, o *domain.Order) error {
	const q = `
		UPDATE orders
		SET warehouse_id = $2, retail_point_id = $3, source_visit_id = $4,
		    planned_visit_id = $5, actual_visit_id = $6, status = $7,
		    payment_method = $8, payment_status = $9, payment_provider = $10, payment_ref = $11, paid_at = $12,
		    total_amount = $13, total_volume = $14, updated_at = $15
		WHERE id = $1`
	var payProv *string
	if o.PaymentProvider != nil {
		s := string(*o.PaymentProvider)
		payProv = &s
	}
	_, err := r.db.Exec(ctx, q,
		o.ID, o.WarehouseID, o.RetailPointID, o.SourceVisitID,
		o.PlannedVisitID, o.ActualVisitID, toDBEnum(o.Status),
		string(o.PaymentMethod), string(o.PaymentStatus), payProv, o.PaymentRef, o.PaidAt,
		o.TotalAmount, o.TotalVolume, o.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update order: %w", err)
	}
	return nil
}

func (r *OrderRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM orders WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete order: %w", err)
	}
	return nil
}

func (r *OrderRepository) GetStatisticsByEmployeeAndDate(ctx context.Context, employeeID uuid.UUID, targetDate time.Time) (int, decimal.Decimal, error) {
	const q = `
		SELECT COUNT(o.id), COALESCE(SUM(o.total_amount), 0)
		FROM orders o
		JOIN retail_point_assignments rpa ON rpa.retail_point_id = o.retail_point_id
		WHERE rpa.employee_id = $1 AND o.created_at::date = $2::date AND o.status != 'CANCELLED'`
	var count int
	var amount decimal.Decimal
	if err := r.db.QueryRow(ctx, q, employeeID, targetDate).Scan(&count, &amount); err != nil {
		return 0, decimal.Zero, fmt.Errorf("order stats: %w", err)
	}
	return count, amount, nil
}

func (r *OrderRepository) GetCountsByStatus(ctx context.Context, employeeID *uuid.UUID) (map[domain.OrderStatus]int, error) {
	var conds []string
	var args []any
	join := ""
	if employeeID != nil {
		join = "JOIN retail_point_assignments rpa ON rpa.retail_point_id = o.retail_point_id"
		conds = append(conds, "rpa.employee_id = $1")
		args = append(args, *employeeID)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	q := fmt.Sprintf(`SELECT o.status::text, COUNT(o.id) FROM orders o %s %s GROUP BY o.status`, join, where)
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("order counts by status: %w", err)
	}
	defer rows.Close()

	res := make(map[domain.OrderStatus]int)
	for rows.Next() {
		var statusStr string
		var cnt int
		if err := rows.Scan(&statusStr, &cnt); err != nil {
			return nil, fmt.Errorf("scan order status count: %w", err)
		}
		res[fromDBEnum[domain.OrderStatus](statusStr)] = cnt
	}
	return res, rows.Err()
}

func (r *OrderRepository) scanOne(row pgx.Row) (*domain.Order, error) {
	var o domain.Order
	var statusStr, payMethodStr, payStatusStr string
	var payProvStr *string
	err := row.Scan(
		&o.ID, &o.WarehouseID, &o.CreatedByID, &o.RetailPointID, &o.SourceVisitID,
		&o.PlannedVisitID, &o.ActualVisitID, &statusStr, &payMethodStr, &payStatusStr,
		&payProvStr, &o.PaymentRef, &o.PaidAt, &o.TotalAmount, &o.TotalVolume, &o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan order: %w", err)
	}
	o.Status = fromDBEnum[domain.OrderStatus](statusStr)
	o.PaymentMethod = domain.PaymentMethod(payMethodStr)
	o.PaymentStatus = domain.PaymentStatus(payStatusStr)
	if payProvStr != nil {
		pp := domain.PaymentProvider(*payProvStr)
		o.PaymentProvider = &pp
	}
	return &o, nil
}

func (r *OrderRepository) scanMany(rows pgx.Rows, err error) ([]*domain.Order, error) {
	if err != nil {
		return nil, fmt.Errorf("query orders: %w", err)
	}
	defer rows.Close()

	var result []*domain.Order
	for rows.Next() {
		var o domain.Order
		var statusStr, payMethodStr, payStatusStr string
		var payProvStr *string
		if err := rows.Scan(
			&o.ID, &o.WarehouseID, &o.CreatedByID, &o.RetailPointID, &o.SourceVisitID,
			&o.PlannedVisitID, &o.ActualVisitID, &statusStr, &payMethodStr, &payStatusStr,
			&payProvStr, &o.PaymentRef, &o.PaidAt, &o.TotalAmount, &o.TotalVolume, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		o.Status = fromDBEnum[domain.OrderStatus](statusStr)
		o.PaymentMethod = domain.PaymentMethod(payMethodStr)
		o.PaymentStatus = domain.PaymentStatus(payStatusStr)
		if payProvStr != nil {
			pp := domain.PaymentProvider(*payProvStr)
			o.PaymentProvider = &pp
		}
		result = append(result, &o)
	}
	return result, rows.Err()
}
