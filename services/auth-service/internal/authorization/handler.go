package authorization

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"

	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/go-playground/validator/v10"
	"github.com/ory/fosite"
)

type Handler struct {
	validate      *validator.Validate
	oauth         fosite.OAuth2Provider
	service       *Service
	secureCookies bool
}

func NewHandler(oauth fosite.OAuth2Provider,
	service *Service, secureCookies bool) *Handler {
	return &Handler{
		oauth:         oauth,
		service:       service,
		secureCookies: secureCookies,
		validate:      newValidator(),
	}
}

func (h *Handler) RegisterClient(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	var input RegisterClientInput

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid JSON body",
			Cause:   err,
		})
		return
	}

	if err := h.validate.Struct(input); err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "register client failed",
			Cause:   err,
		})
		return
	}

	client, err := h.service.RegisterClient(r.Context(), input)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	if err := httpx.WriteJSON(w, http.StatusCreated, client); err != nil {
		slog.Error("send registration response", "error", err)
	}
}

func (h *Handler) Authorize(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	ar, err := h.oauth.NewAuthorizeRequest(ctx, r)
	if err != nil {
		h.oauth.WriteAuthorizeError(ctx, w, ar, err)
		return
	}

	var sessionID string

	cookie, err := r.Cookie(transport.SessionCookieName)
	if err == nil {
		sessionID = cookie.Value
	}

	pending, err := h.service.Authorize(
		ctx, sessionID, ar.GetRequestForm().Encode())
	if err != nil {
		h.oauth.WriteAuthorizeError(ctx, w, ar, fosite.ErrServerError)
		return
	}

	redirectPath := "/consent"
	if pending.Purpose == PurposeLogin {
		redirectPath = "/login"
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "trest_pending_binding",
		Value:    pending.BrowserBinding,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(pendingAuthorizationTTL.Seconds()),
	})

	http.Redirect(
		w,
		r,
		redirectPath+"?flow_id="+url.QueryEscape(pending.FlowID),
		http.StatusFound,
	)
}

func (h *Handler) Token(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	ar, err := h.oauth.NewAccessRequest(ctx, r, &fosite.DefaultSession{})
	if err != nil {
		h.oauth.WriteAccessError(ctx, w, ar, err)
		return
	}

	res, err := h.oauth.NewAccessResponse(ctx, ar)
	if err != nil {
		h.oauth.WriteAccessError(ctx, w, ar, err)
		return
	}

	h.oauth.WriteAccessResponse(ctx, w, ar, res)
}

func (h *Handler) Resume(w http.ResponseWriter, r *http.Request) {
	flowID := r.URL.Query().Get("flow_id")
	if flowID == "" {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Missing flow ID",
		})
		return
	}

	sessionCookie, err := r.Cookie(transport.SessionCookieName)
	if err != nil || sessionCookie.Value == "" {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Unauthorized,
			Message: "Login required",
		})
		return
	}

	bindingCookie, err := r.Cookie("trest_pending_binding")
	if err != nil || bindingCookie.Value == "" {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Missing browser binding",
		})
		return
	}

	sessionID := sessionCookie.Value
	binding := bindingCookie.Value

	query, err := h.service.Resume(r.Context(), sessionID, flowID, binding)

	if err != nil {
		switch {
		case errors.Is(err, ErrLoginRequired):
			httpx.WriteError(w, &apperror.AppError{
				Code:    apperror.Unauthorized,
				Message: "Login required",
			})
		case errors.Is(err, ErrInvalidPendingAuthorization):
			httpx.WriteError(w, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "Invalid or expired flow",
			})
		default:
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "trest_pending_binding",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})

	// Resume the original authorization request after login.
	// Redirect back to /oauth/authorize, not to the OAuth client callback.
	http.Redirect(
		w,
		r,
		"/oauth/authorize?"+query,
		http.StatusFound,
	)

}

func (h *Handler) Consent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if err := r.ParseForm(); err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid form",
		})
		return
	}

	flowID := r.PostForm.Get("flow_id")
	decision := r.PostForm.Get("decision")

	if flowID == "" || (decision != "approve" && decision != "deny") {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid consent request",
		})
		return
	}

	sessionCookie, err := r.Cookie(transport.SessionCookieName)
	if err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Unauthorized,
			Message: "Login required",
		})
		return
	}

	bindingCookie, err := r.Cookie("trest_pending_binding")
	if err != nil {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Missing browser binding",
		})
		return
	}

	ar, res, err := h.service.Consent(
		ctx,
		sessionCookie.Value,
		flowID,
		bindingCookie.Value,
		decision == "approve",
	)
	if ar != nil {
		http.SetCookie(w, &http.Cookie{
			Name:     "trest_pending_binding",
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   h.secureCookies,
			SameSite: http.SameSiteLaxMode,
		})
	}

	if err != nil {
		switch {
		case errors.Is(err, ErrLoginRequired):
			httpx.WriteError(w, &apperror.AppError{
				Code:    apperror.Unauthorized,
				Message: "Login required",
			})

		case errors.Is(err, ErrInvalidPendingAuthorization):
			httpx.WriteError(w, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "Invalid or expired flow",
			})

		default:
			if ar != nil {
				h.oauth.WriteAuthorizeError(ctx, w, ar, err)
			} else {
				httpx.WriteError(w, err)
			}
		}
		return
	}

	h.oauth.WriteAuthorizeResponse(ctx, w, ar, res)
}

func (h *Handler) GetConsent(w http.ResponseWriter, r *http.Request) {
	flowID := r.URL.Query().Get("flow_id")
	if flowID == "" {
		httpx.WriteError(w, ErrInvalidPendingAuthorization)
		return
	}

	sessionCookie, err := r.Cookie(transport.SessionCookieName)
	if err != nil {
		httpx.WriteError(w, ErrLoginRequired)
		return
	}

	bindingCookie, err := r.Cookie("trest_pending_binding")
	if err != nil {
		httpx.WriteError(w, ErrInvalidPendingAuthorization)
		return
	}

	details, err := h.service.GetConsent(
		r.Context(),
		sessionCookie.Value,
		flowID,
		bindingCookie.Value,
	)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(details)
}

func (h *Handler) Introspect(w http.ResponseWriter, r *http.Request) {
	ctx := withClientType(r.Context(), ClientTypeIntrospection)

	clientID, clientSecret, ok := r.BasicAuth()

	if !ok || clientID == "" || clientSecret == "" {
		h.oauth.WriteIntrospectionError(ctx, w, fosite.ErrRequestUnauthorized)
		return
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" {
		h.oauth.WriteIntrospectionError(ctx, w, fosite.ErrInvalidRequest)
		return
	}

	if err := r.ParseForm(); err != nil {
		h.oauth.WriteIntrospectionError(ctx, w, fosite.ErrInvalidRequest)
		return
	}

	if r.Form.Has("access_token") {
		h.oauth.WriteIntrospectionError(ctx, w, fosite.ErrRequestUnauthorized)
		return
	}

	resp, err := h.oauth.NewIntrospectionRequest(
		ctx,
		r,
		&fosite.DefaultSession{},
	)
	if err != nil {
		h.oauth.WriteIntrospectionError(ctx, w, err)
		return
	}

	if resp.IsActive() && resp.GetTokenUse() != fosite.AccessToken {
		h.oauth.WriteIntrospectionResponse(ctx, w,
			&fosite.IntrospectionResponse{Active: false},
		)
		return
	}

	h.oauth.WriteIntrospectionResponse(ctx, w, resp)
}

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	ctx := withClientType(r.Context(), ClientTypeOAuth)

	err := h.oauth.NewRevocationRequest(ctx, r)
	h.oauth.WriteRevocationResponse(ctx, w, err)
}
