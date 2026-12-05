package retail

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

type memRPRepo struct {
	uow.RetailPointRepository
	items map[uuid.UUID]*domain.RetailPoint
}

func (r *memRPRepo) Add(_ context.Context, rp *domain.RetailPoint) error {
	r.items[rp.ID] = rp
	return nil
}
func (r *memRPRepo) AddMany(_ context.Context, list []*domain.RetailPoint) error {
	for _, rp := range list {
		r.items[rp.ID] = rp
	}
	return nil
}
func (r *memRPRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.RetailPoint, error) {
	return r.items[id], nil
}
func (r *memRPRepo) ExistsByNameAndAddress(_ context.Context, name, addr string) (bool, error) {
	for _, rp := range r.items {
		if rp.Name == name && rp.Address == addr {
			return true, nil
		}
	}
	return false, nil
}
func (r *memRPRepo) ExistingIdentities(_ context.Context, _ []domain.RetailPointIdentity) (map[domain.RetailPointIdentity]struct{}, error) {
	return map[domain.RetailPointIdentity]struct{}{}, nil
}
func (r *memRPRepo) FindExistingByIdentity(_ context.Context, list []domain.RetailPointIdentity) (map[domain.RetailPointIdentity]uuid.UUID, error) {
	out := map[domain.RetailPointIdentity]uuid.UUID{}
	for _, id := range list {
		for _, rp := range r.items {
			if rp.Name == id.Name && rp.Address == id.Address {
				out[id] = rp.ID
			}
		}
	}
	return out, nil
}
func (r *memRPRepo) ListAll(_ context.Context, _ bool) ([]*domain.RetailPoint, error) {
	var out []*domain.RetailPoint
	for _, rp := range r.items {
		out = append(out, rp)
	}
	return out, nil
}
func (r *memRPRepo) ListByEmployeeAndWeekday(_ context.Context, _ uuid.UUID, _ domain.Weekday, _ bool) ([]*domain.RetailPoint, error) {
	return r.ListAll(context.Background(), true)
}

type memAssignRepo struct {
	uow.RetailPointAssignmentRepository
	byRP map[uuid.UUID]*domain.RetailPointAssignment
}

func (r *memAssignRepo) Add(_ context.Context, a *domain.RetailPointAssignment) error {
	r.byRP[a.RetailPointID] = a
	return nil
}
func (r *memAssignRepo) GetByRetailPointID(_ context.Context, rpID uuid.UUID) (*domain.RetailPointAssignment, error) {
	return r.byRP[rpID], nil
}
func (r *memAssignRepo) Update(_ context.Context, a *domain.RetailPointAssignment) error {
	r.byRP[a.RetailPointID] = a
	return nil
}

type memInvRepo struct {
	uow.InviteCodeRepository
	byHash map[string]*domain.ClientInviteCode
	byRP   map[uuid.UUID]*domain.ClientInviteCode
}

func (r *memInvRepo) Add(_ context.Context, c *domain.ClientInviteCode) error {
	r.byHash[c.CodeHash] = c
	r.byRP[c.RetailPointID] = c
	return nil
}
func (r *memInvRepo) AddMany(_ context.Context, list []*domain.ClientInviteCode) error {
	for _, c := range list {
		_ = r.Add(context.Background(), c)
	}
	return nil
}
func (r *memInvRepo) GetByRetailPoint(_ context.Context, rpID uuid.UUID) (*domain.ClientInviteCode, error) {
	return r.byRP[rpID], nil
}
func (r *memInvRepo) GetByCodeHash(_ context.Context, h string) (*domain.ClientInviteCode, error) {
	return r.byHash[h], nil
}
func (r *memInvRepo) Update(_ context.Context, c *domain.ClientInviteCode) error {
	return r.Add(context.Background(), c)
}

type memMemRepo struct {
	uow.RetailPointMemberRepository
	byID map[uuid.UUID]*domain.RetailPointMember
}

func (r *memMemRepo) Add(_ context.Context, m *domain.RetailPointMember) error {
	r.byID[m.ID] = m
	return nil
}
func (r *memMemRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.RetailPointMember, error) {
	return r.byID[id], nil
}
func (r *memMemRepo) GetByClientID(_ context.Context, clientID uuid.UUID) ([]*domain.RetailPointMember, error) {
	var out []*domain.RetailPointMember
	for _, m := range r.byID {
		if m.ClientID == clientID {
			out = append(out, m)
		}
	}
	return out, nil
}
func (r *memMemRepo) GetByRetailPoint(_ context.Context, rpID uuid.UUID) ([]*domain.RetailPointMember, error) {
	var out []*domain.RetailPointMember
	for _, m := range r.byID {
		if m.RetailPointID == rpID {
			out = append(out, m)
		}
	}
	return out, nil
}
func (r *memMemRepo) Exists(_ context.Context, rpID, clientID uuid.UUID) (bool, error) {
	for _, m := range r.byID {
		if m.RetailPointID == rpID && m.ClientID == clientID {
			return true, nil
		}
	}
	return false, nil
}
func (r *memMemRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.byID, id)
	return nil
}

type memEmpStub struct {
	uow.EmployeeRepository
	items map[uuid.UUID]*domain.Employee
}

func (r *memEmpStub) GetByID(_ context.Context, id uuid.UUID) (*domain.Employee, error) {
	return r.items[id], nil
}

type memClientStub struct {
	uow.ClientRepository
	items map[uuid.UUID]*domain.Client
}

func (r *memClientStub) GetByID(_ context.Context, id uuid.UUID) (*domain.Client, error) {
	return r.items[id], nil
}

type memRuleStub struct {
	uow.VisitScheduleRuleRepository
}

func (r *memRuleStub) Add(_ context.Context, _ *domain.VisitScheduleRule) error { return nil }

type fakeRetUOW struct {
	uow.UnitOfWork
	rps     *memRPRepo
	assigns *memAssignRepo
	invites *memInvRepo
	members *memMemRepo
	emps    *memEmpStub
	clients *memClientStub
	rules   *memRuleStub
}

func (f *fakeRetUOW) RetailPoints() uow.RetailPointRepository { return f.rps }
func (f *fakeRetUOW) RetailPointAssignments() uow.RetailPointAssignmentRepository {
	return f.assigns
}
func (f *fakeRetUOW) InviteCodes() uow.InviteCodeRepository               { return f.invites }
func (f *fakeRetUOW) RetailPointMembers() uow.RetailPointMemberRepository { return f.members }
func (f *fakeRetUOW) Employees() uow.EmployeeRepository                   { return f.emps }
func (f *fakeRetUOW) Clients() uow.ClientRepository                       { return f.clients }
func (f *fakeRetUOW) VisitScheduleRules() uow.VisitScheduleRuleRepository {
	return f.rules
}

type fakeRetMgr struct{ u *fakeRetUOW }

func (m *fakeRetMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

func TestRetailServiceLifecycle(t *testing.T) {
	emp := domain.NewEmployee("+998901234567", "h", "Agent", domain.EmployeeRoleAgent)
	cl := domain.NewClient("+998909998877", "Client", nil, nil)
	u := &fakeRetUOW{
		rps:     &memRPRepo{items: map[uuid.UUID]*domain.RetailPoint{}},
		assigns: &memAssignRepo{byRP: map[uuid.UUID]*domain.RetailPointAssignment{}},
		invites: &memInvRepo{byHash: map[string]*domain.ClientInviteCode{}, byRP: map[uuid.UUID]*domain.ClientInviteCode{}},
		members: &memMemRepo{byID: map[uuid.UUID]*domain.RetailPointMember{}},
		emps:    &memEmpStub{items: map[uuid.UUID]*domain.Employee{emp.ID: emp}},
		clients: &memClientStub{items: map[uuid.UUID]*domain.Client{cl.ID: cl}},
		rules:   &memRuleStub{},
	}
	sec := security.NewUtils(config.AuthConfig{InviteCodeSecretKey: "invite-secret-key-32-chars-min!!"})
	svc := NewService(&fakeRetMgr{u: u}, sec, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	res, err := svc.CreateRetailPoint(ctx, emp.ID, CreateRetailPointDTO{
		Name: "Shop A", Address: "Street 1", ClientType: domain.ClientTypeB,
	})
	if err != nil || res.InviteCode == "" {
		t.Fatalf("create retail point failed: %v", err)
	}

	bulk, err := svc.BulkCreateRetailPoints(ctx, emp.ID, []CreateRetailPointDTO{
		{Name: "Shop A", Address: "Street 1", ClientType: domain.ClientTypeB},
		{Name: "Shop B", Address: "Street 2", ClientType: domain.ClientTypeC},
	})
	if err != nil || len(bulk) == 0 {
		t.Fatalf("expected bulk create to succeed, got %d err=%v", len(bulk), err)
	}

	if _, err := svc.ActivateInviteCode(ctx, res.InviteCode, cl.ID); err != nil {
		t.Fatalf("activate invite failed: %v", err)
	}
	if _, err := svc.ActivateInviteCode(ctx, res.InviteCode, cl.ID); !errors.Is(err, domain.ErrMembershipAlreadyExists) {
		t.Fatalf("expected ErrMembershipAlreadyExists on duplicate join, got %v", err)
	}

	listWD, err := svc.ListRetailPointsByEmployeeAndWeekday(ctx, emp.ID, domain.WeekdayMonday, true)
	if err != nil || len(listWD) != 3 {
		t.Fatalf("expected 3 rps by weekday, got %d err=%v", len(listWD), err)
	}

	if err := svc.LeaveRetailPointByClient(ctx, cl.ID); err != nil {
		t.Fatalf("leave retail point failed: %v", err)
	}
	members, _ := svc.ListMembersByClient(ctx, cl.ID)
	if len(members) != 0 {
		t.Fatalf("expected 0 members after leave, got %d", len(members))
	}
	_ = time.Now()
}
