package user

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Marvin348/internal/transport"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/go-playground/validator/v10"
)

type Handler struct {
	service       *Service
	validate      *validator.Validate
	secureCookies bool
}

func NewHandler(service *Service, secureCookies bool) *Handler {
	return &Handler{
		service:       service,
		secureCookies: secureCookies,
		validate: validator.New(
			validator.WithRequiredStructEnabled(),
		),
	}
}

func (h *Handler) Registration(w http.ResponseWriter,
	r *http.Request) {
	var input RegisterInput

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid JSON body",
			Cause:   err,
		})
		return
	}

	input.Email = strings.ToLower(strings.TrimSpace(input.Email))

	if err := h.validate.Struct(input); err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "register validation failed",
			Cause:   err,
		})
		return
	}

	params := RegisterParams{
		Email:    input.Email,
		Password: input.Password,
	}

	user, err := h.service.RegisterWithPassword(r.Context(), params)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	res := RegisterResponse{
		ID:        user.ID,
		Email:     user.Email,
		CreatedAt: user.CreatedAt,
	}

	if err := httpx.WriteJSON(w, http.StatusCreated, res); err != nil {
		slog.Error("send registration response", "error", err)
	}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var input LoginInput

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid JSON body",
			Cause:   err,
		})
		return
	}

	input.Email = strings.ToLower(strings.TrimSpace(input.Email))

	if err := h.validate.Struct(input); err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid credentials",
			Cause:   err,
		})
		return
	}

	params := LoginParams{
		Email:    input.Email,
		Password: input.Password,
	}

	result, err := h.service.LoginWithPassword(r.Context(), params)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	transport.SetSessionCookie(
		w,
		result.SessionID,
		result.ExpiresAt,
		h.secureCookies,
	)

	response := LoginResponse{
		UserID: result.UserID,
	}

	if err := httpx.WriteJSON(w, http.StatusOK, response); err != nil {
		slog.Error("send login response", "error", err)
	}
}