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

type RetailPointWithCode struct {
	RetailPoint *domain.RetailPoint `json:"retail_point"`
	InviteCode  string              `json:"invite_code"`
}
