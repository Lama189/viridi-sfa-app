//go:build integration

package postgres

import (
	"context"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/shopspring/decimal"
)

func TestIntegrationNotificationOnceAndProductName(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()
	emp := domain.NewEmployee("+998901000051", "hash", "Agent", domain.EmployeeRoleAgent)
	n := domain.NewNotification(emp.ID, "Title", "Body", "test", nil)
	cat := domain.NewCategory("Water")
	product := domain.NewProduct(cat.ID, "Water 1L", decimal.NewFromInt(1), nil, nil, decimal.Zero, decimal.Zero, 1)

	mustDo(t, mgr, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		for _, want := range []bool{true, false} {
			created, err := u.Notifications().AddOnce(ctx, n)
			if err != nil {
				return err
			}
			if created != want {
				t.Errorf("created=%v, want %v", created, want)
			}
		}
		if count, err := u.Notifications().CountUnreadByEmployee(ctx, emp.ID); err != nil || count != 1 {
			t.Errorf("expected 1 notification, got %d err=%v", count, err)
		}

		if err := u.Categories().Add(ctx, cat); err != nil {
			return err
		}
		if err := u.Products().Add(ctx, product); err != nil {
			return err
		}
		for name, want := range map[string]bool{"Water 1L": true, "Juice": false} {
			if exists, err := u.Products().ExistsByName(ctx, name); err != nil || exists != want {
				t.Errorf("%s: exists=%v err=%v", name, exists, err)
			}
		}
		return nil
	})
}
