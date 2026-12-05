package redis

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) (*miniredis.Miniredis, *goredis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	cli := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = cli.Close() })
	return mr, cli
}

func TestRateLimiterSlidingWindow(t *testing.T) {
	_, cli := newTestRedis(t)
	rl := NewRateLimiter(cli, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	// Within limit (3 requests allowed)
	for i := range 3 {
		allowed, err := rl.Allow(ctx, "ip:1.2.3.4:/login", 3, 60)
		if err != nil {
			t.Fatalf("req %d unexpected err: %v", i, err)
		}
		if !allowed {
			t.Fatalf("req %d expected allowed", i)
		}
	}

	// 4th request exceeds limit
	allowed, err := rl.Allow(ctx, "ip:1.2.3.4:/login", 3, 60)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if allowed {
		t.Fatal("expected 4th request to be rate-limited")
	}

	// Different key is independent
	allowedOther, err := rl.Allow(ctx, "ip:5.6.7.8:/login", 3, 60)
	if err != nil || !allowedOther {
		t.Fatalf("expected other key allowed, got allowed=%v err=%v", allowedOther, err)
	}

	// Nil limiter fails open
	var nilRL *RateLimiter
	ok, err := nilRL.Allow(ctx, "k", 1, 60)
	if err != nil || !ok {
		t.Fatalf("expected nil limiter to allow, got ok=%v err=%v", ok, err)
	}
}

func TestAuthCacheEmployeeClientAndRefreshTokens(t *testing.T) {
	mr, cli := newTestRedis(t)
	cache := NewAuthCache(cli, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	// Employee cache
	emp := &domain.AuthenticatedEmployee{
		ID:       uuid.New(),
		Phone:    "+998901234567",
		FullName: "Agent",
		Role:     domain.EmployeeRoleAgent,
		IsActive: true,
	}
	if got, err := cache.GetEmployee(ctx, emp.ID); err != nil || got != nil {
		t.Fatalf("expected cache miss, got %+v err=%v", got, err)
	}
	if err := cache.SetEmployee(ctx, emp, 15*time.Minute); err != nil {
		t.Fatalf("set employee failed: %v", err)
	}
	gotEmp, err := cache.GetEmployee(ctx, emp.ID)
	if err != nil || gotEmp == nil || gotEmp.Phone != emp.Phone {
		t.Fatalf("expected cached employee, got %+v err=%v", gotEmp, err)
	}
	if err := cache.DeleteEmployee(ctx, emp.ID); err != nil {
		t.Fatalf("delete employee failed: %v", err)
	}
	if got, _ := cache.GetEmployee(ctx, emp.ID); got != nil {
		t.Fatalf("expected nil after delete, got %+v", got)
	}

	// Corrupted employee JSON is dropped automatically
	_ = mr.Set("employee:"+emp.ID.String(), "{bad-json")
	if got, err := cache.GetEmployee(ctx, emp.ID); err != nil || got != nil {
		t.Fatalf("expected corrupted entry dropped, got %+v err=%v", got, err)
	}
	if mr.Exists("employee:" + emp.ID.String()) {
		t.Fatal("expected corrupted key deleted")
	}

	// Client cache
	tg := int64(12345)
	cl := &domain.AuthenticatedClient{
		ID:             uuid.New(),
		Phone:          "+998909998877",
		FullName:       "Client",
		IsActive:       true,
		TelegramChatID: &tg,
	}
	if err := cache.SetClient(ctx, cl, 15*time.Minute); err != nil {
		t.Fatalf("set client failed: %v", err)
	}
	gotCl, err := cache.GetClient(ctx, cl.ID)
	if err != nil || gotCl == nil || *gotCl.TelegramChatID != tg {
		t.Fatalf("expected cached client, got %+v err=%v", gotCl, err)
	}
	_ = mr.Set("user:"+cl.ID.String(), "not-json")
	if got, _ := cache.GetClient(ctx, cl.ID); got != nil {
		t.Fatalf("expected corrupted client entry dropped, got %+v", got)
	}
	_ = cache.DeleteClient(ctx, cl.ID)

	// Refresh token store
	uid := uuid.New()
	if err := cache.SetRefreshToken(ctx, uid, "ref-tok-1", time.Hour); err != nil {
		t.Fatalf("set refresh token failed: %v", err)
	}
	if tok, err := cache.GetRefreshToken(ctx, uid); err != nil || tok != "ref-tok-1" {
		t.Fatalf("expected ref-tok-1, got %q err=%v", tok, err)
	}
	if err := cache.DeleteRefreshToken(ctx, uid); err != nil {
		t.Fatalf("delete refresh token failed: %v", err)
	}
	if tok, _ := cache.GetRefreshToken(ctx, uid); tok != "" {
		t.Fatalf("expected empty after delete, got %q", tok)
	}
}
