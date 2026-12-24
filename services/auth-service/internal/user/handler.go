package user

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/Marvin348/auth-service/internal/oauthflow"
	"github.com/Marvin348/auth-service/internal/provider"
	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/go-playground/validator/v10"
)

type Handler struct {
	service        *Service
	validate       *validator.Validate
	secureCookies  bool
	oauthService   *oauthflow.Service
	githubProvider *provider.GitHubProvider
}

func NewHandler(service *Service, secureCookies bool,
	oauthService *oauthflow.Service,
	githubProvider *provider.GitHubProvider) *Handler {
	return &Handler{
		service:        service,
		secureCookies:  secureCookies,
		oauthService:   oauthService,
		githubProvider: githubProvider,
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

	if flowID := r.URL.Query().Get("flow_id"); flowID != "" {
		http.Redirect(
			w,
			r,
			"/oauth/resume?flow_id="+url.QueryEscape(flowID),
			http.StatusSeeOther,
		)
		return
	}

	response := LoginResponse{
		UserID: result.UserID,
	}

	if err := httpx.WriteJSON(w, http.StatusOK, response); err != nil {
		slog.Error("send login response", "error", err)
	}
}

func (h *Handler) StartGitHubLogin(w http.ResponseWriter, r *http.Request) {
	flowID := r.URL.Query().Get("flow_id")

	flow, err := h.oauthService.Create(r.Context(), flowID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "trest_oauth_binding",
		Value:    flow.BrowserBinding,
		Path:     "/auth/github/callback",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	authorizationURL := h.githubProvider.AuthorizationURL(
		flow.State,
		flow.CodeVerifier,
	)

	http.Redirect(w, r, authorizationURL, http.StatusFound)
}

func (h *Handler) GitHubCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")

	if code == "" || state == "" {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid OAuth callback",
		})
		return
	}

	cookie, err := r.Cookie("trest_oauth_binding")
	if err != nil || cookie.Value == "" {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid OAuth browser binding",
		})
		return
	}

	result, err := h.service.LoginWithGitHub(r.Context(), code, state, cookie.Value)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "trest_oauth_binding",
		Value:    "",
		Path:     "/auth/github/callback",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	transport.SetSessionCookie(
		w,
		result.SessionID,
		result.ExpiresAt,
		h.secureCookies,
	)

	if result.PendingAuthorizationID != "" {
		http.Redirect(
			w,
			r,
			"/oauth/resume?flow_id="+
				url.QueryEscape(result.PendingAuthorizationID),
			http.StatusSeeOther,
		)
		return
	}

	response := LoginResponse{
		UserID: result.UserID,
	}

	if err := httpx.WriteJSON(w, http.StatusOK, response); err != nil {
		slog.Error("send login response", "error", err)
	}
}
