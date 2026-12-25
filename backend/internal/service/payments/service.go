package payments

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Service struct {
	uowManager  uow.Manager
	paymeCfg    config.PaymeConfig
	clickCfg    config.ClickConfig
	fiscalCfg   config.FiscalConfig
	clickFiscal *payments.ClickFiscalClient
	logger      *slog.Logger
}

func NewService(
	uowManager uow.Manager,
	paymeCfg config.PaymeConfig,
	clickCfg config.ClickConfig,
	fiscalCfg config.FiscalConfig,
	clickFiscal *payments.ClickFiscalClient,
	logger *slog.Logger,
) *Service {
	return &Service{
		uowManager:  uowManager,
		paymeCfg:    paymeCfg,
		clickCfg:    clickCfg,
		fiscalCfg:   fiscalCfg,
		clickFiscal: clickFiscal,
		logger:      logger,
	}
}

// --- Checkout Links ---

func (s *Service) GenerateCheckoutLink(ctx context.Context, req CheckoutRequestDTO) (*CheckoutResponseDTO, error) {
	var order *domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		o, err := u.Orders().GetByID(ctx, req.OrderID)
		if err != nil {
			return err
		}
		if o == nil {
			return domain.ErrOrderNotFound
		}
		if req.ClientID != nil && o.CreatedByID != *req.ClientID {
			exists, err := u.RetailPointMembers().Exists(ctx, o.RetailPointID, *req.ClientID)
			if err != nil {
				return err
			}
			if !exists {
				return domain.ErrForbidden
			}
		}
		order = o
		return nil
	})
	if err != nil {
		return nil, err
	}

	if !order.PaymentMethod.IsOnline() && order.PaymentMethod != "" {
		return nil, fmt.Errorf("%w: order payment_method is '%s', online checkout not allowed", domain.ErrValidation, order.PaymentMethod)
	}
	if order.PaymentStatus == domain.PaymentStatusPaid {
		return nil, fmt.Errorf("%w: order is already paid", domain.ErrInvalidOrderState)
	}
	if order.Status == domain.OrderStatusCancelled {
		return nil, fmt.Errorf("%w: cannot pay for cancelled order", domain.ErrInvalidOrderState)
	}

	var checkoutURL string
	switch req.Provider {
	case domain.PaymentProviderPayme:
		if s.paymeCfg.MerchantID == "" || s.paymeCfg.Key == "" {
			return nil, fmt.Errorf("%w: payme is not configured", domain.ErrValidation)
		}
		lang := req.Locale
		if lang != "ru" && lang != "uz" && lang != "en" {
			lang = "uz"
		}
		accField := s.paymeCfg.AccountField
		if accField == "" {
			accField = "order_id"
		}
		amountTiyin := domain.SumToTiyin(order.TotalAmount)
		parts := []string{
			fmt.Sprintf("m=%s", s.paymeCfg.MerchantID),
			fmt.Sprintf("ac.%s=%s", accField, order.ID.String()),
			fmt.Sprintf("a=%d", amountTiyin),
			fmt.Sprintf("l=%s", lang),
		}
		if s.paymeCfg.ReturnURL != "" {
			parts = append(parts, fmt.Sprintf("c=%s", s.paymeCfg.ReturnURL))
		}
		encoded := base64.StdEncoding.EncodeToString([]byte(strings.Join(parts, ";")))
		checkoutURL = fmt.Sprintf("%s/%s", strings.TrimRight(s.paymeCfg.CheckoutURL, "/"), encoded)

	case domain.PaymentProviderClick:
		if s.clickCfg.ServiceID == "" || s.clickCfg.MerchantID == "" || s.clickCfg.SecretKey == "" {
			return nil, fmt.Errorf("%w: click is not configured", domain.ErrValidation)
		}
		q := url.Values{}
		q.Set("service_id", s.clickCfg.ServiceID)
		q.Set("merchant_id", s.clickCfg.MerchantID)
		q.Set("amount", order.TotalAmount.StringFixed(2))
		q.Set("transaction_param", order.ID.String())
		if s.clickCfg.ReturnURL != "" {
			q.Set("return_url", s.clickCfg.ReturnURL)
		}
		checkoutURL = fmt.Sprintf("%s?%s", s.clickCfg.PayURL, q.Encode())

	default:
		return nil, fmt.Errorf("%w: unsupported payment provider '%s'", domain.ErrValidation, req.Provider)
	}

	return &CheckoutResponseDTO{
		OrderID:     order.ID,
		Provider:    req.Provider,
		CheckoutURL: checkoutURL,
	}, nil
}

// --- Payme Merchant API (JSON-RPC 2.0) ---

func (s *Service) VerifyPaymeAuth(ctx context.Context, authHeader string) bool {
	if !strings.HasPrefix(authHeader, "Basic ") {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(authHeader[6:]))
	if err != nil {
		return false
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 || parts[0] != "Paycom" {
		return false
	}
	providedKey := parts[1]

	expectedKey := s.paymeCfg.Key
	_ = s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		k, err := u.Payments().GetPaymeKey(ctx)
		if err != nil || k == nil {
			return err
		}
		if hmac.Equal([]byte(k.EnvFingerprint), []byte(sha256Hex(s.paymeCfg.Key))) {
			expectedKey = k.KeyValue
		}
		return nil
	})

	if expectedKey == "" {
		return false
	}
	return hmac.Equal([]byte(providedKey), []byte(expectedKey))
}

func (s *Service) HandlePaymeRPC(ctx context.Context, req PaymeRPCRequest) PaymeRPCResponse {
	var res any
	var err error

	switch req.Method {
	case "CheckPerformTransaction":
		res, err = s.paymeCheckPerform(ctx, req.Params)
	case "CreateTransaction":
		res, err = s.paymeCreate(ctx, req.Params)
	case "PerformTransaction":
		res, err = s.paymePerform(ctx, req.Params)
	case "CancelTransaction":
		res, err = s.paymeCancel(ctx, req.Params)
	case "CheckTransaction":
		res, err = s.paymeCheck(ctx, req.Params)
	case "GetStatement":
		res, err = s.paymeGetStatement(ctx, req.Params)
	case "SetFiscalData":
		res, err = s.paymeSetFiscalData(ctx, req.Params)
	case "ChangePassword":
		res, err = s.paymeChangePassword(ctx, req.Params)
	default:
		err = &domain.PaymeError{Code: domain.PaymeErrNoSuchMethod}
	}

	if err != nil {
		pErr, ok := err.(*domain.PaymeError)
		if !ok {
			s.logger.Error("unexpected payme error", slog.String("method", req.Method), slog.Any("error", err))
			pErr = &domain.PaymeError{Code: domain.PaymeErrSystemError}
		}
		return PaymeRPCResponse{
			ID: req.ID,
			Error: &PaymeRPCError{
				Code:    pErr.Code,
				Message: paymeErrorMessage(pErr.Code),
				Data:    pErr.Data,
			},
		}
	}

	return PaymeRPCResponse{
		ID:     req.ID,
		Result: res,
	}
}

func (s *Service) paymeCheckPerform(ctx context.Context, params map[string]any) (map[string]any, error) {
	amount, err := parsePaymeAmount(params)
	if err != nil {
		return nil, err
	}
	orderID, err := s.parsePaymeOrderID(params)
	if err != nil {
		return nil, err
	}

	var detail map[string]any
	err = s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		o, err := u.Orders().GetByIDHydrated(ctx, orderID)
		if err != nil {
			return err
		}
		if err := s.validatePayableOrder(o, amount, domain.PaymentProviderPayme); err != nil {
			return err
		}
		busy, err := u.Payments().HasActiveTransaction(ctx, o.ID, domain.PaymentProviderPayme, nowMs()-domain.PaymeTimeoutMs)
		if err != nil {
			return err
		}
		if busy {
			return &domain.PaymeError{Code: domain.PaymeErrOrderBusy, Data: s.accountField()}
		}

		ids := make([]uuid.UUID, 0, len(o.Items))
		for _, it := range o.Items {
			ids = append(ids, it.ProductID)
		}
		prods, err := u.Products().ListByIDs(ctx, ids)
		if err != nil {
			return err
		}
		prodMap := make(map[uuid.UUID]*domain.Product, len(prods))
		for _, p := range prods {
			prodMap[p.ID] = p
		}

		items := make([]map[string]any, 0, len(o.Items))
		for _, it := range o.Items {
			p := prodMap[it.ProductID]
			ikpu := s.fiscalCfg.DefaultIKPU
			pkg := s.fiscalCfg.PackageCode
			vat := s.fiscalCfg.VATPercent
			title := "Товар"
			if it.ProductName != nil && *it.ProductName != "" {
				title = *it.ProductName
			}
			if p != nil {
				if p.IKPU != nil && *p.IKPU != "" {
					ikpu = *p.IKPU
				}
				if p.PackageCode != nil && *p.PackageCode != "" {
					pkg = *p.PackageCode
				}
				if p.VATPercent > 0 {
					vat = p.VATPercent
				}
				if p.Name != "" {
					title = p.Name
				}
			}
			items = append(items, map[string]any{
				"title":        title,
				"price":        domain.SumToTiyin(it.PriceAtOrder),
				"count":        it.Quantity,
				"code":         ikpu,
				"package_code": pkg,
				"vat_percent":  vat,
			})
		}
		detail = map[string]any{"receipt_type": 0, "items": items}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"allow": true, "detail": detail}, nil
}

func (s *Service) paymeCreate(ctx context.Context, params map[string]any) (map[string]any, error) {
	paymeID, _ := params["id"].(string)
	if paymeID == "" {
		return nil, &domain.PaymeError{Code: domain.PaymeErrBadRequest}
	}
	amount, err := parsePaymeAmount(params)
	if err != nil {
		return nil, err
	}
	orderID, err := s.parsePaymeOrderID(params)
	if err != nil {
		return nil, err
	}

	var result map[string]any
	var expiredTxID *uuid.UUID

	err = s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		existing, err := u.Payments().GetByProviderExternalIDForUpdate(ctx, domain.PaymentProviderPayme, paymeID)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.IsPaymeExpired(nowMs()) {
				existing.MarkPaymeCancelled(4, nowMs())
				if err := u.Payments().Update(ctx, existing); err != nil {
					return err
				}
				expiredTxID = &existing.ID
				return nil
			}
			if existing.State != domain.PaymeStateCreated {
				return &domain.PaymeError{Code: domain.PaymeErrCannotPerform}
			}
			if existing.OrderID != orderID {
				return &domain.PaymeError{Code: domain.PaymeErrOrderNotFound, Data: s.accountField()}
			}
			if existing.AmountTiyin != amount {
				return &domain.PaymeError{Code: domain.PaymeErrWrongAmount}
			}
			result = map[string]any{
				"create_time": existing.CreateTimeMs,
				"transaction": existing.ID.String(),
				"state":       existing.State,
			}
			return nil
		}

		o, err := u.Orders().GetByIDForUpdate(ctx, orderID)
		if err != nil {
			return err
		}
		if err := s.validatePayableOrder(o, amount, domain.PaymentProviderPayme); err != nil {
			return err
		}
		busy, err := u.Payments().HasActiveTransaction(ctx, o.ID, domain.PaymentProviderPayme, nowMs()-domain.PaymeTimeoutMs)
		if err != nil {
			return err
		}
		if busy {
			return &domain.PaymeError{Code: domain.PaymeErrOrderBusy, Data: s.accountField()}
		}

		tx := domain.NewPaymentTransaction(o.ID, domain.PaymentProviderPayme, paymeID, amount, domain.PaymeStateCreated, nowMs())
		if acc, ok := params["account"].(map[string]any); ok {
			tx.RawAccount = acc
		}
		if err := u.Payments().Add(ctx, tx); err != nil {
			return &domain.PaymeError{Code: domain.PaymeErrCannotPerform}
		}
		result = map[string]any{
			"create_time": tx.CreateTimeMs,
			"transaction": tx.ID.String(),
			"state":       tx.State,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if expiredTxID != nil {
		return nil, &domain.PaymeError{Code: domain.PaymeErrCannotPerform}
	}
	return result, nil
}

func (s *Service) paymePerform(ctx context.Context, params map[string]any) (map[string]any, error) {
	paymeID, _ := params["id"].(string)
	if paymeID == "" {
		return nil, &domain.PaymeError{Code: domain.PaymeErrBadRequest}
	}

	var result map[string]any
	var expired bool

	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		tx, err := u.Payments().GetByProviderExternalIDForUpdate(ctx, domain.PaymentProviderPayme, paymeID)
		if err != nil {
			return err
		}
		if tx == nil {
			return &domain.PaymeError{Code: domain.PaymeErrNotFound}
		}
		if tx.IsPaymeExpired(nowMs()) {
			tx.MarkPaymeCancelled(4, nowMs())
			if err := u.Payments().Update(ctx, tx); err != nil {
				return err
			}
			expired = true
			return nil
		}
		if tx.State == domain.PaymeStatePerformed {
			result = map[string]any{
				"transaction":  tx.ID.String(),
				"perform_time": tx.PerformTimeMs,
				"state":        tx.State,
			}
			return nil
		}
		if tx.State != domain.PaymeStateCreated {
			return &domain.PaymeError{Code: domain.PaymeErrCannotPerform}
		}

		o, err := u.Orders().GetByIDForUpdate(ctx, tx.OrderID)
		if err != nil {
			return err
		}
		if o == nil || o.PaymentStatus == domain.PaymentStatusPaid || o.Status == domain.OrderStatusCancelled {
			return &domain.PaymeError{Code: domain.PaymeErrCannotPerform}
		}

		now := nowMs()
		tx.MarkPaymePerformed(now)
		if err := u.Payments().Update(ctx, tx); err != nil {
			return err
		}

		prov := domain.PaymentProviderPayme
		ref := "Payme " + tx.ExternalID
		o.MarkPaid(&prov, &ref, time.Now().UTC())
		if err := u.Orders().Update(ctx, o); err != nil {
			return err
		}

		outboxMsg := domain.NewOutboxMessage(
			string(domain.OrderEventPaid),
			domain.AggregateOrder,
			o.ID,
			map[string]any{
				"event_type":      string(domain.OrderEventPaid),
				"order_id":        o.ID.String(),
				"warehouse_id":    o.WarehouseID.String(),
				"created_by_id":   o.CreatedByID.String(),
				"retail_point_id": o.RetailPointID.String(),
				"provider":        "payme",
				"amount_tiyin":    tx.AmountTiyin,
			},
			time.Now().UTC(),
		)
		if err := u.Outbox().Add(ctx, outboxMsg); err != nil {
			return err
		}

		result = map[string]any{
			"transaction":  tx.ID.String(),
			"perform_time": tx.PerformTimeMs,
			"state":        tx.State,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if expired {
		return nil, &domain.PaymeError{Code: domain.PaymeErrCannotPerform}
	}
	return result, nil
}

func (s *Service) paymeCancel(ctx context.Context, params map[string]any) (map[string]any, error) {
	paymeID, _ := params["id"].(string)
	reasonFloat, ok := params["reason"].(float64)
	if paymeID == "" || !ok {
		return nil, &domain.PaymeError{Code: domain.PaymeErrBadRequest}
	}
	reason := int(reasonFloat)

	var result map[string]any
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		tx, err := u.Payments().GetByProviderExternalIDForUpdate(ctx, domain.PaymentProviderPayme, paymeID)
		if err != nil {
			return err
		}
		if tx == nil {
			return &domain.PaymeError{Code: domain.PaymeErrNotFound}
		}
		if tx.State == domain.PaymeStateCancelled || tx.State == domain.PaymeStateCancelPaid {
			result = map[string]any{
				"transaction": tx.ID.String(),
				"cancel_time": tx.CancelTimeMs,
				"state":       tx.State,
			}
			return nil
		}
		if tx.State == domain.PaymeStatePerformed {
			o, err := u.Orders().GetByIDForUpdate(ctx, tx.OrderID)
			if err != nil {
				return err
			}
			if o != nil && o.Status == domain.OrderStatusDelivered {
				return &domain.PaymeError{Code: domain.PaymeErrCannotCancel}
			}
			if o != nil {
				o.MarkRefunded()
				if err := u.Orders().Update(ctx, o); err != nil {
					return err
				}
			}
		}
		tx.MarkPaymeCancelled(reason, nowMs())
		if err := u.Payments().Update(ctx, tx); err != nil {
			return err
		}
		result = map[string]any{
			"transaction": tx.ID.String(),
			"cancel_time": tx.CancelTimeMs,
			"state":       tx.State,
		}
		return nil
	})
	return result, err
}

func (s *Service) paymeCheck(ctx context.Context, params map[string]any) (map[string]any, error) {
	paymeID, _ := params["id"].(string)
	if paymeID == "" {
		return nil, &domain.PaymeError{Code: domain.PaymeErrBadRequest}
	}
	var result map[string]any
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		tx, err := u.Payments().GetByProviderExternalID(ctx, domain.PaymentProviderPayme, paymeID)
		if err != nil {
			return err
		}
		if tx == nil {
			return &domain.PaymeError{Code: domain.PaymeErrNotFound}
		}
		var reason any
		if tx.CancelReason != nil {
			reason = *tx.CancelReason
		}
		result = map[string]any{
			"create_time":  tx.CreateTimeMs,
			"perform_time": tx.PerformTimeMs,
			"cancel_time":  tx.CancelTimeMs,
			"transaction":  tx.ID.String(),
			"state":        tx.State,
			"reason":       reason,
		}
		return nil
	})
	return result, err
}

func (s *Service) paymeGetStatement(ctx context.Context, params map[string]any) (map[string]any, error) {
	fromF, ok1 := params["from"].(float64)
	toF, ok2 := params["to"].(float64)
	if !ok1 || !ok2 {
		return nil, &domain.PaymeError{Code: domain.PaymeErrBadRequest}
	}
	var txs []map[string]any
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Payments().ListPaymeByPeriod(ctx, int64(fromF), int64(toF))
		if err != nil {
			return err
		}
		txs = make([]map[string]any, 0, len(list))
		for _, tx := range list {
			var reason any
			if tx.CancelReason != nil {
				reason = *tx.CancelReason
			}
			txs = append(txs, map[string]any{
				"id":           tx.ExternalID,
				"time":         tx.CreateTimeMs,
				"amount":       tx.AmountTiyin,
				"account":      tx.RawAccount,
				"create_time":  tx.CreateTimeMs,
				"perform_time": tx.PerformTimeMs,
				"cancel_time":  tx.CancelTimeMs,
				"transaction":  tx.ID.String(),
				"state":        tx.State,
				"reason":       reason,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"transactions": txs}, nil
}

func (s *Service) paymeSetFiscalData(ctx context.Context, params map[string]any) (map[string]any, error) {
	paymeID, _ := params["id"].(string)
	if paymeID == "" {
		return nil, &domain.PaymeError{Code: domain.PaymeErrBadRequest}
	}
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		tx, err := u.Payments().GetByProviderExternalID(ctx, domain.PaymentProviderPayme, paymeID)
		if err != nil {
			return err
		}
		if tx == nil {
			return &domain.PaymeError{Code: domain.PaymeErrReceiptNotFound}
		}
		return u.Payments().UpdateFiscalData(ctx, tx.ID, params)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true}, nil
}

func (s *Service) paymeChangePassword(ctx context.Context, params map[string]any) (map[string]any, error) {
	newPass, _ := params["password"].(string)
	if strings.TrimSpace(newPass) == "" {
		return nil, &domain.PaymeError{Code: domain.PaymeErrBadRequest}
	}
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		return u.Payments().UpsertPaymeKey(ctx, &domain.PaymeKey{
			ID:             1,
			KeyValue:       newPass,
			EnvFingerprint: sha256Hex(s.paymeCfg.Key),
			UpdatedAt:      time.Now().UTC(),
		})
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"success": true}, nil
}

func (s *Service) accountField() string {
	if s.paymeCfg.AccountField != "" {
		return s.paymeCfg.AccountField
	}
	return "order_id"
}

func (s *Service) parsePaymeOrderID(params map[string]any) (uuid.UUID, error) {
	acc, ok := params["account"].(map[string]any)
	if !ok {
		return uuid.Nil, &domain.PaymeError{Code: domain.PaymeErrOrderNotFound, Data: s.accountField()}
	}
	raw, _ := acc[s.accountField()].(string)
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, &domain.PaymeError{Code: domain.PaymeErrOrderNotFound, Data: s.accountField()}
	}
	return id, nil
}

func (s *Service) validatePayableOrder(o *domain.Order, amountTiyin int64, provider domain.PaymentProvider) error {
	if o == nil {
		return &domain.PaymeError{Code: domain.PaymeErrOrderNotFound, Data: s.accountField()}
	}
	if !o.PaymentMethod.IsOnline() {
		return &domain.PaymeError{Code: domain.PaymeErrCannotPerform, Data: s.accountField()}
	}
	if o.PaymentStatus == domain.PaymentStatusPaid {
		return &domain.PaymeError{Code: domain.PaymeErrOrderPaid, Data: s.accountField()}
	}
	if o.Status == domain.OrderStatusCancelled {
		return &domain.PaymeError{Code: domain.PaymeErrOrderClosed, Data: s.accountField()}
	}
	if domain.SumToTiyin(o.TotalAmount) != amountTiyin {
		return &domain.PaymeError{Code: domain.PaymeErrWrongAmount}
	}
	return nil
}

func parsePaymeAmount(params map[string]any) (int64, error) {
	f, ok := params["amount"].(float64)
	if !ok || f <= 0 || f != float64(int64(f)) {
		return 0, &domain.PaymeError{Code: domain.PaymeErrWrongAmount}
	}
	return int64(f), nil
}

// --- Click Shop API (Prepare & Complete) ---

func (s *Service) HandleClickPrepare(ctx context.Context, req ClickFormRequest) ClickResponse {
	if req.Action != "0" {
		return clickReply(req, domain.ClickErrNoAction, "", "")
	}
	if !s.VerifyClickSignature(req, false) {
		return clickReply(req, domain.ClickErrSignFailed, "", "")
	}
	if req.ServiceID != s.clickCfg.ServiceID {
		return clickReply(req, domain.ClickErrBadRequest, "", "")
	}

	amountTiyin, err := parseClickAmountTiyin(req.Amount)
	if err != nil {
		return clickReply(req, domain.ClickErrWrongAmount, "", "")
	}
	orderID, err := uuid.Parse(strings.TrimSpace(req.MerchantTransID))
	if err != nil {
		return clickReply(req, domain.ClickErrNoOrder, "", "")
	}
	paydocID, err := strconv.ParseInt(strings.TrimSpace(req.ClickPaydocID), 10, 64)
	if err != nil {
		return clickReply(req, domain.ClickErrBadRequest, "", "")
	}

	var prepareID string
	clickErr := domain.ClickSuccess

	err = s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		existing, err := u.Payments().GetByProviderExternalIDForUpdate(ctx, domain.PaymentProviderClick, req.ClickTransID)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.State == domain.ClickStatePaid {
				clickErr = domain.ClickErrAlreadyPaid
				return nil
			}
			if existing.State == domain.ClickStateCancelled {
				clickErr = domain.ClickErrCancelled
				return nil
			}
			if existing.OrderID != orderID {
				clickErr = domain.ClickErrNoOrder
				return nil
			}
			if existing.AmountTiyin != amountTiyin {
				clickErr = domain.ClickErrWrongAmount
				return nil
			}
			prepareID = existing.ID.String()
			return nil
		}

		o, err := u.Orders().GetByIDForUpdate(ctx, orderID)
		if err != nil {
			return err
		}
		if o == nil {
			clickErr = domain.ClickErrNoOrder
			return nil
		}
		if !o.PaymentMethod.IsOnline() || o.Status == domain.OrderStatusCancelled {
			clickErr = domain.ClickErrBadRequest
			return nil
		}
		if o.PaymentStatus == domain.PaymentStatusPaid {
			clickErr = domain.ClickErrAlreadyPaid
			return nil
		}
		if domain.SumToTiyin(o.TotalAmount) != amountTiyin {
			clickErr = domain.ClickErrWrongAmount
			return nil
		}

		tx := domain.NewPaymentTransaction(o.ID, domain.PaymentProviderClick, req.ClickTransID, amountTiyin, domain.ClickStatePrepared, nowMs())
		tx.PaydocID = &paydocID
		if err := u.Payments().Add(ctx, tx); err != nil {
			return err
		}
		prepareID = tx.ID.String()
		return nil
	})
	if err != nil {
		s.logger.Error("click prepare failed", slog.Any("error", err))
		return clickReply(req, domain.ClickErrUpdateFailed, "", "")
	}
	return clickReply(req, clickErr, prepareID, "")
}

func (s *Service) HandleClickComplete(ctx context.Context, req ClickFormRequest) ClickResponse {
	if req.Action != "1" {
		return clickReply(req, domain.ClickErrNoAction, "", "")
	}
	if !s.VerifyClickSignature(req, true) {
		return clickReply(req, domain.ClickErrSignFailed, "", "")
	}
	if req.ServiceID != s.clickCfg.ServiceID {
		return clickReply(req, domain.ClickErrBadRequest, "", "")
	}

	amountTiyin, err := parseClickAmountTiyin(req.Amount)
	if err != nil {
		return clickReply(req, domain.ClickErrWrongAmount, "", "")
	}
	clickErrCode, err := strconv.Atoi(strings.TrimSpace(req.Error))
	if err != nil {
		return clickReply(req, domain.ClickErrBadRequest, "", "")
	}

	var confirmID string
	respErr := domain.ClickSuccess

	err = s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		tx, err := u.Payments().GetByProviderExternalIDForUpdate(ctx, domain.PaymentProviderClick, req.ClickTransID)
		if err != nil {
			return err
		}
		if tx == nil || tx.ID.String() != strings.TrimSpace(req.MerchantPrepareID) {
			respErr = domain.ClickErrNoTransaction
			return nil
		}
		if tx.AmountTiyin != amountTiyin {
			respErr = domain.ClickErrWrongAmount
			return nil
		}
		if tx.State == domain.ClickStatePaid {
			respErr = domain.ClickErrAlreadyPaid
			return nil
		}
		if tx.State == domain.ClickStateCancelled {
			respErr = domain.ClickErrCancelled
			return nil
		}

		if clickErrCode < 0 {
			tx.State = domain.ClickStateCancelled
			tx.CancelTimeMs = nowMs()
			note := strings.TrimSpace(req.ErrorNote)
			if note == "" {
				note = req.Error
			}
			tx.Note = &note
			tx.UpdatedAt = time.Now().UTC()
			if err := u.Payments().Update(ctx, tx); err != nil {
				return err
			}
			respErr = domain.ClickErrCancelled
			return nil
		}

		o, err := u.Orders().GetByIDForUpdate(ctx, tx.OrderID)
		if err != nil {
			return err
		}
		if o == nil {
			respErr = domain.ClickErrNoOrder
			return nil
		}
		if !o.PaymentMethod.IsOnline() || o.Status == domain.OrderStatusCancelled {
			tx.State = domain.ClickStateCancelled
			tx.CancelTimeMs = nowMs()
			tx.UpdatedAt = time.Now().UTC()
			if err := u.Payments().Update(ctx, tx); err != nil {
				return err
			}
			respErr = domain.ClickErrBadRequest
			return nil
		}

		tx.State = domain.ClickStatePaid
		tx.PerformTimeMs = nowMs()
		tx.UpdatedAt = time.Now().UTC()
		if err := u.Payments().Update(ctx, tx); err != nil {
			return err
		}
		confirmID = tx.ID.String()

		if o.PaymentStatus != domain.PaymentStatusPaid {
			prov := domain.PaymentProviderClick
			ref := "Click " + req.ClickPaydocID
			o.MarkPaid(&prov, &ref, time.Now().UTC())
			if err := u.Orders().Update(ctx, o); err != nil {
				return err
			}
			outboxMsg := domain.NewOutboxMessage(
				string(domain.OrderEventPaid),
				domain.AggregateOrder,
				o.ID,
				map[string]any{
					"event_type":      string(domain.OrderEventPaid),
					"order_id":        o.ID.String(),
					"warehouse_id":    o.WarehouseID.String(),
					"created_by_id":   o.CreatedByID.String(),
					"retail_point_id": o.RetailPointID.String(),
					"provider":        "click",
					"amount_tiyin":    tx.AmountTiyin,
					"payment_tx_id":   tx.ID.String(),
				},
				time.Now().UTC(),
			)
			if err := u.Outbox().Add(ctx, outboxMsg); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.logger.Error("click complete failed", slog.Any("error", err))
		return clickReply(req, domain.ClickErrUpdateFailed, "", "")
	}

	return clickReply(req, respErr, "", confirmID)
}

func (s *Service) VerifyClickSignature(req ClickFormRequest, withPrepareID bool) bool {
	var b strings.Builder
	b.WriteString(req.ClickTransID)
	b.WriteString(req.ServiceID)
	b.WriteString(s.clickCfg.SecretKey)
	b.WriteString(req.MerchantTransID)
	if withPrepareID {
		b.WriteString(req.MerchantPrepareID)
	}
	b.WriteString(req.Amount)
	b.WriteString(req.Action)
	b.WriteString(req.SignTime)

	sum := md5.Sum([]byte(b.String()))
	expected := hex.EncodeToString(sum[:])
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(req.SignString))))
}

func parseClickAmountTiyin(raw string) (int64, error) {
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || !d.IsPositive() {
		return 0, domain.ErrValidation
	}
	return domain.SumToTiyin(d), nil
}

func clickReply(req ClickFormRequest, code int, prepareID, confirmID string) ClickResponse {
	var transID *int64
	if id, err := strconv.ParseInt(strings.TrimSpace(req.ClickTransID), 10, 64); err == nil {
		transID = &id
	}
	return ClickResponse{
		ClickTransID:      transID,
		MerchantTransID:   req.MerchantTransID,
		MerchantPrepareID: prepareID,
		MerchantConfirmID: confirmID,
		Error:             code,
		ErrorNote:         clickErrorNote(code),
	}
}

func clickErrorNote(code int) string {
	notes := map[int]string{
		domain.ClickSuccess:          "Success",
		domain.ClickErrSignFailed:    "SIGN CHECK FAILED!",
		domain.ClickErrWrongAmount:   "Incorrect parameter amount",
		domain.ClickErrNoAction:      "Action not found",
		domain.ClickErrAlreadyPaid:   "Already paid",
		domain.ClickErrNoOrder:       "Order does not exist",
		domain.ClickErrNoTransaction: "Transaction does not exist",
		domain.ClickErrUpdateFailed:  "Failed to update order",
		domain.ClickErrBadRequest:    "Error in request from click",
		domain.ClickErrCancelled:     "Transaction cancelled",
	}
	if n, ok := notes[code]; ok {
		return n
	}
	return "Unknown error"
}

func paymeErrorMessage(code int) map[string]string {
	msgs := map[int][3]string{
		domain.PaymeErrWrongMethodType: {"Метод запроса должен быть POST", "So'rov usuli POST bo'lishi kerak", "Request method must be POST"},
		domain.PaymeErrParseError:      {"Неверный JSON", "JSON noto'g'ri", "Invalid JSON"},
		domain.PaymeErrBadRequest:      {"Неверный запрос", "So'rov noto'g'ri", "Invalid request"},
		domain.PaymeErrNoSuchMethod:    {"Метод не найден", "Usul topilmadi", "Method not found"},
		domain.PaymeErrNoAccess:        {"Недостаточно привилегий", "Ruxsat yo'q", "Insufficient privileges"},
		domain.PaymeErrSystemError:     {"Системная ошибка", "Tizim xatosi", "System error"},
		domain.PaymeErrWrongAmount:     {"Неверная сумма", "Summa noto'g'ri", "Invalid amount"},
		domain.PaymeErrNotFound:        {"Транзакция не найдена", "Tranzaksiya topilmadi", "Transaction not found"},
		domain.PaymeErrCannotCancel:    {"Заказ выполнен, отменить нельзя", "Buyurtma bajarilgan, bekor qilib bo'lmaydi", "The order is complete and cannot be cancelled"},
		domain.PaymeErrCannotPerform:   {"Невозможно выполнить операцию", "Amalni bajarib bo'lmaydi", "Unable to perform the operation"},
		domain.PaymeErrOrderNotFound:   {"Заказ не найден", "Buyurtma topilmadi", "Order not found"},
		domain.PaymeErrOrderPaid:       {"Заказ уже оплачен", "Buyurtma allaqachon to'langan", "The order is already paid"},
		domain.PaymeErrOrderClosed:     {"Время оплаты заказа вышло", "Buyurtmani to'lash vaqti tugagan", "The time to pay for this order has run out"},
		domain.PaymeErrOrderBusy:       {"Заказ уже оплачивается", "Buyurtma to'lanmoqda", "The order is already being paid"},
		domain.PaymeErrReceiptNotFound: {"Чек не найден", "Chek topilmadi", "Receipt not found"},
	}
	m, ok := msgs[code]
	if !ok {
		m = msgs[domain.PaymeErrSystemError]
	}
	return map[string]string{"ru": m[0], "uz": m[1], "en": m[2]}
}

func nowMs() int64 {
	return time.Now().UnixMilli()
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
