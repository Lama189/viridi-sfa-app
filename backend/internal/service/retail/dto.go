package retail

import (
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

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
	Name            string
	Address         string
	LegalName       *string
	ClientType      domain.ClientType
	Landmark        *string
	ContactPerson   *string
	PhoneNumber     *string
	INN             *string
	CheckingAccount *string
	BankName        *string
	MFO             *string
	OKED            *string
	Latitude        *decimal.Decimal
	Longitude       *decimal.Decimal
	PhotoID         *uuid.UUID
	Visits          VisitsDatesDTO
}

type UpdateRetailPointDTO struct {
	Name            *string
	LegalName       *string
	ClientType      *domain.ClientType
	Address         *string
	Landmark        *string
	ContactPerson   *string
	PhoneNumber     *string
	INN             *string
	CheckingAccount *string
	BankName        *string
	MFO             *string
	OKED            *string
	Latitude        *decimal.Decimal
	Longitude       *decimal.Decimal
	PhotoID         *uuid.UUID
	Visits          *VisitsDatesDTO
	IsActive        *bool
}

type RetailPointWithCode struct {
	RetailPoint *domain.RetailPoint
	InviteCode  string
}
