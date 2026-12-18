package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/render"

	"jarlynx/internal/platform"
)

type Handler struct {
	userService  *UserService
	sessionStore *SessionStore
	cfg          *Config
	cookieCfg    CookieConfig
}

func NewHandler(userService *UserService, sessionStore *SessionStore, cfg *Config) *Handler {
	return &Handler{
		userService:  userService,
		sessionStore: sessionStore,
		cfg:          cfg,
		cookieCfg:    DefaultCookieConfig(cfg.AppBaseURL),
	}
}

func (h *Handler) RequireAuth() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, err := GetSessionCookie(r, h.cookieCfg.Name)
			if err != nil {
				platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
				return
			}

			session, err := h.sessionStore.Get(r.Context(), token)
			if err != nil {
				if errors.Is(err, ErrSessionExpired) || errors.Is(err, ErrSessionRevoked) {
					ClearSessionCookie(w, h.cookieCfg)
				}
				platform.RenderError(w, r, http.StatusUnauthorized, "invalid_session", "Invalid or expired session")
				return
			}

			// Add user ID to context
			ctx := context.WithValue(r.Context(), platform.UserIDKey, session.UserID)
			ctx = context.WithValue(ctx, platform.SessionIDKey, session.ID)

			// Update last seen asynchronously
			go h.sessionStore.UpdateLastSeen(context.Background(), session.ID)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	user, err := h.userService.Register(r.Context(), req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidEmail):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_email", "Invalid email address")
		case errors.Is(err, ErrInvalidPassword):
			platform.RenderError(w, r, http.StatusBadRequest, "weak_password", "Password must be at least 12 characters")
		case errors.Is(err, ErrEmailExists):
			platform.RenderError(w, r, http.StatusConflict, "email_exists", "Email already registered")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "registration_failed", "Registration failed")
		}
		return
	}

	// El registro abre sesión directamente (igual que el login): sin esto
	// la cookie no existe y cualquier recarga expulsa al usuario.
	token, _, err := h.sessionStore.Create(r.Context(), user.ID, 24*time.Hour)
	if err != nil {
		platform.RenderError(w, r, http.StatusInternalServerError, "session_failed", "Failed to create session")
		return
	}
	SetSessionCookie(w, token, h.cookieCfg)
	platform.SetCSRFCookie(w)

	render.Status(r, http.StatusCreated)
	render.JSON(w, r, map[string]any{
		"user": map[string]any{
			"id":             user.ID,
			"email":          user.Email,
			"email_verified": user.EmailVerifiedAt != nil,
			"role":           user.Role,
			"created_at":     user.CreatedAt,
		},
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	user, err := h.userService.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
		return
	}

	// Create session
	token, _, err := h.sessionStore.Create(r.Context(), user.ID, 24*time.Hour)
	if err != nil {
		platform.RenderError(w, r, http.StatusInternalServerError, "session_failed", "Failed to create session")
		return
	}

	// Set session cookie
	SetSessionCookie(w, token, h.cookieCfg)

	// Set CSRF token
	platform.SetCSRFCookie(w)

	render.JSON(w, r, map[string]any{
		"user": map[string]any{
			"id":             user.ID,
			"email":          user.Email,
			"email_verified": user.EmailVerifiedAt != nil,
			"role":           user.Role,
			"created_at":     user.CreatedAt,
		},
	})
}

// ChangePassword cambia la contraseña del usuario autenticado. La sesión
// actual se conserva; las demás quedan revocadas.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	userID, _ := r.Context().Value(platform.UserIDKey).(string)
	token, err := GetSessionCookie(r, h.cookieCfg.Name)
	if err != nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	err = h.userService.ChangePassword(r.Context(), userID, token, req.CurrentPassword, req.NewPassword)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCurrentPassword):
			platform.RenderError(w, r, http.StatusUnauthorized, "invalid_current_password", "Current password is incorrect")
		case errors.Is(err, ErrInvalidPassword):
			platform.RenderError(w, r, http.StatusBadRequest, "weak_password", "Password must be at least 12 characters")
		case errors.Is(err, ErrUserNotFound):
			platform.RenderError(w, r, http.StatusNotFound, "user_not_found", "User not found")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "change_failed", "Failed to change password")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	sessionID := r.Context().Value(platform.SessionIDKey)
	if sessionID != nil {
		h.sessionStore.Revoke(r.Context(), sessionID.(string))
	}

	ClearSessionCookie(w, h.cookieCfg)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID != nil {
		h.sessionStore.RevokeAllForUser(r.Context(), userID.(string))
	}

	ClearSessionCookie(w, h.cookieCfg)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	user, err := h.userService.GetUser(r.Context(), userID.(string))
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			platform.RenderError(w, r, http.StatusNotFound, "user_not_found", "User not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "get_failed", "Failed to load user")
		}
		return
	}

	render.JSON(w, r, map[string]any{
		"user": map[string]any{
			"id":             user.ID,
			"email":          user.Email,
			"email_verified": user.EmailVerifiedAt != nil,
			"role":           user.Role,
			"created_at":     user.CreatedAt,
		},
	})
}

func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	err := h.userService.VerifyEmail(r.Context(), req.Token)
	if err != nil {
		switch {
		case errors.Is(err, ErrTokenExpired):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_token", "Invalid or expired verification token")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "verification_failed", "Email verification failed")
		}
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	// Always return success to prevent email enumeration
	err := h.userService.ForgotPassword(r.Context(), req.Email)
	if err != nil {
		platform.RenderError(w, r, http.StatusInternalServerError, "reset_failed", "Failed to process request")
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	err := h.userService.ResetPassword(r.Context(), req.Token, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidPassword):
			platform.RenderError(w, r, http.StatusBadRequest, "weak_password", "Password must be at least 12 characters")
		case errors.Is(err, ErrTokenExpired):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_token", "Invalid or expired reset token")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "reset_failed", "Password reset failed")
		}
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) CreateAbuseReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Category        string `json:"category"`
		LinkCode        string `json:"link_code"`
		ReporterContact string `json:"reporter_contact,omitempty"`
		Description     string `json:"description,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	// Validate category
	validCategories := map[string]bool{
		"phishing": true, "malware": true, "spam": true,
		"illegal": true, "other": true,
	}
	if !validCategories[req.Category] {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_category", "Invalid abuse category")
		return
	}

	// Validate link code format
	if req.LinkCode == "" || len(req.LinkCode) < 8 {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_link_code", "Invalid link code")
		return
	}

	id, err := h.userService.CreateAbuseReport(r.Context(), req.Category, req.LinkCode, req.ReporterContact, req.Description)
	if err != nil {
		platform.RenderError(w, r, http.StatusInternalServerError, "report_failed", "Failed to save abuse report")
		return
	}

	render.Status(r, http.StatusCreated)
	render.JSON(w, r, map[string]any{
		"id":         id,
		"status":     "received",
		"created_at": time.Now().UTC(),
	})
}
