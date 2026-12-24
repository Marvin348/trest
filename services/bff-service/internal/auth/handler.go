package auth

import (
	"net/http"

	"github.com/Marvin348/bff-service/internal/oauthflow"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/go-playground/validator/v10"
)

type Handler struct {
	service       *Service
	oauthService  *oauthflow.Service
	secureCookies bool
	client        *Client
	validate      *validator.Validate
}

func NewHandler(service *Service, oauthService *oauthflow.Service,
	secureCookies bool, client *Client) *Handler {
	return &Handler{
		service:       service,
		oauthService:  oauthService,
		secureCookies: secureCookies,
		client:        client,
		validate: validator.New(
			validator.WithRequiredStructEnabled(),
		),
	}
}

func (h *Handler) StartTrestLogin(w http.ResponseWriter, r *http.Request) {
	flow, err := h.oauthService.Create(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "trest_bff_oauth_binding",
		Value:    flow.BrowserBinding,
		Path:     "/auth/trest/callback",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	authorizationURL := h.client.AuthorizationURL(
		flow.State,
		flow.CodeVerifier,
	)

	http.Redirect(w, r, authorizationURL, http.StatusFound)
}

func (h *Handler) TrestCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")

	if code == "" || state == "" {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid OAuth callback",
		})
		return
	}

	cookie, err := r.Cookie("trest_bff_oauth_binding")
	if err != nil || cookie.Value == "" {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid OAuth browser binding",
		})
		return
	}

	sessResult, err := h.service.LoginWithTrest(r.Context(), state, code, cookie.Value)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "trest_bff_oauth_binding",
		Value:    "",
		Path:     "/auth/trest/callback",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     "trest_bff_session",
		Value:    sessResult.SessionID,
		Path:     "/",
		Expires:  sessResult.ExpiresAt,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	w.WriteHeader(http.StatusNoContent)
}
