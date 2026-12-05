package domain_test

import (
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestPaymentTransactionAndTiyin(t *testing.T) {
	amt := decimal.RequireFromString("26900.50")
	if got := domain.SumToTiyin(amt); got != 2690050 {
		t.Fatalf("expected 2690050 tiyin, got %d", got)
	}

	tx := domain.NewPaymentTransaction(uuid.New(), domain.PaymentProviderPayme, "pm_1", 2690050, domain.PaymeStateCreated, 1000)
	if tx.IsPaymeExpired(1000 + domain.PaymeTimeoutMs) {
		t.Fatal("expected tx not expired at boundary")
	}
	if !tx.IsPaymeExpired(1000 + domain.PaymeTimeoutMs + 1) {
		t.Fatal("expected tx expired after timeout")
	}

	tx.MarkPaymePerformed(2000)
	if tx.State != domain.PaymeStatePerformed || tx.PerformTimeMs != 2000 {
		t.Fatalf("unexpected state after perform: %+v", tx)
	}

	tx.MarkPaymeCancelled(5, 3000)
	if tx.State != domain.PaymeStateCancelPaid || tx.CancelTimeMs != 3000 || tx.CancelReason == nil || *tx.CancelReason != 5 {
		t.Fatalf("unexpected state after cancel: %+v", tx)
	}
}
