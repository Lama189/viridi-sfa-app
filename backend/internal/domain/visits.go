package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Visit struct {
	ID            uuid.UUID   `json:"id"`
	EmployeeID    uuid.UUID   `json:"employee_id"`
	RetailPointID uuid.UUID   `json:"retail_point_id"`
	Status        VisitStatus `json:"status"`
	StartedAt     *time.Time  `json:"started_at,omitempty"`
	FinishedAt    *time.Time  `json:"finished_at,omitempty"`
}

func NewVisit(employeeID, retailPointID uuid.UUID) *Visit {
	return &Visit{
		ID:            uuid.New(),
		EmployeeID:    employeeID,
		RetailPointID: retailPointID,
		Status:        VisitStatusInProgress,
	}
}

func (v *Visit) Start() error {
	if v.StartedAt != nil {
		return fmt.Errorf("%w: visit has already been started", ErrValidation)
	}
	if v.Status != VisitStatusInProgress {
		return fmt.Errorf("%w: visit cannot be started", ErrValidation)
	}
	now := time.Now().UTC()
	v.StartedAt = &now
	return nil
}

func (v *Visit) Finish() error {
	if v.StartedAt == nil {
		return fmt.Errorf("%w: visit has not been started", ErrValidation)
	}
	if v.FinishedAt != nil {
		return fmt.Errorf("%w: visit has already been finished", ErrValidation)
	}
	if v.Status != VisitStatusInProgress {
		return fmt.Errorf("%w: visit cannot be finished", ErrValidation)
	}
	now := time.Now().UTC()
	v.Status = VisitStatusCompleted
	v.FinishedAt = &now
	return nil
}

func (v *Visit) Cancel() error {
	if v.Status == VisitStatusCompleted {
		return fmt.Errorf("%w: completed visit cannot be cancelled", ErrValidation)
	}
	if v.Status == VisitStatusCancelled {
		return fmt.Errorf("%w: visit has already been cancelled", ErrValidation)
	}
	now := time.Now().UTC()
	v.Status = VisitStatusCancelled
	v.FinishedAt = &now
	return nil
}

func (v *Visit) IsActive() bool {
	return v.Status == VisitStatusInProgress && v.StartedAt != nil && v.FinishedAt == nil
}

func (v *Visit) CanAttachMedia() bool {
	return true
}

func (v *Visit) CanAddDebt() bool {
	return v.IsActive()
}

type VisitDebt struct {
	ID        uuid.UUID       `json:"id"`
	VisitID   uuid.UUID       `json:"visit_id"`
	Amount    decimal.Decimal `json:"amount"`
	Comment   *string         `json:"comment,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

func NewVisitDebt(visitID uuid.UUID, amount decimal.Decimal, comment *string) (*VisitDebt, error) {
	if amount.IsNegative() {
		return nil, fmt.Errorf("%w: amount cannot be negative", ErrValidation)
	}
	return &VisitDebt{
		ID:        uuid.New(),
		VisitID:   visitID,
		Amount:    amount,
		Comment:   comment,
		CreatedAt: time.Now().UTC(),
	}, nil
}

func (d *VisitDebt) ChangeAmount(amount decimal.Decimal) error {
	if !amount.IsPositive() {
		return fmt.Errorf("%w: debt amount must be greater than zero", ErrValidation)
	}
	d.Amount = amount
	return nil
}

func (d *VisitDebt) ChangeComment(comment *string) {
	d.Comment = comment
}

type VisitMedia struct {
	ID        uuid.UUID `json:"id"`
	VisitID   uuid.UUID `json:"visit_id"`
	MediaID   uuid.UUID `json:"media_id"`
	CreatedAt time.Time `json:"created_at"`
}

func NewVisitMedia(visitID, mediaID uuid.UUID) *VisitMedia {
	return &VisitMedia{
		ID:        uuid.New(),
		VisitID:   visitID,
		MediaID:   mediaID,
		CreatedAt: time.Now().UTC(),
	}
}

type VisitDetails struct {
	Visit       *Visit        `json:"visit"`
	RetailPoint *RetailPoint  `json:"retail_point"`
	Debts       []*VisitDebt  `json:"debts"`
	Media       []*VisitMedia `json:"media"`
}

type VisitPlanItem struct {
	ID            uuid.UUID           `json:"id"`
	VisitPlanID   uuid.UUID           `json:"visit_plan_id"`
	RetailPointID uuid.UUID           `json:"retail_point_id"`
	Order         int                 `json:"order"`
	Status        VisitPlanItemStatus `json:"status"`
}

func NewVisitPlanItem(visitPlanID, retailPointID uuid.UUID, order int) (*VisitPlanItem, error) {
	if order <= 0 {
		return nil, fmt.Errorf("%w: order must be positive", ErrValidation)
	}
	return &VisitPlanItem{
		ID:            uuid.New(),
		VisitPlanID:   visitPlanID,
		RetailPointID: retailPointID,
		Order:         order,
		Status:        VisitPlanItemPending,
	}, nil
}

type VisitPlan struct {
	ID         uuid.UUID        `json:"id"`
	EmployeeID uuid.UUID        `json:"employee_id"`
	PlanDate   time.Time        `json:"plan_date"`
	Status     VisitPlanStatus  `json:"status"`
	Items      []*VisitPlanItem `json:"items"`
}

func NewVisitPlan(employeeID uuid.UUID, planDate time.Time) *VisitPlan {
	return &VisitPlan{
		ID:         uuid.New(),
		EmployeeID: employeeID,
		PlanDate:   planDate,
		Status:     VisitPlanStatusPlanned,
		Items:      make([]*VisitPlanItem, 0),
	}
}

func (p *VisitPlan) Weekday() Weekday {
	// Go time.Weekday: Sunday=0..Saturday=6; Python weekday(): Monday=0..Sunday=6
	return Weekday((int(p.PlanDate.Weekday()) + 6) % 7)
}

func (p *VisitPlan) AddItem(item *VisitPlanItem) error {
	if item.VisitPlanID != p.ID {
		return fmt.Errorf("%w: visit plan item belongs to another visit plan", ErrValidation)
	}
	for _, existing := range p.Items {
		if existing.Order == item.Order {
			return fmt.Errorf("%w: duplicate visit plan item order", ErrValidation)
		}
	}
	p.Items = append(p.Items, item)
	return nil
}

type VisitScheduleRule struct {
	ID            uuid.UUID
	RetailPointID uuid.UUID
	Weekday       Weekday
	IsActive      bool
}

func NewVisitScheduleRule(retailPointID uuid.UUID, weekday Weekday) *VisitScheduleRule {
	return &VisitScheduleRule{
		ID:            uuid.New(),
		RetailPointID: retailPointID,
		Weekday:       weekday,
		IsActive:      true,
	}
}

func (r *VisitScheduleRule) Activate() {
	r.IsActive = true
}

func (r *VisitScheduleRule) Deactivate() {
	r.IsActive = false
}

type TerritoryCluster struct {
	ID              uuid.UUID
	RetailPoints    []*RetailPoint
	CenterLatitude  decimal.Decimal
	CenterLongitude decimal.Decimal
}
