//go:build integration

package postgres

import (
	"context"
	"io"
	"log/slog"
	"slices"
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
	contact, phone := "Contact", "+998901112233"
	lat, lon := decimal.NewFromFloat(41.3), decimal.NewFromFloat(69.2)
	big.ContactPerson, big.PhoneNumber, big.Latitude, big.Longitude = &contact, &phone, &lat, &lon
	closed, _ := domain.NewRetailPoint("Closed", "Nukus", domain.ClientTypeB)
	closed.IsActive = false
	clean, _ := domain.NewRetailPoint("Clean", "Bukhara", domain.ClientTypeB)
	bigFirst, bigSecond, smallVisit := domain.NewVisit(emp.ID, big.ID), domain.NewVisit(emp.ID, big.ID), domain.NewVisit(emp.ID, small.ID)
	closedVisit := domain.NewVisit(emp.ID, closed.ID)
	comment := "for water"
	debt1, _ := domain.NewVisitDebt(bigFirst.ID, decimal.NewFromInt(300), &comment)
	debt2, _ := domain.NewVisitDebt(bigSecond.ID, decimal.NewFromInt(200), nil)
	closedDebt, _ := domain.NewVisitDebt(closedVisit.ID, decimal.NewFromInt(900), nil)
	debt3, _ := domain.NewVisitDebt(smallVisit.ID, decimal.NewFromInt(100), nil)

	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		if err := u.RetailPoints().AddMany(ctx, []*domain.RetailPoint{big, small, clean, closed}); err != nil {
			return err
		}
		if err := u.RetailPointAssignments().Add(ctx, domain.NewRetailPointAssignment(big.ID, &emp.ID)); err != nil {
			return err
		}
		for _, v := range []*domain.Visit{bigFirst, bigSecond, smallVisit, closedVisit} {
			if err := u.Visits().Add(ctx, v); err != nil {
				return err
			}
		}
		for _, d := range []*domain.VisitDebt{debt1, debt2, debt3, closedDebt} {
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
	point := all[0].RetailPoint
	if point.ContactPerson == nil || *point.ContactPerson != contact || point.PhoneNumber == nil || *point.PhoneNumber != phone ||
		point.Latitude == nil || !point.Latitude.Equal(lat) || point.Longitude == nil || !point.Longitude.Equal(lon) {
		t.Fatalf("contacts are missing: %+v", point)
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

// The app loads debtors page by page, so points with equal debts need a fixed order.
func TestIntegrationDebtorsPagesWithEqualDebts(t *testing.T) {
	_, mgr := setupIntegrationDB(t)
	ctx := context.Background()

	emp := domain.NewEmployee("+998901000041", "hash", "Agent", domain.EmployeeRoleAgent)
	err := mgr.Do(ctx, func(u uow.UnitOfWork) error {
		if err := u.Employees().Add(ctx, emp); err != nil {
			return err
		}
		for _, name := range []string{"A", "B", "C", "D", "E"} {
			rp, err := domain.NewRetailPoint(name, "Tashkent", domain.ClientTypeB)
			if err != nil {
				return err
			}
			visit := domain.NewVisit(emp.ID, rp.ID)
			debt, err := domain.NewVisitDebt(visit.ID, decimal.NewFromInt(100), nil)
			if err != nil {
				return err
			}
			if err := u.RetailPoints().Add(ctx, rp); err != nil {
				return err
			}
			if err := u.Visits().Add(ctx, visit); err != nil {
				return err
			}
			if err := u.VisitDebts().Add(ctx, debt); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("insert data: %v", err)
	}

	svc := retail.NewService(mgr, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var ids []string
	for offset := 0; offset < 6; offset += 2 {
		page, err := svc.ListDebtors(ctx, nil, 2, offset)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range page {
			ids = append(ids, d.RetailPoint.ID.String())
		}
	}
	if len(ids) != 5 || !slices.IsSorted(ids) {
		t.Fatalf("expected 5 points ordered by id, got %v", ids)
	}
}
