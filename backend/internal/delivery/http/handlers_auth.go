package http

import (
	"net/http"
	"strconv"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AuthHandlers struct {
	svc *auth.Service
}

func NewAuthHandlers(svc *auth.Service) *AuthHandlers {
	return &AuthHandlers{svc: svc}
}

func (h *AuthHandlers) RegisterEmployee(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string              `json:"phone"`
		Password string              `json:"password"`
		FullName string              `json:"full_name"`
		Role     domain.EmployeeRole `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	emp, err := h.svc.CreateEmployee(r.Context(), auth.CreateEmployeeDTO{
		Phone:    req.Phone,
		Password: req.Password,
		FullName: req.FullName,
		Role:     req.Role,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, emp)
}

func (h *AuthHandlers) LoginEmployee(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := h.svc.LoginEmployee(r.Context(), req.Phone, req.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"employee":      res.Employee,
		"access_token":  res.Tokens.AccessToken,
		"refresh_token": res.Tokens.RefreshToken,
		"token_type":    res.Tokens.TokenType,
	})
}

func (h *AuthHandlers) RefreshEmployee(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	tokens, err := h.svc.RefreshEmployeeToken(r.Context(), req.RefreshToken)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tokens)
}

func (h *AuthHandlers) MeEmployee(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	if emp == nil {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	full, err := h.svc.GetEmployee(r.Context(), emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func (h *AuthHandlers) RegisterDevice(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	var req struct {
		FCMToken   string `json:"fcm_token"`
		DeviceType string `json:"device_type"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	dev, err := h.svc.RegisterDevice(r.Context(), emp.ID, req.FCMToken, req.DeviceType)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dev)
}

func (h *AuthHandlers) RemoveDevice(w http.ResponseWriter, r *http.Request) {
	fcmToken := r.URL.Query().Get("fcm_token")
	if fcmToken == "" {
		var req struct {
			FCMToken string `json:"fcm_token"`
		}
		if err := decodeJSON(r, &req); err != nil || req.FCMToken == "" {
			writeError(w, domain.ErrValidation)
			return
		}
		fcmToken = req.FCMToken
	}
	if err := h.svc.RemoveDevice(r.Context(), fcmToken); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func (h *AuthHandlers) ListMyDevices(w http.ResponseWriter, r *http.Request) {
	emp := getEmployee(r.Context())
	list, err := h.svc.ListDevicesByEmployee(r.Context(), emp.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AuthHandlers) ListEmployees(w http.ResponseWriter, r *http.Request) {
	var role *domain.EmployeeRole
	if rv := r.URL.Query().Get("role"); rv != "" {
		er := domain.EmployeeRole(rv)
		role = &er
	}
	var onlyActive *bool
	if av := r.URL.Query().Get("is_active"); av != "" {
		b := av == "true"
		onlyActive = &b
	}
	list, err := h.svc.ListEmployees(r.Context(), role, onlyActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AuthHandlers) GetEmployee(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "employee_id")
	if err != nil {
		writeError(w, err)
		return
	}
	emp, err := h.svc.GetEmployee(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, emp)
}

func (h *AuthHandlers) UpdateEmployee(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "employee_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req auth.UpdateEmployeeDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	emp, err := h.svc.UpdateEmployee(r.Context(), id, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, emp)
}

func (h *AuthHandlers) DeleteEmployee(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "employee_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.DeleteEmployee(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

// --- Clients ---

func (h *AuthHandlers) RegisterClient(w http.ResponseWriter, r *http.Request) {
	var req auth.RegisterClientDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := h.svc.RegisterClient(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"client":        res.Client,
		"access_token":  res.Tokens.AccessToken,
		"refresh_token": res.Tokens.RefreshToken,
		"token_type":    res.Tokens.TokenType,
	})
}

func (h *AuthHandlers) LoginClient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := h.svc.LoginClient(r.Context(), req.Phone, req.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"client":        res.Client,
		"access_token":  res.Tokens.AccessToken,
		"refresh_token": res.Tokens.RefreshToken,
		"token_type":    res.Tokens.TokenType,
	})
}

func (h *AuthHandlers) LoginClientTelegram(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InitData string `json:"init_data"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := h.svc.LoginClientByTelegramInitData(r.Context(), req.InitData)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"client":        res.Client,
		"access_token":  res.Tokens.AccessToken,
		"refresh_token": res.Tokens.RefreshToken,
		"token_type":    res.Tokens.TokenType,
	})
}

func (h *AuthHandlers) RefreshClient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	tokens, err := h.svc.RefreshClientToken(r.Context(), req.RefreshToken)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tokens)
}

func (h *AuthHandlers) MeClient(w http.ResponseWriter, r *http.Request) {
	cl := getClient(r.Context())
	if cl == nil {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	full, err := h.svc.GetClient(r.Context(), cl.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, full)
}

func (h *AuthHandlers) JoinByInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InviteCode     string     `json:"invite_code"`
		TelegramChatID *int64     `json:"telegram_chat_id"`
		ClientID       *uuid.UUID `json:"client_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.InviteCode == "" {
		writeError(w, domain.ErrValidation)
		return
	}
	res, err := h.svc.JoinByInvite(r.Context(), req.InviteCode, req.TelegramChatID, req.ClientID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *AuthHandlers) GetClientByTelegramChatID(w http.ResponseWriter, r *http.Request) {
	raw := chi.URLParam(r, "telegram_chat_id")
	chatID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	c, rpID, err := h.svc.GetClientWithMembershipByTelegramChatID(r.Context(), chatID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":               c.ID,
		"phone":            c.Phone,
		"full_name":        c.FullName,
		"telegram_chat_id": c.TelegramChatID,
		"is_active":        c.IsActive,
		"has_retail_point": rpID != nil,
		"retail_point_id":  rpID,
	})
}

func (h *AuthHandlers) ListClients(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("only_active") != "false"
	list, err := h.svc.ListClients(r.Context(), onlyActive)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AuthHandlers) GetClient(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "client_id")
	if err != nil {
		writeError(w, err)
		return
	}
	cl, err := h.svc.GetClient(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cl)
}

func (h *AuthHandlers) UpdateClient(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "client_id")
	if err != nil {
		writeError(w, err)
		return
	}
	var req auth.UpdateClientDTO
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	cl, err := h.svc.UpdateClient(r.Context(), id, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cl)
}

func (h *AuthHandlers) DeleteClient(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "client_id")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.DeleteClient(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}
