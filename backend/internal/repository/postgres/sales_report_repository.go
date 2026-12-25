package postgres

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type SalesReportRepository struct {
	db DB
}

func NewSalesReportRepository(db DB) *SalesReportRepository {
	return &SalesReportRepository{db: db}
}

func (r *SalesReportRepository) GetAgentDailyReport(ctx context.Context, agentID *uuid.UUID, dateFrom, dateTo time.Time) (*domain.DailyReport, error) {
	args := []any{dateFrom, dateTo}
	source := `
		FROM orders o
		JOIN order_items oi ON oi.order_id = o.id
		JOIN products p ON p.id = oi.product_id
		LEFT JOIN visits v ON v.id = o.actual_visit_id
		LEFT JOIN visit_plans vp ON vp.id = o.planned_visit_id
		LEFT JOIN retail_point_assignments rpa ON rpa.retail_point_id = o.retail_point_id
		JOIN categories c ON c.id = p.category_id
		WHERE o.status NOT IN ('PENDING', 'CANCELLED')
		  AND COALESCE(v.started_at, vp.plan_date::timestamp AT TIME ZONE 'Asia/Tashkent') BETWEEN $1 AND $2`
	if agentID != nil {
		source += ` AND COALESCE(v.employee_id, vp.employee_id, rpa.employee_id) = $3`
		args = append(args, *agentID)
	}

	var totalAmount decimal.Decimal
	var acbCount int
	summaryQuery := `SELECT COALESCE(SUM(oi.quantity * oi.price_at_order), 0), COUNT(DISTINCT o.retail_point_id)` + source
	if err := r.db.QueryRow(ctx, summaryQuery, args...).Scan(&totalAmount, &acbCount); err != nil {
		return nil, fmt.Errorf("sales report summary: %w", err)
	}

	itemsQuery := `
		SELECT c.id, c.name, p.id, p.name, p.items_in_box,
		       SUM(oi.quantity) AS qty_pcs,
		       SUM(oi.quantity * oi.price_at_order) AS prod_amount` + source + `
		GROUP BY c.id, c.name, p.id, p.name, p.items_in_box
		ORDER BY c.name ASC, prod_amount DESC, p.name ASC`
	rows, err := r.db.Query(ctx, itemsQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("sales report items: %w", err)
	}
	defer rows.Close()

	catMap := make(map[uuid.UUID]*domain.CategoryReport)
	var catOrder []*domain.CategoryReport
	totalQty := 0
	totalBoxes := decimal.Zero

	for rows.Next() {
		var catID, prodID uuid.UUID
		var catName, prodName string
		var itemsInBox, qtyPcs int
		var prodAmount decimal.Decimal
		if err := rows.Scan(&catID, &catName, &prodID, &prodName, &itemsInBox, &qtyPcs, &prodAmount); err != nil {
			return nil, fmt.Errorf("scan sales report row: %w", err)
		}
		if itemsInBox <= 0 {
			itemsInBox = 1
		}
		volBoxes := decimal.NewFromInt(int64(qtyPcs)).Div(decimal.NewFromInt(int64(itemsInBox))).Round(1)
		totalQty += qtyPcs
		totalBoxes = totalBoxes.Add(volBoxes)

		cat, ok := catMap[catID]
		if !ok {
			cat = &domain.CategoryReport{
				CategoryID:   catID,
				CategoryName: catName,
				Products:     make([]*domain.ProductReport, 0),
			}
			catMap[catID] = cat
			catOrder = append(catOrder, cat)
		}
		cat.QuantityPcs += qtyPcs
		cat.VolumeBoxes = cat.VolumeBoxes.Add(volBoxes)
		cat.TotalAmount = cat.TotalAmount.Add(prodAmount)
		cat.Products = append(cat.Products, &domain.ProductReport{
			ProductID:   prodID,
			ProductName: prodName,
			QuantityPcs: qtyPcs,
			VolumeBoxes: volBoxes,
			TotalAmount: prodAmount,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(catOrder, func(i, j int) bool {
		return catOrder[i].TotalAmount.GreaterThan(catOrder[j].TotalAmount)
	})

	return &domain.DailyReport{
		TotalAmount:      totalAmount,
		ACBCount:         acbCount,
		TotalQuantityPcs: totalQty,
		TotalVolumeBoxes: totalBoxes,
		Categories:       catOrder,
	}, nil
}
