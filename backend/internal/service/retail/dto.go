package retail

import (
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Input DTOs

type VisitsDatesDTO struct {
	Mon bool `json:"mon"`
	Tue bool `json:"tue"`
	Wed bool `json:"wed"`
	Thu bool `json:"thu"`
	Fri bool `json:"fri"`
	Sat bool `json:"sat"`
	Sun bool `json:"sun"`
}

func (v VisitsDatesDTO) ToWeekdays() []domain.Weekday {
	var days []domain.Weekday
	if v.Mon {
		days = append(days, domain.WeekdayMonday)
	}
	if v.Tue {
		days = append(days, domain.WeekdayTuesday)
	}
	if v.Wed {
		days = append(days, domain.WeekdayWednesday)
	}
	if v.Thu {
		days = append(days, domain.WeekdayThursday)
	}
	if v.Fri {
		days = append(days, domain.WeekdayFriday)
	}
	if v.Sat {
		days = append(days, domain.WeekdaySaturday)
	}
	if v.Sun {
		days = append(days, domain.WeekdaySunday)
	}
	return days
}

type CreateRetailPointDTO struct {
	Name            string            `json:"name"`
	Address         string            `json:"address"`
	LegalName       *string           `json:"legal_name"`
	ClientType      domain.ClientType `json:"client_type"`
	Landmark        *string           `json:"landmark"`
	ContactPerson   *string           `json:"contact_person"`
	PhoneNumber     *string           `json:"phone_number"`
	INN             *string           `json:"inn"`
	CheckingAccount *string           `json:"checking_account"`
	BankName        *string           `json:"bank_name"`
	MFO             *string           `json:"mfo"`
	OKED            *string           `json:"oked"`
	Latitude        *decimal.Decimal  `json:"latitude"`
	Longitude       *decimal.Decimal  `json:"longitude"`
	PhotoID         *uuid.UUID        `json:"photo_id"`
	Visits          VisitsDatesDTO    `json:"visits"`
}

type UpdateRetailPointDTO struct {
	Name            *string            `json:"name"`
	LegalName       *string            `json:"legal_name"`
	ClientType      *domain.ClientType `json:"client_type"`
	Address         *string            `json:"address"`
	Landmark        *string            `json:"landmark"`
	ContactPerson   *string            `json:"contact_person"`
	PhoneNumber     *string            `json:"phone_number"`
	INN             *string            `json:"inn"`
	CheckingAccount *string            `json:"checking_account"`
	BankName        *string            `json:"bank_name"`
	MFO             *string            `json:"mfo"`
	OKED            *string            `json:"oked"`
	Latitude        *decimal.Decimal   `json:"latitude"`
	Longitude       *decimal.Decimal   `json:"longitude"`
	PhotoID         *uuid.UUID         `json:"photo_id"`
	Visits          *VisitsDatesDTO    `json:"visits"`
	IsActive        *bool              `json:"is_active"`
}

// Output DTOs

type RetailPointOutputDTO struct {
	ID                  uuid.UUID         `json:"id"`
	Name                string            `json:"name"`
	LegalName           *string           `json:"legal_name,omitempty"`
	ClientType          domain.ClientType `json:"client_type"`
	Address             string            `json:"address"`
	Landmark            *string           `json:"landmark,omitempty"`
	ContactPerson       *string           `json:"contact_person,omitempty"`
	PhoneNumber         *string           `json:"phone_number,omitempty"`
	INN                 *string           `json:"inn,omitempty"`
	CheckingAccount     *string           `json:"checking_account,omitempty"`
	BankName            *string           `json:"bank_name,omitempty"`
	MFO                 *string           `json:"mfo,omitempty"`
	OKED                *string           `json:"oked,omitempty"`
	Latitude            *decimal.Decimal  `json:"latitude,omitempty"`
	Longitude           *decimal.Decimal  `json:"longitude,omitempty"`
	PhotoID             *uuid.UUID        `json:"photo_id,omitempty"`
	CreatedByEmployeeID *uuid.UUID        `json:"created_by_employee_id,omitempty"`
	IsActive            bool              `json:"is_active"`
	TotalDebt           decimal.Decimal   `json:"total_debt"`
	Visits              VisitsDatesDTO    `json:"visits"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

type RetailPointWithCode struct {
	RetailPoint *RetailPointOutputDTO `json:"retail_point"`
	InviteCode  string                `json:"invite_code"`
}

type OrderSummaryDTO struct {
	ID          uuid.UUID          `json:"id"`
	Status      domain.OrderStatus `json:"status"`
	TotalAmount decimal.Decimal    `json:"total_amount"`
	TotalVolume decimal.Decimal    `json:"total_volume"`
	CreatedAt   time.Time          `json:"created_at"`
}

type VisitDebtSummaryDTO struct {
	ID        uuid.UUID       `json:"id"`
	VisitID   uuid.UUID       `json:"visit_id"`
	Amount    decimal.Decimal `json:"amount"`
	Comment   *string         `json:"comment,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

type RetailPointDetailsOutputDTO struct {
	RetailPoint *RetailPointOutputDTO  `json:"retail_point"`
	Orders      []*OrderSummaryDTO     `json:"orders"`
	Debts       []*VisitDebtSummaryDTO `json:"debts"`
}

type RetailPointAssignmentOutputDTO struct {
	ID            uuid.UUID  `json:"id"`
	RetailPointID uuid.UUID  `json:"retail_point_id"`
	EmployeeID    *uuid.UUID `json:"employee_id,omitempty"`
}

type RetailPointMemberOutputDTO struct {
	ID            uuid.UUID `json:"id"`
	RetailPointID uuid.UUID `json:"retail_point_id"`
	ClientID      uuid.UUID `json:"client_id"`
	CreatedAt     time.Time `json:"created_at"`
}

type RetailPointShortOutputDTO struct {
	ID            uuid.UUID        `json:"id"`
	Name          string           `json:"name"`
	Address       string           `json:"address"`
	ContactPerson *string          `json:"contact_person,omitempty"`
	PhoneNumber   *string          `json:"phone_number,omitempty"`
	Latitude      *decimal.Decimal `json:"latitude,omitempty"`
	Longitude     *decimal.Decimal `json:"longitude,omitempty"`
}

type RetailPointDebtorOutputDTO struct {
	RetailPoint *RetailPointShortOutputDTO `json:"retail_point"`
	TotalDebt   decimal.Decimal            `json:"total_debt"`
	DebtsCount  int                        `json:"debts_count"`
	Debts       []*VisitDebtSummaryDTO     `json:"debts"`
}

// Mappers

func visitsDatesFromRules(rules []*domain.VisitScheduleRule) VisitsDatesDTO {
	var v VisitsDatesDTO
	for _, r := range rules {
		if !r.IsActive {
			continue
		}
		switch r.Weekday {
		case domain.WeekdayMonday:
			v.Mon = true
		case domain.WeekdayTuesday:
			v.Tue = true
		case domain.WeekdayWednesday:
			v.Wed = true
		case domain.WeekdayThursday:
			v.Thu = true
		case domain.WeekdayFriday:
			v.Fri = true
		case domain.WeekdaySaturday:
			v.Sat = true
		case domain.WeekdaySunday:
			v.Sun = true
		}
	}
	return v
}

func toOutputRetailPointDTO(rp *domain.RetailPoint) *RetailPointOutputDTO {
	return toOutputRetailPointDTOWithVisits(rp, VisitsDatesDTO{})
}

func toOutputRetailPointDTOWithVisits(rp *domain.RetailPoint, visits VisitsDatesDTO) *RetailPointOutputDTO {
	if rp == nil {
		return nil
	}
	return &RetailPointOutputDTO{
		ID:                  rp.ID,
		Name:                rp.Name,
		LegalName:           rp.LegalName,
		ClientType:          rp.ClientType,
		Address:             rp.Address,
		Landmark:            rp.Landmark,
		ContactPerson:       rp.ContactPerson,
		PhoneNumber:         rp.PhoneNumber,
		INN:                 rp.INN,
		CheckingAccount:     rp.CheckingAccount,
		BankName:            rp.BankName,
		MFO:                 rp.MFO,
		OKED:                rp.OKED,
		Latitude:            rp.Latitude,
		Longitude:           rp.Longitude,
		PhotoID:             rp.PhotoID,
		CreatedByEmployeeID: rp.CreatedByEmployeeID,
		IsActive:            rp.IsActive,
		TotalDebt:           rp.TotalDebt,
		Visits:              visits,
		CreatedAt:           rp.CreatedAt,
		UpdatedAt:           rp.UpdatedAt,
	}
}

func toOutputRetailPointDTOs(list []*domain.RetailPoint) []*RetailPointOutputDTO {
	out := make([]*RetailPointOutputDTO, 0, len(list))
	for _, rp := range list {
		out = append(out, toOutputRetailPointDTO(rp))
	}
	return out
}

func toOutputVisitDebtSummaries(list []*domain.VisitDebt) []*VisitDebtSummaryDTO {
	out := make([]*VisitDebtSummaryDTO, 0, len(list))
	for _, d := range list {
		out = append(out, &VisitDebtSummaryDTO{
			ID:        d.ID,
			VisitID:   d.VisitID,
			Amount:    d.Amount,
			Comment:   d.Comment,
			CreatedAt: d.CreatedAt,
		})
	}
	return out
}

func toOutputRetailPointDetailsDTO(d *domain.RetailPointDetails, visits VisitsDatesDTO) *RetailPointDetailsOutputDTO {
	if d == nil {
		return nil
	}
	ords := make([]*OrderSummaryDTO, 0, len(d.Orders))
	for _, o := range d.Orders {
		ords = append(ords, &OrderSummaryDTO{
			ID:          o.ID,
			Status:      o.Status,
			TotalAmount: o.TotalAmount,
			TotalVolume: o.TotalVolume,
			CreatedAt:   o.CreatedAt,
		})
	}
	return &RetailPointDetailsOutputDTO{
		RetailPoint: toOutputRetailPointDTOWithVisits(d.RetailPoint, visits),
		Orders:      ords,
		Debts:       toOutputVisitDebtSummaries(d.Debts),
	}
}

func toOutputRetailPointAssignmentDTO(a *domain.RetailPointAssignment) *RetailPointAssignmentOutputDTO {
	if a == nil {
		return nil
	}
	return &RetailPointAssignmentOutputDTO{
		ID:            a.ID,
		RetailPointID: a.RetailPointID,
		EmployeeID:    a.EmployeeID,
	}
}

func toOutputRetailPointMemberDTO(m *domain.RetailPointMember) *RetailPointMemberOutputDTO {
	if m == nil {
		return nil
	}
	return &RetailPointMemberOutputDTO{
		ID:            m.ID,
		RetailPointID: m.RetailPointID,
		ClientID:      m.ClientID,
		CreatedAt:     m.CreatedAt,
	}
}

func toOutputRetailPointMemberDTOs(list []*domain.RetailPointMember) []*RetailPointMemberOutputDTO {
	out := make([]*RetailPointMemberOutputDTO, 0, len(list))
	for _, m := range list {
		out = append(out, toOutputRetailPointMemberDTO(m))
	}
	return out
}

func toOutputRetailPointDebtorDTOs(list []*uow.RetailPointDebtor) []*RetailPointDebtorOutputDTO {
	out := make([]*RetailPointDebtorOutputDTO, 0, len(list))
	for _, d := range list {
		var short *RetailPointShortOutputDTO
		if d.RetailPoint != nil {
			short = &RetailPointShortOutputDTO{
				ID:            d.RetailPoint.ID,
				Name:          d.RetailPoint.Name,
				Address:       d.RetailPoint.Address,
				ContactPerson: d.RetailPoint.ContactPerson,
				PhoneNumber:   d.RetailPoint.PhoneNumber,
				Latitude:      d.RetailPoint.Latitude,
				Longitude:     d.RetailPoint.Longitude,
			}
		}
		out = append(out, &RetailPointDebtorOutputDTO{
			RetailPoint: short,
			TotalDebt:   d.TotalDebt,
			DebtsCount:  d.DebtsCount,
			Debts:       toOutputVisitDebtSummaries(d.Debts),
		})
	}
	return out
}
