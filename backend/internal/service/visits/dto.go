package visits

import (
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Output DTOs

type VisitOutputDTO struct {
	ID            uuid.UUID          `json:"id"`
	EmployeeID    uuid.UUID          `json:"employee_id"`
	RetailPointID uuid.UUID          `json:"retail_point_id"`
	Status        domain.VisitStatus `json:"status"`
	StartedAt     *time.Time         `json:"started_at,omitempty"`
	FinishedAt    *time.Time         `json:"finished_at,omitempty"`
}

type VisitDebtOutputDTO struct {
	ID        uuid.UUID       `json:"id"`
	VisitID   uuid.UUID       `json:"visit_id"`
	Amount    decimal.Decimal `json:"amount"`
	Comment   *string         `json:"comment,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

type VisitMediaOutputDTO struct {
	ID        uuid.UUID `json:"id"`
	VisitID   uuid.UUID `json:"visit_id"`
	MediaID   uuid.UUID `json:"media_id"`
	CreatedAt time.Time `json:"created_at"`
}

type VisitRetailPointShortDTO struct {
	ID         uuid.UUID         `json:"id"`
	Name       string            `json:"name"`
	ClientType domain.ClientType `json:"client_type"`
	Address    string            `json:"address"`
	Latitude   *decimal.Decimal  `json:"latitude,omitempty"`
	Longitude  *decimal.Decimal  `json:"longitude,omitempty"`
}

type VisitOrderShortDTO struct {
	ID          uuid.UUID          `json:"id"`
	Status      domain.OrderStatus `json:"status"`
	TotalAmount decimal.Decimal    `json:"total_amount"`
	TotalVolume decimal.Decimal    `json:"total_volume"`
	CreatedAt   time.Time          `json:"created_at"`
}

type VisitDetailsOutputDTO struct {
	*VisitOutputDTO
	Visit             *VisitOutputDTO           `json:"visit"`
	RetailPoint       *VisitRetailPointShortDTO `json:"retail_point,omitempty"`
	CreatedOrders     []*VisitOrderShortDTO     `json:"created_orders"`
	DeliveryOrders    []*VisitOrderShortDTO     `json:"delivery_orders"`
	ActivePointOrders []*VisitOrderShortDTO     `json:"active_point_orders"`
	Orders            []*VisitOrderShortDTO     `json:"orders"`
	Debts             []*VisitDebtOutputDTO     `json:"debts"`
	Media             []*VisitMediaOutputDTO    `json:"media"`
}

type VisitPlanItemOutputDTO struct {
	ID            uuid.UUID                  `json:"id"`
	VisitPlanID   uuid.UUID                  `json:"visit_plan_id"`
	RetailPointID uuid.UUID                  `json:"retail_point_id"`
	Order         int                        `json:"order"`
	Status        domain.VisitPlanItemStatus `json:"status"`
}

type VisitPlanOutputDTO struct {
	ID         uuid.UUID                 `json:"id"`
	EmployeeID uuid.UUID                 `json:"employee_id"`
	PlanDate   time.Time                 `json:"plan_date"`
	Status     domain.VisitPlanStatus    `json:"status"`
	Items      []*VisitPlanItemOutputDTO `json:"items"`
}

// Mappers

func toOutputVisitDTO(v *domain.Visit) *VisitOutputDTO {
	if v == nil {
		return nil
	}
	return &VisitOutputDTO{
		ID:            v.ID,
		EmployeeID:    v.EmployeeID,
		RetailPointID: v.RetailPointID,
		Status:        v.Status,
		StartedAt:     v.StartedAt,
		FinishedAt:    v.FinishedAt,
	}
}

func toOutputVisitDTOs(list []*domain.Visit) []*VisitOutputDTO {
	out := make([]*VisitOutputDTO, 0, len(list))
	for _, v := range list {
		out = append(out, toOutputVisitDTO(v))
	}
	return out
}

func toOutputVisitDebtDTO(d *domain.VisitDebt) *VisitDebtOutputDTO {
	if d == nil {
		return nil
	}
	return &VisitDebtOutputDTO{
		ID:        d.ID,
		VisitID:   d.VisitID,
		Amount:    d.Amount,
		Comment:   d.Comment,
		CreatedAt: d.CreatedAt,
	}
}

func toOutputVisitMediaDTO(m *domain.VisitMedia) *VisitMediaOutputDTO {
	if m == nil {
		return nil
	}
	return &VisitMediaOutputDTO{
		ID:        m.ID,
		VisitID:   m.VisitID,
		MediaID:   m.MediaID,
		CreatedAt: m.CreatedAt,
	}
}

func toOutputVisitOrderDTOs(list []*domain.Order) []*VisitOrderShortDTO {
	out := make([]*VisitOrderShortDTO, 0, len(list))
	for _, o := range list {
		out = append(out, &VisitOrderShortDTO{
			ID:          o.ID,
			Status:      o.Status,
			TotalAmount: o.TotalAmount,
			TotalVolume: o.TotalVolume,
			CreatedAt:   o.CreatedAt,
		})
	}
	return out
}

func toOutputVisitDetailsDTO(d *domain.VisitDetails, orders visitOrders) *VisitDetailsOutputDTO {
	if d == nil {
		return nil
	}
	var rp *VisitRetailPointShortDTO
	if d.RetailPoint != nil {
		rp = &VisitRetailPointShortDTO{
			ID:         d.RetailPoint.ID,
			Name:       d.RetailPoint.Name,
			ClientType: d.RetailPoint.ClientType,
			Address:    d.RetailPoint.Address,
			Latitude:   d.RetailPoint.Latitude,
			Longitude:  d.RetailPoint.Longitude,
		}
	}
	debts := make([]*VisitDebtOutputDTO, 0, len(d.Debts))
	for _, debt := range d.Debts {
		debts = append(debts, toOutputVisitDebtDTO(debt))
	}
	media := make([]*VisitMediaOutputDTO, 0, len(d.Media))
	for _, m := range d.Media {
		media = append(media, toOutputVisitMediaDTO(m))
	}
	visit := toOutputVisitDTO(d.Visit)
	created := toOutputVisitOrderDTOs(orders.created)
	return &VisitDetailsOutputDTO{
		VisitOutputDTO:    visit,
		Visit:             visit,
		RetailPoint:       rp,
		CreatedOrders:     created,
		DeliveryOrders:    toOutputVisitOrderDTOs(orders.delivery),
		ActivePointOrders: toOutputVisitOrderDTOs(orders.activePoint),
		Orders:            created,
		Debts:             debts,
		Media:             media,
	}
}

func toOutputVisitPlanItemDTO(it *domain.VisitPlanItem) *VisitPlanItemOutputDTO {
	if it == nil {
		return nil
	}
	return &VisitPlanItemOutputDTO{
		ID:            it.ID,
		VisitPlanID:   it.VisitPlanID,
		RetailPointID: it.RetailPointID,
		Order:         it.Order,
		Status:        it.Status,
	}
}

func toOutputVisitPlanDTO(p *domain.VisitPlan) *VisitPlanOutputDTO {
	if p == nil {
		return nil
	}
	items := make([]*VisitPlanItemOutputDTO, 0, len(p.Items))
	for _, it := range p.Items {
		items = append(items, toOutputVisitPlanItemDTO(it))
	}
	return &VisitPlanOutputDTO{
		ID:         p.ID,
		EmployeeID: p.EmployeeID,
		PlanDate:   p.PlanDate,
		Status:     p.Status,
		Items:      items,
	}
}

func toOutputVisitPlanDTOs(list []*domain.VisitPlan) []*VisitPlanOutputDTO {
	out := make([]*VisitPlanOutputDTO, 0, len(list))
	for _, p := range list {
		out = append(out, toOutputVisitPlanDTO(p))
	}
	return out
}
