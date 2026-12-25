//go:build integration

package postgres

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/shopspring/decimal"
)

// An agent opens the debtors list, pays one debt partially and closes another one.
func TestIntegrationDebtorsWithDebts(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	emp := domain.NewEmployee("+998901000040", "hash", "Agent", domain.EmployeeRoleAgent)
	big, _ := domain.NewRetailPoint("Big", "Tashkent", domain.ClientTypeB)
	small, _ := domain.NewRetailPoint("Small", "Samarkand", domain.ClientTypeB)
	clean, _ := domain.NewRetailPoint("Clean", "Bukhara", domain.ClientTypeB)
	bigFirst, bigSecond, smallVisit := domain.NewVisit(emp.ID, big.ID), domain.NewVisit(emp.ID, big.ID), domain.NewVisit(emp.ID, small.ID)
	comment := "for water"
	debt1, _ := domain.NewVisitDebt(bigFirst.ID, decimal.NewFromInt(300), &comment)
	debt2, _ := domain.NewVisitDebt(bigSecond.ID, decimal.NewFromInt(200), nil)
	debt3, _ := domain.NewVisitDebt(smallVisit.ID, decimal.NewFromInt(100), nil)

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		if err := u.RetailPoints().AddMany(ctx, []*domain.RetailPoint{big, small, clean}); err != nil {
			return err
		}
		if err := u.RetailPointAssignments().Add(ctx, domain.NewRetailPointAssignment(big.ID, &emp.ID)); err != nil {
			return err
		}
		for _, v := range []*domain.Visit{bigFirst, bigSecond, smallVisit} {
			if err := u.Visits().Add(ctx, v); err != nil {
				return err
			}
		}
		for _, d := range []*domain.VisitDebt{debt1, debt2, debt3} {
			if err := u.VisitDebts().Add(ctx, d); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert data: %v", err)
	}

	retailSvc := retail.NewService(mgr, nil, logger)
	visitsSvc := visits.NewService(mgr, nil, nil, 1, logger)

	all, err := retailSvc.ListDebtors(ctx, nil, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].RetailPoint.ID != big.ID || all[1].RetailPoint.ID != small.ID {
		t.Fatalf("unexpected debtors: %+v", all)
	}
	if len(all[0].Debts) != 2 || all[0].DebtsCount != 2 {
		t.Fatalf("expected 2 debts of the first point, got %+v", all[0])
	}
	if len(all[1].Debts) != 1 || all[1].Debts[0].ID != debt3.ID || all[1].Debts[0].VisitID != smallVisit.ID {
		t.Fatalf("unexpected debts of the second point: %+v", all[1].Debts)
	}

	newAmount := decimal.NewFromInt(50)
	if _, err := visitsSvc.UpdateVisitDebt(ctx, debt1.ID, &newAmount, nil); err != nil {
		t.Fatal(err)
	}
	if err := visitsSvc.DeleteVisitDebt(ctx, debt2.ID); err != nil {
		t.Fatal(err)
	}

	own, err := retailSvc.ListDebtors(ctx, &emp.ID, 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 1 || !own[0].TotalDebt.Equal(newAmount) || len(own[0].Debts) != 1 {
		t.Fatalf("unexpected agent debtors: %+v", own)
	}
	got := own[0].Debts[0]
	if got.ID != debt1.ID || !got.Amount.Equal(newAmount) || got.Comment == nil || *got.Comment != comment {
		t.Fatalf("unexpected debt after partial payment: %+v", got)
	}
}
