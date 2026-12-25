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

		if err := saveVisitScheduleRules(ctx, u, rp.ID, dto.Visits, false); err != nil {
			return err
		}

		rawCode, encCode, codeHash, err := s.sec.GenerateInviteCode()
		if err != nil {
			return err
		}
		invite := domain.NewClientInviteCode(rp.ID, encCode, codeHash, createdByEmployeeID, nil, time.Now().UTC())
		if err := u.InviteCodes().Add(ctx, invite); err != nil {
			return err
		}

		res = &RetailPointWithCode{
			RetailPoint: toOutputRetailPointDTOWithVisits(rp, dto.Visits),
			InviteCode:  rawCode,
		}
		return nil
	})
	metrics.ObserveOperation("retail_point", "create", start, err)
	return res, err
}

func (s *Service) BulkCreateRetailPoints(ctx context.Context, createdByEmployeeID uuid.UUID, items []CreateRetailPointDTO) ([]*RetailPointOutputDTO, error) {
	if len(items) == 0 {
		return nil, domain.ErrBulkCreateRetailPointsRequestEmpty
	}
	var out []*RetailPointOutputDTO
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
		out = make([]*RetailPointOutputDTO, 0, len(rps))
		for i, rp := range rps {
			if err := saveVisitScheduleRules(ctx, u, rp.ID, items[i].Visits, false); err != nil {
				return err
			}
			_, enc, hash, err := s.sec.GenerateInviteCode()
			if err != nil {
				return err
			}
			codes = append(codes, domain.NewClientInviteCode(rp.ID, enc, hash, createdByEmployeeID, nil, now))
			out = append(out, toOutputRetailPointDTOWithVisits(rp, items[i].Visits))
		}
		if err := u.InviteCodes().AddMany(ctx, codes); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) GetRetailPoint(ctx context.Context, id uuid.UUID) (*RetailPointOutputDTO, error) {
	var res *RetailPointOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		rp, err := u.RetailPoints().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if rp == nil {
			return domain.ErrRetailPointNotFound
		}
		rules, err := u.VisitScheduleRules().ListByRetailPoint(ctx, id)
		if err != nil {
			return err
		}
		res = toOutputRetailPointDTOWithVisits(rp, visitsDatesFromRules(rules))
		return nil
	})
	return res, err
}

func (s *Service) GetRetailPointDetails(ctx context.Context, id uuid.UUID) (*RetailPointDetailsOutputDTO, error) {
	var res *RetailPointDetailsOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		d, err := u.RetailPoints().GetDetailsByID(ctx, id)
		if err != nil {
			return err
		}
		if d == nil {
			return domain.ErrRetailPointNotFound
		}
		rules, err := u.VisitScheduleRules().ListByRetailPoint(ctx, id)
		if err != nil {
			return err
		}
		res = toOutputRetailPointDetailsDTO(d, visitsDatesFromRules(rules))
		return nil
	})
	return res, err
}

func (s *Service) ListRetailPoints(ctx context.Context, onlyActive bool) ([]*RetailPointOutputDTO, error) {
	var out []*RetailPointOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListAll(ctx, onlyActive)
		if err != nil {
			return err
		}
		out, err = hydrateRetailPointsVisits(ctx, u, list)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ListRetailPointsPage(ctx context.Context, onlyActive bool, limit, offset int) ([]*RetailPointOutputDTO, error) {
	var out []*RetailPointOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListPaginated(ctx, onlyActive, limit, offset)
		if err != nil {
			return err
		}
		out, err = hydrateRetailPointsVisits(ctx, u, list)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ListRetailPointsByEmployee(ctx context.Context, employeeID uuid.UUID, onlyActive bool) ([]*RetailPointOutputDTO, error) {
	var out []*RetailPointOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListByEmployee(ctx, employeeID, onlyActive)
		if err != nil {
			return err
		}
		out, err = hydrateRetailPointsVisits(ctx, u, list)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ListDebtors(ctx context.Context, employeeID *uuid.UUID, limit, offset int) ([]*RetailPointDebtorOutputDTO, error) {
	var res []*uow.RetailPointDebtor
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListDebtors(ctx, employeeID, limit, offset)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputRetailPointDebtorDTOs(res), nil
}

func (s *Service) UpdateRetailPoint(ctx context.Context, id uuid.UUID, dto UpdateRetailPointDTO) (*RetailPointOutputDTO, error) {
	start := time.Now()
	var res *RetailPointOutputDTO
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
		var visits VisitsDatesDTO
		if dto.Visits != nil {
			if err := saveVisitScheduleRules(ctx, u, rp.ID, *dto.Visits, true); err != nil {
				return err
			}
			visits = *dto.Visits
		} else {
			rules, err := u.VisitScheduleRules().ListByRetailPoint(ctx, rp.ID)
			if err != nil {
				return err
			}
			visits = visitsDatesFromRules(rules)
		}
		res = toOutputRetailPointDTOWithVisits(rp, visits)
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

func (s *Service) AssignEmployee(ctx context.Context, retailPointID, employeeID uuid.UUID) (*RetailPointAssignmentOutputDTO, error) {
	var res *domain.RetailPointAssignment
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		res_a, err := s.AssignEmployeeInTx(ctx, u, retailPointID, employeeID)
		res = res_a
		return err
	})
	return toOutputRetailPointAssignmentDTO(res), err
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

func (s *Service) ActivateInviteCode(ctx context.Context, rawCode string, clientID uuid.UUID) (*RetailPointMemberOutputDTO, error) {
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
	return toOutputRetailPointMemberDTO(member), err
}

func (s *Service) ListMembersByClient(ctx context.Context, clientID uuid.UUID) ([]*RetailPointMemberOutputDTO, error) {
	var res []*domain.RetailPointMember
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPointMembers().GetByClientID(ctx, clientID)
		res = list
		return err
	})
	if err != nil {
		return nil, err
	}
	return toOutputRetailPointMemberDTOs(res), nil
}

func (s *Service) ListMembersByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*RetailPointMemberOutputDTO, error) {
	var res []*domain.RetailPointMember
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPointMembers().GetByRetailPoint(ctx, retailPointID)
		res = list
		return err
	})
	if err != nil {
		return nil, err
	}
	return toOutputRetailPointMemberDTOs(res), nil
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

func (s *Service) ListRetailPointsByEmployeeAndWeekday(ctx context.Context, employeeID uuid.UUID, weekday domain.Weekday, onlyActive bool) ([]*RetailPointOutputDTO, error) {
	var out []*RetailPointOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListByEmployeeAndWeekday(ctx, employeeID, weekday, onlyActive)
		if err != nil {
			return err
		}
		out, err = hydrateRetailPointsVisits(ctx, u, list)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ListRetailPointsByEmployeeAndPlanDate(ctx context.Context, employeeID uuid.UUID, planDate time.Time, onlyActive bool) ([]*RetailPointOutputDTO, error) {
	var out []*RetailPointOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.RetailPoints().ListByEmployeeAndPlanDate(ctx, employeeID, planDate, onlyActive)
		if err != nil {
			return err
		}
		out, err = hydrateRetailPointsVisits(ctx, u, list)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) LeaveRetailPointByClient(ctx context.Context, clientID uuid.UUID) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByID(ctx, clientID)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		memberships, err := u.RetailPointMembers().GetByClientID(ctx, clientID)
		if err != nil {
			return err
		}
		for _, m := range memberships {
			if err := u.RetailPointMembers().Delete(ctx, m.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) ListActiveRetailPointsForB2C(ctx context.Context) ([]*RetailPointOutputDTO, error) {
	return s.ListRetailPoints(ctx, true)
}

func saveVisitScheduleRules(ctx context.Context, u uow.UnitOfWork, retailPointID uuid.UUID, visits VisitsDatesDTO, replaceEmpty bool) error {
	days := visits.ToWeekdays()
	if len(days) == 0 && !replaceEmpty {
		return nil
	}
	rules := make([]*domain.VisitScheduleRule, 0, len(days))
	for _, d := range days {
		rules = append(rules, domain.NewVisitScheduleRule(retailPointID, d))
	}
	return u.VisitScheduleRules().ReplaceForRetailPoint(ctx, retailPointID, rules)
}

func hydrateRetailPointsVisits(ctx context.Context, u uow.UnitOfWork, list []*domain.RetailPoint) ([]*RetailPointOutputDTO, error) {
	out := make([]*RetailPointOutputDTO, 0, len(list))
	if len(list) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, rp := range list {
		ids = append(ids, rp.ID)
	}
	rules, err := u.VisitScheduleRules().ListByRetailPoints(ctx, ids)
	if err != nil {
		return nil, err
	}
	byRP := make(map[uuid.UUID][]*domain.VisitScheduleRule, len(list))
	for _, r := range rules {
		byRP[r.RetailPointID] = append(byRP[r.RetailPointID], r)
	}
	for _, rp := range list {
		out = append(out, toOutputRetailPointDTOWithVisits(rp, visitsDatesFromRules(byRP[rp.ID])))
	}
	return out, nil
}
