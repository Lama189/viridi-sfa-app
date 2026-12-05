package retail

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/metrics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Service struct {
	uowManager uow.Manager
	sec        *security.Utils
	logger     *slog.Logger
}

func NewService(uowManager uow.Manager, sec *security.Utils, logger *slog.Logger) *Service {
	return &Service{
		uowManager: uowManager,
		sec:        sec,
		logger:     logger,
	}
}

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

func (s *Service) CreateRetailPoint(ctx context.Context, createdByEmployeeID uuid.UUID, dto CreateRetailPointDTO) (*RetailPointWithCode, error) {
	start := time.Now()
	var res *RetailPointWithCode
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rp, err := domain.NewRetailPoint(dto.Name, dto.Address, dto.ClientType)
		if err != nil {
			return err
		}
		rp.LegalName = dto.LegalName
		rp.Landmark = dto.Landmark
		rp.ContactPerson = dto.ContactPerson
		rp.PhoneNumber = dto.PhoneNumber
		rp.INN = dto.INN
		rp.CheckingAccount = dto.CheckingAccount
		rp.BankName = dto.BankName
		rp.MFO = dto.MFO
		rp.OKED = dto.OKED
		rp.Latitude = dto.Latitude
		rp.Longitude = dto.Longitude
		rp.PhotoID = dto.PhotoID
		rp.CreatedByEmployeeID = &createdByEmployeeID
		if err := rp.Validate(); err != nil {
			return err
		}

		ident := domain.NewRetailPointIdentity(rp.Name, rp.Address)
		existing, err := u.RetailPoints().FindExistingByIdentity(ctx, []domain.RetailPointIdentity{ident})
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return domain.ErrRetailPointAlreadyExists
		}

		if err := u.RetailPoints().Add(ctx, rp); err != nil {
			return err
		}

		days := dto.Visits.ToWeekdays()
		if len(days) > 0 {
			rules := make([]*domain.VisitScheduleRule, 0, len(days))
			for _, d := range days {
				rules = append(rules, domain.NewVisitScheduleRule(rp.ID, d))
			}
			if err := u.VisitScheduleRules().ReplaceForRetailPoint(ctx, rp.ID, rules); err != nil {
				return err
			}
		}

		rawCode, encCode, codeHash, err := s.sec.GenerateInviteCode()
		if err != nil {
			return err
		}
		invite := domain.NewClientInviteCode(rp.ID, encCode, codeHash, createdByEmployeeID, nil, time.Now().UTC())
		if err := u.InviteCodes().Add(ctx, invite); err != nil {
			return err
		}

		res = &RetailPointWithCode{RetailPoint: rp, InviteCode: rawCode}
		return nil
	})
	metrics.ObserveOperation("retail_point", "create", start, err)
	return res, err
}

func (s *Service) BulkCreateRetailPoints(ctx context.Context, createdByEmployeeID uuid.UUID, items []CreateRetailPointDTO) ([]*domain.RetailPoint, error) {
	if len(items) == 0 {
		return nil, domain.ErrBulkCreateRetailPointsRequestEmpty
	}
	var created []*domain.RetailPoint
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		seen := make(map[domain.RetailPointIdentity]struct{}, len(items))
		identities := make([]domain.RetailPointIdentity, 0, len(items))
		rps := make([]*domain.RetailPoint, 0, len(items))

		for _, dto := range items {
			ident := domain.NewRetailPointIdentity(dto.Name, dto.Address)
			if _, dup := seen[ident]; dup {
				return domain.ErrDuplicateRetailPoint
			}
			seen[ident] = struct{}{}
			identities = append(identities, ident)

			rp, err := domain.NewRetailPoint(dto.Name, dto.Address, dto.ClientType)
			if err != nil {
				return err
			}
			rp.LegalName = dto.LegalName
			rp.Landmark = dto.Landmark
			rp.ContactPerson = dto.ContactPerson
			rp.PhoneNumber = dto.PhoneNumber
			rp.INN = dto.INN
			rp.CheckingAccount = dto.CheckingAccount
			rp.BankName = dto.BankName
			rp.MFO = dto.MFO
			rp.OKED = dto.OKED
			rp.Latitude = dto.Latitude
			rp.Longitude = dto.Longitude
			rp.PhotoID = dto.PhotoID
			rp.CreatedByEmployeeID = &createdByEmployeeID
			if err := rp.Validate(); err != nil {
				return err
			}
			rps = append(rps, rp)
		}

		existing, err := u.RetailPoints().FindExistingByIdentity(ctx, identities)
		if err != nil {
			return err
		}
		if len(existing) > 0 {
			return domain.ErrRetailPointAlreadyExists
		}

		if err := u.RetailPoints().AddMany(ctx, rps); err != nil {
			return err
		}

		codes := make([]*domain.ClientInviteCode, 0, len(rps))
		now := time.Now().UTC()
		for _, rp := range rps {
			_, enc, hash, err := s.sec.GenerateInviteCode()
			if err != nil {
				return err
			}
			codes = append(codes, domain.NewClientInviteCode(rp.ID, enc, hash, createdByEmployeeID, nil, now))
		}
		if err := u.InviteCodes().AddMany(ctx, codes); err != nil {
			return err
		}
		created = rps
		return nil
	})
	return created, err
}

func (s *Service) GetRetailPoint(ctx context.Context, id uuid.UUID) (*domain.RetailPoint, error) {
	var res *domain.RetailPoint
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rp, err := u.RetailPoints().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if rp == nil {
			return domain.ErrRetailPointNotFound
		}
		res = rp
		return nil
	})
	return res, err
}

func (s *Service) GetRetailPointDetails(ctx context.Context, id uuid.UUID) (*domain.RetailPointDetails, error) {
	var res *domain.RetailPointDetails
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		d, err := u.RetailPoints().GetDetailsByID(ctx, id)
		if err != nil {
			return err
		}
		if d == nil {
			return domain.ErrRetailPointNotFound
		}
		res = d
		return nil
	})
	return res, err
}

func (s *Service) ListRetailPoints(ctx context.Context, onlyActive bool) ([]*domain.RetailPoint, error) {
	var res []*domain.RetailPoint
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListAll(ctx, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	return res, err
}

func (s *Service) ListRetailPointsByEmployee(ctx context.Context, employeeID uuid.UUID, onlyActive bool) ([]*domain.RetailPoint, error) {
	var res []*domain.RetailPoint
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListByEmployee(ctx, employeeID, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	return res, err
}

func (s *Service) ListDebtors(ctx context.Context, employeeID *uuid.UUID, limit, offset int) ([]*uow.RetailPointDebtor, error) {
	var res []*uow.RetailPointDebtor
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListDebtors(ctx, employeeID, limit, offset)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	return res, err
}

func (s *Service) UpdateRetailPoint(ctx context.Context, id uuid.UUID, dto UpdateRetailPointDTO) (*domain.RetailPoint, error) {
	start := time.Now()
	var res *domain.RetailPoint
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rp, err := u.RetailPoints().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if rp == nil {
			return domain.ErrRetailPointNotFound
		}
		if dto.Name != nil {
			rp.Name = *dto.Name
		}
		if dto.LegalName != nil {
			rp.LegalName = dto.LegalName
		}
		if dto.ClientType != nil {
			rp.ClientType = *dto.ClientType
		}
		if dto.Address != nil {
			rp.Address = *dto.Address
		}
		if dto.Landmark != nil {
			rp.Landmark = dto.Landmark
		}
		if dto.ContactPerson != nil {
			rp.ContactPerson = dto.ContactPerson
		}
		if dto.PhoneNumber != nil {
			rp.PhoneNumber = dto.PhoneNumber
		}
		if dto.INN != nil {
			rp.INN = dto.INN
		}
		if dto.CheckingAccount != nil {
			rp.CheckingAccount = dto.CheckingAccount
		}
		if dto.BankName != nil {
			rp.BankName = dto.BankName
		}
		if dto.MFO != nil {
			rp.MFO = dto.MFO
		}
		if dto.OKED != nil {
			rp.OKED = dto.OKED
		}
		if dto.Latitude != nil {
			rp.Latitude = dto.Latitude
		}
		if dto.Longitude != nil {
			rp.Longitude = dto.Longitude
		}
		if dto.PhotoID != nil {
			rp.PhotoID = dto.PhotoID
		}
		if dto.IsActive != nil {
			rp.IsActive = *dto.IsActive
		}
		if err := rp.Validate(); err != nil {
			return err
		}
		if err := u.RetailPoints().Update(ctx, rp); err != nil {
			return err
		}
		if dto.Visits != nil {
			days := dto.Visits.ToWeekdays()
			rules := make([]*domain.VisitScheduleRule, 0, len(days))
			for _, d := range days {
				rules = append(rules, domain.NewVisitScheduleRule(rp.ID, d))
			}
			if err := u.VisitScheduleRules().ReplaceForRetailPoint(ctx, rp.ID, rules); err != nil {
				return err
			}
		}
		res = rp
		return nil
	})
	metrics.ObserveOperation("retail_point", "update", start, err)
	return res, err
}

func (s *Service) DeleteRetailPoint(ctx context.Context, id uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rp, err := u.RetailPoints().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if rp == nil {
			return domain.ErrRetailPointNotFound
		}
		return u.RetailPoints().Delete(ctx, id)
	})
}

// --- Assignments ---

func (s *Service) AssignEmployee(ctx context.Context, retailPointID, employeeID uuid.UUID) (*domain.RetailPointAssignment, error) {
	var res *domain.RetailPointAssignment
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		res_a, err := s.AssignEmployeeInTx(ctx, u, retailPointID, employeeID)
		res = res_a
		return err
	})
	return res, err
}

func (s *Service) AssignEmployeeInTx(ctx context.Context, u uow.UnitOfWork, retailPointID, employeeID uuid.UUID) (*domain.RetailPointAssignment, error) {
	existing, err := u.RetailPointAssignments().GetByRetailPointID(ctx, retailPointID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		existing.AssignEmployee(employeeID)
		if err := u.RetailPointAssignments().Update(ctx, existing); err != nil {
			return nil, err
		}
		return existing, nil
	}
	a := domain.NewRetailPointAssignment(retailPointID, &employeeID)
	if err := u.RetailPointAssignments().Add(ctx, a); err != nil {
		return nil, err
	}
	return a, nil
}

// --- Members & Invite Codes ---

func (s *Service) GetInviteCode(ctx context.Context, retailPointID uuid.UUID) (string, error) {
	var raw string
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		code, err := u.InviteCodes().GetByRetailPoint(ctx, retailPointID)
		if err != nil {
			return err
		}
		if code == nil {
			return domain.ErrInvalidInviteCode
		}
		dec, err := s.sec.DecryptInviteCode(code.EncryptedCode)
		if err != nil {
			return err
		}
		raw = dec
		return nil
	})
	return raw, err
}

func (s *Service) RegenerateInviteCode(ctx context.Context, retailPointID, employeeID uuid.UUID) (string, error) {
	var raw string
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rawCode, encCode, codeHash, err := s.sec.GenerateInviteCode()
		if err != nil {
			return err
		}
		existing, err := u.InviteCodes().GetByRetailPoint(ctx, retailPointID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if existing != nil {
			existing.Regenerate(encCode, codeHash, now)
			if err := u.InviteCodes().Update(ctx, existing); err != nil {
				return err
			}
		} else {
			c := domain.NewClientInviteCode(retailPointID, encCode, codeHash, employeeID, nil, now)
			if err := u.InviteCodes().Add(ctx, c); err != nil {
				return err
			}
		}
		raw = rawCode
		return nil
	})
	return raw, err
}

func (s *Service) ActivateInviteCode(ctx context.Context, rawCode string, clientID uuid.UUID) (*domain.RetailPointMember, error) {
	var member *domain.RetailPointMember
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		hash := s.sec.HashInviteCode(rawCode)
		invite, err := u.InviteCodes().GetByCodeHash(ctx, hash)
		if err != nil {
			return err
		}
		if invite == nil {
			return domain.ErrInvalidInviteCode
		}
		now := time.Now().UTC()
		if err := invite.Activate(clientID, now); err != nil {
			return err
		}
		if err := u.InviteCodes().Update(ctx, invite); err != nil {
			return err
		}

		exists, err := u.RetailPointMembers().Exists(ctx, invite.RetailPointID, clientID)
		if err != nil {
			return err
		}
		if exists {
			return domain.ErrMembershipAlreadyExists
		}
		m := domain.NewRetailPointMember(invite.RetailPointID, clientID)
		if err := u.RetailPointMembers().Add(ctx, m); err != nil {
			return err
		}
		member = m
		return nil
	})
	return member, err
}

func (s *Service) ListMembersByClient(ctx context.Context, clientID uuid.UUID) ([]*domain.RetailPointMember, error) {
	var res []*domain.RetailPointMember
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPointMembers().GetByClientID(ctx, clientID)
		res = list
		return err
	})
	return res, err
}

func (s *Service) ListMembersByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.RetailPointMember, error) {
	var res []*domain.RetailPointMember
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPointMembers().GetByRetailPoint(ctx, retailPointID)
		res = list
		return err
	})
	return res, err
}

func (s *Service) RemoveMember(ctx context.Context, memberID uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		m, err := u.RetailPointMembers().GetByID(ctx, memberID)
		if err != nil {
			return err
		}
		if m == nil {
			return fmt.Errorf("%w: member %s", domain.ErrMembershipNotFound, memberID)
		}
		return u.RetailPointMembers().Delete(ctx, memberID)
	})
}
