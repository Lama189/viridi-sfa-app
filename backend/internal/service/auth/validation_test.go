package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

func TestRegisterClientRequiresInviteCode(t *testing.T) {
	svc, u, cache, sec := newTestAuthService()
	ctx := context.Background()
	active, closed := u.addRetailPoint(true), u.addRetailPoint(false)
	for code, point := range map[string]uuid.UUID{"GOOD": active, "CLOSED": closed} {
		hash := sec.HashInviteCode(code)
		u.invites.byHash[hash] = domain.NewClientInviteCode(point, code, hash, uuid.New(), nil, time.Now().UTC())
	}

	tgID := int64(42)
	for _, tc := range []struct {
		code string
		want error
	}{
		{"", domain.ErrValidation},
		{"WRONG", domain.ErrInvalidInviteCode},
		{"CLOSED", domain.ErrRetailPointInactive},
	} {
		dto := RegisterClientDTO{InviteCode: tc.code, Phone: "+998901112233", FullName: "Buyer"}
		if _, err := svc.RegisterClient(ctx, dto); !errors.Is(err, tc.want) {
			t.Errorf("code %q: expected %v, got %v", tc.code, tc.want, err)
		}
		if len(u.members.items) != 0 {
			t.Fatalf("code %q: client must not join a point", tc.code)
		}
		u.clients.byID, u.clients.byPhone = map[uuid.UUID]*domain.Client{}, map[string]*domain.Client{}
	}

	dto := RegisterClientDTO{InviteCode: " GOOD ", Phone: "+998901112233", FullName: " Buyer ", TelegramChatID: &tgID}
	res, err := svc.RegisterClient(ctx, dto)
	if err != nil {
		t.Fatal(err)
	}
	if res.Client.FullName != "Buyer" || cache.refresh[res.Client.ID] != res.Tokens.RefreshToken {
		t.Fatalf("unexpected result %+v", res)
	}
	if len(u.members.items) != 1 || u.members.items[0].RetailPointID != active {
		t.Fatalf("client must join the point of the code, got %+v", u.members.items)
	}

	// An existing phone or Telegram account must not give access to that account.
	if _, err := svc.RegisterClient(ctx, dto); !errors.Is(err, domain.ErrUserAlreadyExists) {
		t.Fatalf("expected ErrUserAlreadyExists, got %v", err)
	}
	dto.Phone = "+998901112244"
	if _, err := svc.RegisterClient(ctx, dto); !errors.Is(err, domain.ErrUserAlreadyExists) {
		t.Fatalf("expected ErrUserAlreadyExists for a linked telegram, got %v", err)
	}
}

func TestEmployeeValidation(t *testing.T) {
	valid := CreateEmployeeDTO{Phone: " +998901234567 ", Password: "secret", FullName: " Name "}
	if err := valid.normalize(); err != nil {
		t.Fatal(err)
	}
	if valid.Phone != "+998901234567" || valid.FullName != "Name" || valid.Role != domain.EmployeeRoleAgent {
		t.Fatalf("unexpected normalized value %+v", valid)
	}

	for name, change := range map[string]func(*CreateEmployeeDTO){
		"empty phone":         func(d *CreateEmployeeDTO) { d.Phone = " " },
		"long phone":          func(d *CreateEmployeeDTO) { d.Phone = strings.Repeat("1", 21) },
		"empty name":          func(d *CreateEmployeeDTO) { d.FullName = "" },
		"short password":      func(d *CreateEmployeeDTO) { d.Password = "12345" },
		"password over limit": func(d *CreateEmployeeDTO) { d.Password = strings.Repeat("п", 40) },
		"unknown role":        func(d *CreateEmployeeDTO) { d.Role = "boss" },
	} {
		dto := valid
		change(&dto)
		if err := dto.normalize(); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("%s: expected ErrValidation, got %v", name, err)
		}
	}

	role, short := domain.EmployeeRole("boss"), "123"
	for _, dto := range []UpdateEmployeeDTO{{Role: &role}, {Password: &short}} {
		if err := dto.normalize(); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("update: expected ErrValidation, got %v", err)
		}
	}
	if err := (&UpdateEmployeeDTO{}).normalize(); err != nil {
		t.Fatalf("empty update must be valid, got %v", err)
	}
}

func TestUpdateClientRejectsTakenPhone(t *testing.T) {
	svc, u, _, _ := newTestAuthService()
	ctx := context.Background()
	first := domain.NewClient("+998900000001", "First", nil, nil)
	second := domain.NewClient("+998900000002", "Second", nil, nil)
	_ = u.clients.Add(ctx, first)
	_ = u.clients.Add(ctx, second)
	if _, err := svc.UpdateClient(ctx, second.ID, UpdateClientDTO{Phone: &first.Phone}); !errors.Is(err, domain.ErrUserAlreadyExists) {
		t.Fatalf("expected ErrUserAlreadyExists, got %v", err)
	}
}
