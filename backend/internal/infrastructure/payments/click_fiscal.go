package payments

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type ClickFiscalClient struct {
	clickCfg   config.ClickConfig
	fiscalCfg  config.FiscalConfig
	uowManager uow.Manager
	httpClient *http.Client
	logger     *slog.Logger
}

func NewClickFiscalClient(
	clickCfg config.ClickConfig,
	fiscalCfg config.FiscalConfig,
	uowManager uow.Manager,
	logger *slog.Logger,
) *ClickFiscalClient {
	return &ClickFiscalClient{
		clickCfg:   clickCfg,
		fiscalCfg:  fiscalCfg,
		uowManager: uowManager,
		httpClient: &http.Client{Timeout: 20 * time.Second},
		logger:     logger,
	}
}

func (c *ClickFiscalClient) SendReceipt(ctx context.Context, txID uuid.UUID) error {
	if c.clickCfg.MerchantUserID == "" {
		c.logger.Warn("click fiscal receipt skipped: CLICK_MERCHANT_USER_ID not configured", slog.String("tx_id", txID.String()))
		return nil
	}
	var tx *domain.PaymentTransaction
	var order *domain.Order
	prodMap := make(map[uuid.UUID]*domain.Product)

	err := c.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		t, err := u.Payments().GetByID(ctx, txID)
		if err != nil || t == nil {
			return fmt.Errorf("payment tx not found: %w", err)
		}
		tx = t
		o, err := u.Orders().GetByIDHydrated(ctx, t.OrderID)
		if err != nil || o == nil {
			return fmt.Errorf("order not found: %w", err)
		}
		order = o

		ids := make([]uuid.UUID, 0, len(o.Items))
		for _, it := range o.Items {
			ids = append(ids, it.ProductID)
		}
		prods, err := u.Products().ListByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for _, p := range prods {
			prodMap[p.ID] = p
		}
		return nil
	})
	if err != nil {
		return err
	}

	if tx.PaydocID == nil {
		return fmt.Errorf("missing click_paydoc_id on transaction %s", tx.ID)
	}
	if tx.FiscalData != nil {
		if sentOK, _ := tx.FiscalData["ok"].(bool); sentOK {
			return nil
		}
	}

	items := make([]map[string]any, 0, len(order.Items))
	for _, it := range order.Items {
		p := prodMap[it.ProductID]
		ikpu := c.fiscalCfg.DefaultIKPU
		pkgCode := c.fiscalCfg.PackageCode
		vatPct := c.fiscalCfg.VATPercent
		name := "Товар"
		if it.ProductName != nil && *it.ProductName != "" {
			name = *it.ProductName
		}
		if p != nil {
			if p.IKPU != nil && *p.IKPU != "" {
				ikpu = *p.IKPU
			}
			if p.PackageCode != nil && *p.PackageCode != "" {
				pkgCode = *p.PackageCode
			}
			if p.VATPercent > 0 {
				vatPct = p.VATPercent
			}
			if p.Name != "" {
				name = p.Name
			}
		}
		if len([]rune(name)) > 63 {
			name = string([]rune(name)[:63])
		}
		unitTiyin := domain.SumToTiyin(it.PriceAtOrder)
		lineTiyin := domain.SumToTiyin(it.TotalPrice())
		itemObj := map[string]any{
			"Name":        name,
			"SPIC":        ikpu,
			"PackageCode": pkgCode,
			"GoodPrice":   unitTiyin,
			"Price":       lineTiyin,
			"Amount":      it.Quantity,
			"VAT":         CalculateVAT(lineTiyin, vatPct),
			"VATPercent":  vatPct,
		}
		if c.fiscalCfg.TIN != "" {
			itemObj["CommissionInfo"] = map[string]any{"TIN": c.fiscalCfg.TIN}
		}
		items = append(items, itemObj)
	}

	serviceID, _ := strconv.Atoi(c.clickCfg.ServiceID)
	reqBody := map[string]any{
		"service_id":     serviceID,
		"payment_id":     *tx.PaydocID,
		"items":          items,
		"received_ecash": 0,
		"received_cash":  0,
		"received_card":  tx.AmountTiyin,
	}
	payloadBytes, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	stamp := strconv.FormatInt(time.Now().Unix(), 10)
	h := sha1.Sum([]byte(stamp + c.clickCfg.SecretKey))
	authHeader := fmt.Sprintf("%s:%s:%s", c.clickCfg.MerchantUserID, hex.EncodeToString(h[:]), stamp)

	url := fmt.Sprintf("%s/payment/ofd_data/submit_items", c.clickCfg.APIURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payloadBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Auth", authHeader)

	resp, err := c.httpClient.Do(req)
	var answer map[string]any
	ok := false
	if err != nil {
		answer = map[string]any{"failed": err.Error()}
	} else {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if err := json.Unmarshal(raw, &answer); err != nil {
				answer = map[string]any{"parse_error": err.Error(), "body": string(raw)}
			} else if code, exists := answer["error_code"]; exists {
				if num, okNum := code.(float64); okNum && num == 0 {
					ok = true
				}
			} else if answer != nil {
				ok = true
			}
		} else {
			answer = map[string]any{"http": resp.StatusCode, "body": string(raw)}
		}
	}

	fiscalData := map[string]any{
		"sent_at": time.Now().UTC().Format(time.RFC3339),
		"ok":      ok,
		"items":   items,
		"answer":  answer,
	}
	if err := c.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		return u.Payments().UpdateFiscalData(ctx, tx.ID, fiscalData)
	}); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("click fiscal receipt failed for tx %s", tx.ID)
	}
	return nil
}

func CalculateVAT(amountTiyin int64, vatPercent int) int64 {
	if vatPercent <= 0 || amountTiyin <= 0 {
		return 0
	}
	amt := decimal.NewFromInt(amountTiyin)
	pct := decimal.NewFromInt(int64(vatPercent))
	denom := decimal.NewFromInt(int64(100 + vatPercent))
	return amt.Mul(pct).Div(denom).Round(0).IntPart()
}
