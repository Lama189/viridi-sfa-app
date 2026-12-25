package auth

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

type AuthCache interface {
	GetEmployee(ctx context.Context, id uuid.UUID) (*domain.AuthenticatedEmployee, error)
	SetEmployee(ctx context.Context, emp *domain.AuthenticatedEmployee, ttl time.Duration) error
	DeleteEmployee(ctx context.Context, id uuid.UUID) error
	GetClient(ctx context.Context, id uuid.UUID) (*domain.AuthenticatedClient, error)
	SetClient(ctx context.Context, cl *domain.AuthenticatedClient, ttl time.Duration) error
	DeleteClient(ctx context.Context, id uuid.UUID) error
	GetRefreshToken(ctx context.Context, userID uuid.UUID) (string, error)
	SetRefreshToken(ctx context.Context, userID uuid.UUID, token string, ttl time.Duration) error
	DeleteRefreshToken(ctx context.Context, userID uuid.UUID) error
}

type Service struct {
	uowManager uow.Manager
	sec        *security.Utils
	botToken   string
	cache      AuthCache
	refreshTTL time.Duration
	logger     *slog.Logger
}

func NewService(uowManager uow.Manager, sec *security.Utils, botToken string, logger *slog.Logger) *Service {
	return &Service{
		uowManager: uowManager,
		sec:        sec,
		botToken:   botToken,
		refreshTTL: 7 * 24 * time.Hour,
		logger:     logger,
	}
}

func (s *Service) WithCache(cache AuthCache, refreshExpireDays int) *Service {
	s.cache = cache
	if refreshExpireDays > 0 {
		s.refreshTTL = time.Duration(refreshExpireDays) * 24 * time.Hour
	}
	return s
}

func (s *Service) GetAuthenticatedEmployee(ctx context.Context, id uuid.UUID) (*domain.AuthenticatedEmployee, error) {
	if s.cache != nil {
		if cached, err := s.cache.GetEmployee(ctx, id); err == nil && cached != nil {
			return cached, nil
		}
	}
	emp, err := s.GetEmployee(ctx, id)
	if err != nil {
		return nil, err
	}
	authEmp := &domain.AuthenticatedEmployee{
		ID:       emp.ID,
		Phone:    emp.Phone,
		FullName: emp.FullName,
		Role:     emp.Role,
		IsActive: emp.IsActive,
	}
	if s.cache != nil {
		_ = s.cache.SetEmployee(ctx, authEmp, 15*time.Minute)
	}
	return authEmp, nil
}

func (s *Service) GetAuthenticatedClient(ctx context.Context, id uuid.UUID) (*domain.AuthenticatedClient, error) {
	if s.cache != nil {
		if cached, err := s.cache.GetClient(ctx, id); err == nil && cached != nil {
			return cached, nil
		}
	}
	cl, err := s.GetClient(ctx, id)
	if err != nil {
		return nil, err
	}
	authCl := &domain.AuthenticatedClient{
		ID:             cl.ID,
		Phone:          cl.Phone,
		FullName:       cl.FullName,
		IsActive:       cl.IsActive,
		TelegramChatID: cl.TelegramChatID,
	}
	if s.cache != nil {
		_ = s.cache.SetClient(ctx, authCl, 15*time.Minute)
	}
	return authCl, nil
}

// --- Employees ---

func (s *Service) CreateEmployee(ctx context.Context, dto CreateEmployeeDTO) (*EmployeeOutputDTO, error) {
	if err := dto.normalize(); err != nil {
		return nil, err
	}
	start := time.Now()
	var res *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		exists, err := u.Employees().ExistsByPhone(ctx, dto.Phone)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: employee with phone '%s' already exists", domain.ErrUserAlreadyExists, dto.Phone)
		}

		hash, err := s.sec.HashPassword(dto.Password)
		if err != nil {
			return err
		}
		emp := domain.NewEmployee(dto.Phone, hash, dto.FullName, dto.Role)
		emp.IsActive = false

		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		res = emp
		return nil
	})
	metrics.ObserveOperation("employee", "create", start, err)
	return toOutputEmployeeDTO(res), err
}

func (s *Service) GetEmployee(ctx context.Context, id uuid.UUID) (*EmployeeOutputDTO, error) {
	var res *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		emp, err := u.Employees().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if emp == nil {
			return domain.ErrEmployeeNotFound
		}
		res = emp
		return nil
	})
	return toOutputEmployeeDTO(res), err
}

func (s *Service) ListEmployees(ctx context.Context, role *domain.EmployeeRole, onlyActive *bool) ([]*EmployeeOutputDTO, error) {
	var res []*domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Employees().ListAll(ctx, role, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputEmployeeDTOs(res), nil
}

func (s *Service) UpdateEmployee(ctx context.Context, id uuid.UUID, dto UpdateEmployeeDTO) (*EmployeeOutputDTO, error) {
	if err := dto.normalize(); err != nil {
		return nil, err
	}
	start := time.Now()
	var res *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		emp, err := u.Employees().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if emp == nil {
			return domain.ErrEmployeeNotFound
		}

		if dto.Phone != nil {
			existing, err := u.Employees().GetByPhone(ctx, *dto.Phone)
			if err != nil {
				return err
			}
			if existing != nil && existing.ID != id {
				return fmt.Errorf("%w: phone '%s' is already in use", domain.ErrUserAlreadyExists, *dto.Phone)
			}
			emp.Phone = *dto.Phone
		}
		if dto.Password != nil {
			hash, err := s.sec.HashPassword(*dto.Password)
			if err != nil {
				return err
			}
			emp.PasswordHash = hash
		}
		if dto.FullName != nil {
			emp.FullName = *dto.FullName
		}
		if dto.Role != nil {
			emp.Role = *dto.Role
		}
		if dto.IsActive != nil {
			emp.IsActive = *dto.IsActive
		}
		emp.UpdatedAt = time.Now().UTC()

		if err := u.Employees().Update(ctx, emp); err != nil {
			return err
		}
		res = emp
		return nil
	})
	metrics.ObserveOperation("employee", "update", start, err)
	if err == nil && s.cache != nil {
		_ = s.cache.DeleteEmployee(ctx, id)
		if dto.IsActive != nil && !*dto.IsActive {
			_ = s.cache.DeleteRefreshToken(ctx, id)
		}
	}
	return toOutputEmployeeDTO(res), err
}

func (s *Service) DeleteEmployee(ctx context.Context, id uuid.UUID) error {
	start := time.Now()
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		emp, err := u.Employees().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if emp == nil {
			return domain.ErrEmployeeNotFound
		}
		return u.Employees().Delete(ctx, id)
	})
	metrics.ObserveOperation("employee", "delete", start, err)
	if err == nil && s.cache != nil {
		_ = s.cache.DeleteEmployee(ctx, id)
		_ = s.cache.DeleteRefreshToken(ctx, id)
	}
	return err
}

func (s *Service) LoginEmployee(ctx context.Context, phone, password string) (*EmployeeWithTokens, error) {
	var emp *domain.Employee
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		e, err := u.Employees().GetByPhone(ctx, phone)
		if err != nil {
			return err
		}
		if e == nil {
			return domain.ErrUserNotFound
		}
		emp = e
		return nil
	})
	if err != nil {
		return nil, err
	}

	if !s.sec.VerifyPassword(password, emp.PasswordHash) {
		return nil, domain.ErrInvalidPassword
	}
	if !emp.IsActive {
		return nil, domain.ErrUserNotActive
	}

	tokens, err := s.issueEmployeeTokens(ctx, emp)
	if err != nil {
		return nil, err
	}
	return &EmployeeWithTokens{Employee: toOutputEmployeeDTO(emp), Tokens: tokens}, nil
}

func (s *Service) RefreshEmployeeToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.sec.VerifyToken(refreshToken, "refresh")
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	sub, _ := claims["sub"].(string)
	empID, err := uuid.Parse(sub)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	if s.cache != nil {
		stored, err := s.cache.GetRefreshToken(ctx, empID)
		if err != nil {
			return nil, err
		}
		if stored != refreshToken {
			return nil, domain.ErrUnauthorized
		}
	}

	var emp *domain.Employee
	if err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		e, err := u.Employees().GetByID(ctx, empID)
		if err != nil {
			return err
		}
		if e == nil {
			return domain.ErrEmployeeNotFound
		}
		emp = e
		return nil
	}); err != nil {
		return nil, err
	}
	if !emp.IsActive {
		return nil, domain.ErrUserNotActive
	}

	tokens, err := s.issueEmployeeTokens(ctx, emp)
	if err != nil {
		return nil, err
	}
	return &tokens, nil
}

func (s *Service) issueEmployeeTokens(ctx context.Context, emp *domain.Employee) (TokenPair, error) {
	extra := map[string]any{
		"role":      string(emp.Role),
		"phone":     emp.Phone,
		"user_type": "employee",
	}
	access, err := s.sec.GenerateAccessToken(emp.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	refresh, err := s.sec.GenerateRefreshToken(emp.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	if s.cache != nil {
		_ = s.cache.SetRefreshToken(ctx, emp.ID, refresh, s.refreshTTL)
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "bearer",
	}, nil
}

// --- Employee Devices ---

func (s *Service) RegisterDevice(ctx context.Context, employeeID uuid.UUID, fcmToken, deviceType string) (*EmployeeDeviceOutputDTO, error) {
	var res *domain.EmployeeDevice
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		dev := domain.NewEmployeeDevice(employeeID, fcmToken, deviceType)
		if err := u.EmployeeDevices().AddOrUpdate(ctx, dev); err != nil {
			return err
		}
		res = dev
		return nil
	})
	return toOutputEmployeeDeviceDTO(res), err
}

func (s *Service) RemoveDevice(ctx context.Context, fcmToken string) error {
	return s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		return u.EmployeeDevices().DeleteByToken(ctx, fcmToken)
	})
}

func (s *Service) ListDevicesByEmployee(ctx context.Context, employeeID uuid.UUID) ([]*EmployeeDeviceOutputDTO, error) {
	var res []*EmployeeDeviceOutputDTO
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.EmployeeDevices().ListByEmployee(ctx, employeeID)
		if err != nil {
			return err
		}
		res = make([]*EmployeeDeviceOutputDTO, 0, len(list))
		for _, d := range list {
			res = append(res, toOutputEmployeeDeviceDTO(d))
		}
		return nil
	})
	return res, err
}

// --- Clients ---

func (s *Service) RegisterClient(ctx context.Context, dto RegisterClientDTO) (*ClientWithTokens, error) {
	if err := dto.normalize(); err != nil {
		return nil, err
	}
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		exists, err := u.Clients().ExistsByPhone(ctx, dto.Phone)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("%w: client with phone '%s' already exists", domain.ErrUserAlreadyExists, dto.Phone)
		}

		if dto.TelegramChatID != nil {
			linked, err := u.Clients().GetByTelegramChatID(ctx, *dto.TelegramChatID)
			if err != nil {
				return err
			}
			if linked != nil {
				return fmt.Errorf("%w: client with this telegram account already exists", domain.ErrUserAlreadyExists)
			}
		}

		var passHash *string
		if dto.Password != nil && *dto.Password != "" {
			h, err := s.sec.HashPassword(*dto.Password)
			if err != nil {
				return err
			}
			passHash = &h
		}

		c := domain.NewClient(dto.Phone, dto.FullName, passHash, dto.TelegramChatID)
		if err := u.Clients().Add(ctx, c); err != nil {
			return err
		}
		if err := s.joinRetailPoint(ctx, u, c.ID, dto.InviteCode); err != nil {
			return err
		}
		res = c
		return nil
	})
	if err != nil {
		return nil, err
	}
	tokens, err := s.issueClientTokens(ctx, res)
	if err != nil {
		return nil, err
	}
	return &ClientWithTokens{Client: toOutputClientDTO(res), Tokens: tokens}, nil
}

func (s *Service) joinRetailPoint(ctx context.Context, u uow.UnitOfWork, clientID uuid.UUID, inviteCode string) error {
	invite, err := u.InviteCodes().GetByCodeHash(ctx, s.sec.HashInviteCode(inviteCode))
	if err != nil {
		return err
	}
	if invite == nil {
		return domain.ErrInvalidInviteCode
	}
	if err := invite.Activate(clientID, time.Now().UTC()); err != nil {
		return err
	}
	point, err := u.RetailPoints().GetByID(ctx, invite.RetailPointID)
	if err != nil {
		return err
	}
	if point == nil {
		return domain.ErrRetailPointNotFound
	}
	if !point.IsActive {
		return domain.ErrRetailPointInactive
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
	return u.RetailPointMembers().Add(ctx, domain.NewRetailPointMember(invite.RetailPointID, clientID))
}

func (s *Service) GetClient(ctx context.Context, id uuid.UUID) (*ClientOutputDTO, error) {
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		res = c
		return nil
	})
	return toOutputClientDTO(res), err
}

func (s *Service) GetClientByTelegramChatID(ctx context.Context, chatID int64) (*ClientOutputDTO, error) {
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByTelegramChatID(ctx, chatID)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		res = c
		return nil
	})
	return toOutputClientDTO(res), err
}

func (s *Service) GetClientWithMembershipByTelegramChatID(ctx context.Context, chatID int64) (*ClientOutputDTO, *uuid.UUID, error) {
	var res *domain.Client
	var rpID *uuid.UUID
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByTelegramChatID(ctx, chatID)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		memberships, err := u.RetailPointMembers().GetByClientID(ctx, c.ID)
		if err != nil {
			return err
		}
		if len(memberships) > 0 {
			id := memberships[0].RetailPointID
			rpID = &id
		}
		res = c
		return nil
	})
	return toOutputClientDTO(res), rpID, err
}

func (s *Service) JoinByInvite(ctx context.Context, inviteCode string, telegramChatID *int64, clientID *uuid.UUID) (*ClientWithTokens, error) {
	var out *ClientWithTokens
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		var c *domain.Client
		var err error
		if clientID != nil {
			c, err = u.Clients().GetByID(ctx, *clientID)
		} else if telegramChatID != nil {
			c, err = u.Clients().GetByTelegramChatID(ctx, *telegramChatID)
		}
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		if !c.IsActive {
			return domain.ErrUserNotActive
		}

		if err := s.joinRetailPoint(ctx, u, c.ID, inviteCode); err != nil {
			return err
		}

		tokens, err := s.issueClientTokens(ctx, c)
		if err != nil {
			return err
		}
		out = &ClientWithTokens{
			Client: toOutputClientDTO(c),
			Tokens: tokens,
		}
		return nil
	})
	return out, err
}

func (s *Service) ListClients(ctx context.Context, onlyActive bool) ([]*ClientOutputDTO, error) {
	var res []*domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Clients().ListAll(ctx, onlyActive)
		if err != nil {
			return err
		}
		res = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toOutputClientDTOs(res), nil
}

func (s *Service) UpdateClient(ctx context.Context, id uuid.UUID, dto UpdateClientDTO) (*ClientOutputDTO, error) {
	if err := dto.normalize(); err != nil {
		return nil, err
	}
	var res *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		if dto.Phone != nil && *dto.Phone != c.Phone {
			exists, err := u.Clients().ExistsByPhone(ctx, *dto.Phone)
			if err != nil {
				return err
			}
			if exists {
				return fmt.Errorf("%w: phone '%s' is already in use", domain.ErrUserAlreadyExists, *dto.Phone)
			}
			c.Phone = *dto.Phone
		}
		if dto.FullName != nil {
			c.FullName = *dto.FullName
		}
		if dto.Password != nil && *dto.Password != "" {
			h, err := s.sec.HashPassword(*dto.Password)
			if err != nil {
				return err
			}
			c.PasswordHash = &h
		}
		if dto.TelegramChatID != nil {
			c.TelegramChatID = dto.TelegramChatID
		}
		if dto.IsActive != nil {
			c.IsActive = *dto.IsActive
		}
		c.UpdatedAt = time.Now().UTC()
		if err := u.Clients().Update(ctx, c); err != nil {
			return err
		}
		res = c
		return nil
	})
	if err == nil && s.cache != nil {
		_ = s.cache.DeleteClient(ctx, id)
		if dto.IsActive != nil && !*dto.IsActive {
			_ = s.cache.DeleteRefreshToken(ctx, id)
		}
	}
	return toOutputClientDTO(res), err
}

func (s *Service) DeleteClient(ctx context.Context, id uuid.UUID) error {
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		c, err := u.Clients().GetByID(ctx, id)
		if err != nil {
			return err
		}
		if c == nil {
			return domain.ErrUserNotFound
		}
		hasOrders, err := u.Orders().ExistsByCreator(ctx, id)
		if err != nil {
			return err
		}
		if hasOrders {
			return domain.ErrClientHasOrders
		}
		return u.Clients().Delete(ctx, id)
	})
	if err == nil && s.cache != nil {
		_ = s.cache.DeleteClient(ctx, id)
		_ = s.cache.DeleteRefreshToken(ctx, id)
	}
	return err
}

func (s *Service) LoginClient(ctx context.Context, phone, password string) (*ClientWithTokens, error) {
	var c *domain.Client
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.Clients().GetByPhone(ctx, phone)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrUserNotFound
		}
		c = found
		return nil
	})
	if err != nil {
		return nil, err
	}
	if c.PasswordHash == nil || !s.sec.VerifyPassword(password, *c.PasswordHash) {
		return nil, domain.ErrInvalidPassword
	}
	if !c.IsActive {
		return nil, domain.ErrUserNotActive
	}
	tokens, err := s.issueClientTokens(ctx, c)
	if err != nil {
		return nil, err
	}
	return &ClientWithTokens{Client: toOutputClientDTO(c), Tokens: tokens}, nil
}

func (s *Service) LoginClientByTelegramInitData(ctx context.Context, initData string) (*ClientWithTokens, error) {
	parsed, err := security.VerifyTelegramInitData(initData, s.botToken)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrUnauthorized, err)
	}
	if parsed.User == nil || parsed.User.ID == 0 {
		return nil, fmt.Errorf("%w: missing telegram user", domain.ErrUnauthorized)
	}

	var c *domain.Client
	if err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.Clients().GetByTelegramChatID(ctx, parsed.User.ID)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrUserNotFound
		}
		c = found
		return nil
	}); err != nil {
		return nil, err
	}
	if !c.IsActive {
		return nil, domain.ErrUserNotActive
	}
	tokens, err := s.issueClientTokens(ctx, c)
	if err != nil {
		return nil, err
	}
	return &ClientWithTokens{Client: toOutputClientDTO(c), Tokens: tokens}, nil
}

func (s *Service) RefreshClientToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.sec.VerifyToken(refreshToken, "refresh")
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	sub, _ := claims["sub"].(string)
	clientID, err := uuid.Parse(sub)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	if s.cache != nil {
		stored, err := s.cache.GetRefreshToken(ctx, clientID)
		if err != nil {
			return nil, err
		}
		if stored != refreshToken {
			return nil, domain.ErrUnauthorized
		}
	}

	var c *domain.Client
	if err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		found, err := u.Clients().GetByID(ctx, clientID)
		if err != nil {
			return err
		}
		if found == nil {
			return domain.ErrUserNotFound
		}
		c = found
		return nil
	}); err != nil {
		return nil, err
	}
	if !c.IsActive {
		return nil, domain.ErrUserNotActive
	}
	tokens, err := s.issueClientTokens(ctx, c)
	if err != nil {
		return nil, err
	}
	return &tokens, nil
}

func (s *Service) issueClientTokens(ctx context.Context, c *domain.Client) (TokenPair, error) {
	extra := map[string]any{
		"phone":     c.Phone,
		"user_type": "client",
	}
	access, err := s.sec.GenerateAccessToken(c.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	refresh, err := s.sec.GenerateRefreshToken(c.ID.String(), extra)
	if err != nil {
		return TokenPair{}, err
	}
	if s.cache != nil {
		_ = s.cache.SetRefreshToken(ctx, c.ID, refresh, s.refreshTTL)
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "bearer",
	}, nil
}
