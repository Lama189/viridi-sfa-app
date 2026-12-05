package http

import (
	"encoding/json"
	"net/http"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/payments"
)

type PaymentHandlers struct {
	svc *payments.Service
}

func NewPaymentHandlers(svc *payments.Service) *PaymentHandlers {
	return &PaymentHandlers{svc: svc}
}

func (h *PaymentHandlers) Checkout(w http.ResponseWriter, r *http.Request) {
	var req payments.CheckoutRequestDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	if cl := getClient(r.Context()); cl != nil {
		req.ClientID = &cl.ID
	}
	res, err := h.svc.GenerateCheckoutLink(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *PaymentHandlers) PaymeRPC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusOK, payments.PaymeRPCResponse{
			Error: &payments.PaymeRPCError{
				Code: domain.PaymeErrWrongMethodType,
				Message: map[string]string{
					"ru": "Метод запроса должен быть POST",
					"uz": "So'rov usuli POST bo'lishi kerak",
					"en": "Request method must be POST",
				},
			},
		})
		return
	}
	if !h.svc.VerifyPaymeAuth(r.Context(), r.Header.Get("Authorization")) {
		writeJSON(w, http.StatusOK, payments.PaymeRPCResponse{
			Error: &payments.PaymeRPCError{
				Code: domain.PaymeErrNoAccess,
				Message: map[string]string{
					"ru": "Недостаточно привилегий",
					"uz": "Ruxsat yo'q",
					"en": "Insufficient privileges",
				},
			},
		})
		return
	}

	var req payments.PaymeRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusOK, payments.PaymeRPCResponse{
			Error: &payments.PaymeRPCError{
				Code: domain.PaymeErrParseError,
				Message: map[string]string{
					"ru": "Неверный JSON",
					"uz": "JSON noto'g'ri",
					"en": "Invalid JSON",
				},
			},
		})
		return
	}

	resp := h.svc.HandlePaymeRPC(r.Context(), req)
	writeJSON(w, http.StatusOK, resp)
}

func (h *PaymentHandlers) ClickPrepare(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusOK, payments.ClickResponse{
			Error:     domain.ClickErrBadRequest,
			ErrorNote: "Error in request from click",
		})
		return
	}
	req := parseClickForm(r)
	writeJSON(w, http.StatusOK, h.svc.HandleClickPrepare(r.Context(), req))
}

func (h *PaymentHandlers) ClickComplete(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusOK, payments.ClickResponse{
			Error:     domain.ClickErrBadRequest,
			ErrorNote: "Error in request from click",
		})
		return
	}
	req := parseClickForm(r)
	writeJSON(w, http.StatusOK, h.svc.HandleClickComplete(r.Context(), req))
}

func parseClickForm(r *http.Request) payments.ClickFormRequest {
	return payments.ClickFormRequest{
		ClickTransID:      r.PostFormValue("click_trans_id"),
		ServiceID:         r.PostFormValue("service_id"),
		ClickPaydocID:     r.PostFormValue("click_paydoc_id"),
		MerchantTransID:   r.PostFormValue("merchant_trans_id"),
		MerchantPrepareID: r.PostFormValue("merchant_prepare_id"),
		Amount:            r.PostFormValue("amount"),
		Action:            r.PostFormValue("action"),
		Error:             r.PostFormValue("error"),
		ErrorNote:         r.PostFormValue("error_note"),
		SignTime:          r.PostFormValue("sign_time"),
		SignString:        r.PostFormValue("sign_string"),
	}
}
