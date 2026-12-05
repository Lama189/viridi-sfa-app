package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	TiyinPerSum          int64 = 100
	PaymeTimeoutMs       int64 = 12 * 60 * 60 * 1000 // 12 hours
	PaymeStateCreated          = 1
	PaymeStatePerformed        = 2
	PaymeStateCancelled        = -1
	PaymeStateCancelPaid       = -2

	ClickStatePrepared  = 1
	ClickStatePaid      = 2
	ClickStateCancelled = -1
)

// Payme JSON-RPC error codes
const (
	PaymeErrWrongMethodType = -32300
	PaymeErrParseError      = -32700
	PaymeErrBadRequest      = -32600
	PaymeErrNoSuchMethod    = -32601
	PaymeErrNoAccess        = -32504
	PaymeErrSystemError     = -32400
	PaymeErrWrongAmount     = -31001
	PaymeErrNotFound        = -31003
	PaymeErrCannotCancel    = -31007
	PaymeErrCannotPerform   = -31008
	PaymeErrOrderNotFound   = -31050
	PaymeErrOrderPaid       = -31051
	PaymeErrOrderClosed     = -31052
	PaymeErrOrderBusy       = -31053
	PaymeErrReceiptNotFound = -32001
)

// Click Shop API error codes
const (
	ClickSuccess          = 0
	ClickErrSignFailed    = -1
	ClickErrWrongAmount   = -2
	ClickErrNoAction      = -3
	ClickErrAlreadyPaid   = -4
	ClickErrNoOrder       = -5
	ClickErrNoTransaction = -6
	ClickErrUpdateFailed  = -7
	ClickErrBadRequest    = -8
	ClickErrCancelled     = -9
)

type PaymeError struct {
	Code int
	Data string
}

func (e *PaymeError) Error() string {
	return fmt.Sprintf("payme error %d (%s)", e.Code, e.Data)
}

type ClickError struct {
	Code int
}

func (e *ClickError) Error() string {
	return fmt.Sprintf("click error %d", e.Code)
}

type PaymentTransaction struct {
	ID            uuid.UUID       `json:"id"`
	OrderID       uuid.UUID       `json:"order_id"`
	Provider      PaymentProvider `json:"provider"`
	ExternalID    string          `json:"external_id"`
	PaydocID      *int64          `json:"paydoc_id,omitempty"`
	AmountTiyin   int64           `json:"amount_tiyin"`
	State         int             `json:"state"`
	CreateTimeMs  int64           `json:"create_time_ms"`
	PerformTimeMs int64           `json:"perform_time_ms"`
	CancelTimeMs  int64           `json:"cancel_time_ms"`
	CancelReason  *int            `json:"cancel_reason,omitempty"`
	FiscalData    map[string]any  `json:"fiscal_data,omitempty"`
	RawAccount    map[string]any  `json:"raw_account,omitempty"`
	Note          *string         `json:"note,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func NewPaymentTransaction(
	orderID uuid.UUID,
	provider PaymentProvider,
	externalID string,
	amountTiyin int64,
	state int,
	createTimeMs int64,
) *PaymentTransaction {
	now := time.Now().UTC()
	return &PaymentTransaction{
		ID:           uuid.New(),
		OrderID:      orderID,
		Provider:     provider,
		ExternalID:   externalID,
		AmountTiyin:  amountTiyin,
		State:        state,
		CreateTimeMs: createTimeMs,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func (t *PaymentTransaction) IsPaymeExpired(nowMs int64) bool {
	return t.Provider == PaymentProviderPayme &&
		t.State == PaymeStateCreated &&
		nowMs-t.CreateTimeMs > PaymeTimeoutMs
}

func (t *PaymentTransaction) MarkPaymePerformed(nowMs int64) {
	t.State = PaymeStatePerformed
	t.PerformTimeMs = nowMs
	t.UpdatedAt = time.Now().UTC()
}

func (t *PaymentTransaction) MarkPaymeCancelled(reason int, nowMs int64) {
	if t.State == PaymeStateCreated {
		t.State = PaymeStateCancelled
	} else {
		t.State = PaymeStateCancelPaid
	}
	t.CancelReason = &reason
	t.CancelTimeMs = nowMs
	t.UpdatedAt = time.Now().UTC()
}

type PaymeKey struct {
	ID             int       `json:"id"`
	KeyValue       string    `json:"-"`
	EnvFingerprint string    `json:"-"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func SumToTiyin(amount decimal.Decimal) int64 {
	return amount.Mul(decimal.NewFromInt(TiyinPerSum)).Round(0).IntPart()
}
