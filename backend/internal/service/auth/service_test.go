package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
)

type memAuthCache struct {
	employees map[uuid.UUID]*domain.AuthenticatedEmployee
	clients   map[uuid.UUID]*domain.AuthenticatedClient
	refresh   map[uuid.UUID]string
}

func newMemAuthCache() *memAuthCache {
	return &memAuthCache{
		employees: make(map[uuid.UUID]*domain.AuthenticatedEmployee),
		clients:   make(map[uuid.UUID]*domain.AuthenticatedClient),
		refresh:   make(map[uuid.UUID]string),
	}
}

func (m *memAuthCache) GetEmployee(_ context.Context, id uuid.UUID) (*domain.AuthenticatedEmployee, error) {
	return m.employees[id], nil
}
func (m *memAuthCache) SetEmployee(_ context.Context, emp *domain.AuthenticatedEmployee, _ time.Duration) error {
	m.employees[emp.ID] = emp
	return nil
}
func (m *memAuthCache) DeleteEmployee(_ context.Context, id uuid.UUID) error {
	delete(m.employees, id)
	return nil
}
func (m *memAuthCache) GetClient(_ context.Context, id uuid.UUID) (*domain.AuthenticatedClient, error) {
	return m.clients[id], nil
}
func (m *memAuthCache) SetClient(_ context.Context, cl *domain.AuthenticatedClient, _ time.Duration) error {
	m.clients[cl.ID] = cl
	return nil
}
func (m *memAuthCache) DeleteClient(_ context.Context, id uuid.UUID) error {
	delete(m.clients, id)
	return nil
}
func (m *memAuthCache) GetRefreshToken(_ context.Context, userID uuid.UUID) (string, error) {
	return m.refresh[userID], nil
}
func (m *memAuthCache) SetRefreshToken(_ context.Context, userID uuid.UUID, token string, _ time.Duration) error {
	m.refresh[userID] = token
	return nil
}
func (m *memAuthCache) DeleteRefreshToken(_ context.Context, userID uuid.UUID) error {
	delete(m.refresh, userID)
	return nil
}

type memEmpRepo struct {
	byID    map[uuid.UUID]*domain.Employee
	byPhone map[string]*domain.Employee
}

func (r *memEmpRepo) Add(_ context.Context, e *domain.Employee) error {
	r.byID[e.ID] = e
	r.byPhone[e.Phone] = e
	return nil
}
func (r *memEmpRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Employee, error) {
	return r.byID[id], nil
}
func (r *memEmpRepo) GetByPhone(_ context.Context, phone string) (*domain.Employee, error) {
	return r.byPhone[phone], nil
}
func (r *memEmpRepo) ExistsByPhone(_ context.Context, phone string) (bool, error) {
	return r.byPhone[phone] != nil, nil
}
func (r *memEmpRepo) ListAll(_ context.Context, _ *domain.EmployeeRole, _ *bool) ([]*domain.Employee, error) {
	var out []*domain.Employee
	for _, e := range r.byID {
		out = append(out, e)
	}
	return out, nil
}
func (r *memEmpRepo) Update(_ context.Context, e *domain.Employee) error {
	r.byID[e.ID] = e
	r.byPhone[e.Phone] = e
	return nil
}
func (r *memEmpRepo) Delete(_ context.Context, id uuid.UUID) error {
	if e := r.byID[id]; e != nil {
		delete(r.byPhone, e.Phone)
		delete(r.byID, id)
	}
	return nil
}

type memDevRepo struct {
	items map[string]*domain.EmployeeDevice
}

func (r *memDevRepo) AddOrUpdate(_ context.Context, d *domain.EmployeeDevice) error {
	r.items[d.FCMToken] = d
	return nil
}
func (r *memDevRepo) ListByEmployee(_ context.Context, empID uuid.UUID) ([]*domain.EmployeeDevice, error) {
	var out []*domain.EmployeeDevice
	for _, d := range r.items {
		if d.EmployeeID == empID {
			out = append(out, d)
		}
	}
	return out, nil
}
func (r *memDevRepo) ListByEmployeeIDs(_ context.Context, _ []uuid.UUID) ([]*domain.EmployeeDevice, error) {
	return nil, nil
}
func (r *memDevRepo) DeleteByToken(_ context.Context, token string) error {
	delete(r.items, token)
	return nil
}
func (r *memDevRepo) DeleteByTokens(_ context.Context, tokens []string) error {
	for _, t := range tokens {
		delete(r.items, t)
	}
	return nil
}
func (r *memDevRepo) DeleteByEmployee(_ context.Context, empID uuid.UUID) error {
	for k, d := range r.items {
		if d.EmployeeID == empID {
			delete(r.items, k)
		}
	}
	return nil
}

type memClientRepo struct {
	byID    map[uuid.UUID]*domain.Client
	byPhone map[string]*domain.Client
	byTG    map[int64]*domain.Client
}

func (r *memClientRepo) Add(_ context.Context, c *domain.Client) error {
	r.byID[c.ID] = c
	r.byPhone[c.Phone] = c
	if c.TelegramChatID != nil {
		r.byTG[*c.TelegramChatID] = c
	}
	return nil
}
func (r *memClientRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Client, error) {
	return r.byID[id], nil
}
func (r *memClientRepo) GetByPhone(_ context.Context, phone string) (*domain.Client, error) {
	return r.byPhone[phone], nil
}
func (r *memClientRepo) GetByTelegramChatID(_ context.Context, chatID int64) (*domain.Client, error) {
	return r.byTG[chatID], nil
}
func (r *memClientRepo) ExistsByPhone(_ context.Context, phone string) (bool, error) {
	return r.byPhone[phone] != nil, nil
}
func (r *memClientRepo) ExistsByTelegramChatID(_ context.Context, chatID int64) (bool, error) {
	return r.byTG[chatID] != nil, nil
}
func (r *memClientRepo) ListAll(_ context.Context, _ bool) ([]*domain.Client, error) {
	var out []*domain.Client
	for _, c := range r.byID {
		out = append(out, c)
	}
	return out, nil
}
func (r *memClientRepo) Update(_ context.Context, c *domain.Client) error {
	r.byID[c.ID] = c
	return nil
}
func (r *memClientRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.byID, id)
	return nil
}

type memInviteRepo struct {
	uow.InviteCodeRepository
	byHash map[string]*domain.ClientInviteCode
}

func (r *memInviteRepo) GetByCodeHash(_ context.Context, hash string) (*domain.ClientInviteCode, error) {
	return r.byHash[hash], nil
}
func (r *memInviteRepo) Update(_ context.Context, c *domain.ClientInviteCode) error {
	r.byHash[c.CodeHash] = c
	return nil
}

type memMemberRepo struct {
	uow.RetailPointMemberRepository
	items []*domain.RetailPointMember
}

func (r *memMemberRepo) Add(_ context.Context, m *domain.RetailPointMember) error {
	r.items = append(r.items, m)
	return nil
}
func (r *memMemberRepo) GetByClientID(_ context.Context, clientID uuid.UUID) ([]*domain.RetailPointMember, error) {
	var out []*domain.RetailPointMember
	for _, m := range r.items {
		if m.ClientID == clientID {
			out = append(out, m)
		}
	}
	return out, nil
}
func (r *memMemberRepo) Exists(_ context.Context, rpID, clientID uuid.UUID) (bool, error) {
	for _, m := range r.items {
		if m.RetailPointID == rpID && m.ClientID == clientID {
			return true, nil
		}
	}
	return false, nil
}

type memOrderRepo struct {
	uow.OrderRepository
	creators map[uuid.UUID]bool
}

func (r *memOrderRepo) ExistsByCreator(_ context.Context, creatorID uuid.UUID) (bool, error) {
	return r.creators[creatorID], nil
}

type memPointRepo struct {
	uow.RetailPointRepository
	byID map[uuid.UUID]*domain.RetailPoint
}

func (r *memPointRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.RetailPoint, error) {
	return r.byID[id], nil
}

func (f *fakeUOW) addRetailPoint(active bool) uuid.UUID {
	id := uuid.New()
	f.points.byID[id] = &domain.RetailPoint{ID: id, IsActive: active}
	return id
}

type fakeUOW struct {
	uow.UnitOfWork
	emps    *memEmpRepo
	devs    *memDevRepo
	clients *memClientRepo
	invites *memInviteRepo
	members *memMemberRepo
	orders  *memOrderRepo
	points  *memPointRepo
}

func (f *fakeUOW) Employees() uow.EmployeeRepository             { return f.emps }
func (f *fakeUOW) EmployeeDevices() uow.EmployeeDeviceRepository { return f.devs }
func (f *fakeUOW) Clients() uow.ClientRepository                 { return f.clients }
func (f *fakeUOW) InviteCodes() uow.InviteCodeRepository         { return f.invites }
func (f *fakeUOW) Orders() uow.OrderRepository                   { return f.orders }
func (f *fakeUOW) RetailPointMembers() uow.RetailPointMemberRepository {
	return f.members
}

func (f *fakeUOW) RetailPoints() uow.RetailPointRepository { return f.points }

type fakeMgr struct{ u *fakeUOW }

func (m *fakeMgr) Do(ctx context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func newTestAuthService() (*Service, *fakeUOW, *memAuthCache, *security.Utils) {
	sec := security.NewUtils(config.AuthConfig{
		SecretKey:              "test-secret-key-32-chars-minimum!!",
		InviteCodeSecretKey:    "invite-secret-key-32-chars-min!!",
		AccessTokenExpireMin:   15,
		RefreshTokenExpireDays: 7,
	})
	u := &fakeUOW{
		emps:    &memEmpRepo{byID: map[uuid.UUID]*domain.Employee{}, byPhone: map[string]*domain.Employee{}},
		devs:    &memDevRepo{items: map[string]*domain.EmployeeDevice{}},
		clients: &memClientRepo{byID: map[uuid.UUID]*domain.Client{}, byPhone: map[string]*domain.Client{}, byTG: map[int64]*domain.Client{}},
		invites: &memInviteRepo{byHash: map[string]*domain.ClientInviteCode{}},
		members: &memMemberRepo{},
		points:  &memPointRepo{byID: map[uuid.UUID]*domain.RetailPoint{}},
		orders:  &memOrderRepo{creators: map[uuid.UUID]bool{}},
	}
	cache := newMemAuthCache()
	svc := NewService(&fakeMgr{u: u}, sec, "bot-token", slog.New(slog.NewTextHandler(io.Discard, nil))).
		WithCache(cache, 7)
	return svc, u, cache, sec
}

func TestEmployeeAuthAndCacheLifecycle(t *testing.T) {
	svc, _, cache, _ := newTestAuthService()
	ctx := context.Background()

	emp, err := svc.CreateEmployee(ctx, CreateEmployeeDTO{
		Phone:    "+998901234567",
		Password: "secret",
		FullName: "Admin",
		Role:     domain.EmployeeRoleAdmin,
	})
	if err != nil {
		t.Fatalf("create employee failed: %v", err)
	}
	if _, err := svc.CreateEmployee(ctx, CreateEmployeeDTO{
		Phone: "+998901234567", Password: "secret", FullName: "Dup", Role: domain.EmployeeRoleAgent,
	}); !errors.Is(err, domain.ErrUserAlreadyExists) {
		t.Fatalf("expected ErrUserAlreadyExists, got %v", err)
	}

	if _, err := svc.LoginEmployee(ctx, "+998901234567", "secret"); !errors.Is(err, domain.ErrUserNotActive) {
		t.Fatalf("expected ErrUserNotActive for newly created employee, got %v", err)
	}
	active := true
	if _, err := svc.UpdateEmployee(ctx, emp.ID, UpdateEmployeeDTO{IsActive: &active}); err != nil {
		t.Fatalf("activate employee failed: %v", err)
	}
	if _, err := svc.LoginEmployee(ctx, "+998901234567", "wrong"); !errors.Is(err, domain.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}
	loginRes, err := svc.LoginEmployee(ctx, "+998901234567", "secret")
	if err != nil || loginRes.Tokens.AccessToken == "" {
		t.Fatalf("login failed: %v", err)
	}
	if cache.refresh[emp.ID] != loginRes.Tokens.RefreshToken {
		t.Fatal("expected refresh token cached in Redis")
	}

	// Auth cache hit
	authEmp, err := svc.GetAuthenticatedEmployee(ctx, emp.ID)
	if err != nil || authEmp.ID != emp.ID || cache.employees[emp.ID] == nil {
		t.Fatalf("expected cached employee, got %+v err=%v", authEmp, err)
	}

	// Refresh token rotation + old token rejection
	newPair, err := svc.RefreshEmployeeToken(ctx, loginRes.Tokens.RefreshToken)
	if err != nil || newPair.AccessToken == "" {
		t.Fatalf("refresh failed: %v", err)
	}
	if cache.refresh[emp.ID] == "other" {
		t.Fatal("unexpected")
	}
	cache.refresh[emp.ID] = "revoked-newer-token"
	if _, err := svc.RefreshEmployeeToken(ctx, newPair.RefreshToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for rotated refresh token, got %v", err)
	}
	delete(cache.refresh, emp.ID)
	if _, err := svc.RefreshEmployeeToken(ctx, newPair.RefreshToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for a token missing in the cache, got %v", err)
	}

	// Devices
	if _, err := svc.RegisterDevice(ctx, emp.ID, "fcm-token-1234567890", "android"); err != nil {
		t.Fatalf("register device failed: %v", err)
	}
	devs, err := svc.ListDevicesByEmployee(ctx, emp.ID)
	if err != nil || len(devs) != 1 {
		t.Fatalf("expected 1 device, got %d err=%v", len(devs), err)
	}
	if err := svc.RemoveDevice(ctx, "fcm-token-1234567890"); err != nil {
		t.Fatalf("remove device failed: %v", err)
	}
	devs, _ = svc.ListDevicesByEmployee(ctx, emp.ID)
	if len(devs) != 0 {
		t.Fatalf("expected 0 devices after remove, got %d", len(devs))
	}
}

func TestClientJoinByInviteAndTelegramLookup(t *testing.T) {
	svc, u, cache, sec := newTestAuthService()
	ctx := context.Background()

	tgID := int64(777888)
	cl := domain.NewClient("+998909998877", "TG Client", nil, &tgID)
	_ = u.clients.Add(ctx, cl)

	rpID := u.addRetailPoint(true)
	rawCode := "123456"
	hash := sec.HashInviteCode(rawCode)
	u.invites.byHash[hash] = domain.NewClientInviteCode(rpID, hash, rawCode, uuid.New(), nil, time.Now().UTC())

	res, err := svc.JoinByInvite(ctx, rawCode, &tgID, nil)
	if err != nil || res.Tokens.AccessToken == "" || res.Client.ID != cl.ID {
		t.Fatalf("join by invite failed: %v", err)
	}
	if cache.refresh[cl.ID] != res.Tokens.RefreshToken {
		t.Fatal("expected client refresh token cached")
	}

	found, memberRP, err := svc.GetClientWithMembershipByTelegramChatID(ctx, tgID)
	if err != nil || found.ID != cl.ID || memberRP == nil || *memberRP != rpID {
		t.Fatalf("unexpected telegram lookup: found=%+v rp=%v err=%v", found, memberRP, err)
	}
}

func TestDeleteClientWithOrdersIsRejected(t *testing.T) {
	svc, u, _, _ := newTestAuthService()
	ctx := context.Background()

	cl := domain.NewClient("+998909998800", "Buyer", nil, nil)
	_ = u.clients.Add(ctx, cl)

	u.orders.creators[cl.ID] = true
	if err := svc.DeleteClient(ctx, cl.ID); !errors.Is(err, domain.ErrClientHasOrders) {
		t.Fatalf("expected ErrClientHasOrders, got %v", err)
	}
	if u.clients.byID[cl.ID] == nil {
		t.Fatal("client with orders must not be deleted")
	}

	u.orders.creators[cl.ID] = false
	if err := svc.DeleteClient(ctx, cl.ID); err != nil {
		t.Fatalf("delete client without orders failed: %v", err)
	}
	if u.clients.byID[cl.ID] != nil {
		t.Fatal("client without orders must be deleted")
	}
}
