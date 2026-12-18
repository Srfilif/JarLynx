package auth

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"

	"jarlynx/internal/platform"
)

// RequireAdmin exige sesión válida (RequireAuth debe ir antes) y rol admin.
func (h *Handler) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, _ := r.Context().Value(platform.UserIDKey).(string)
		user, err := h.userService.GetUser(r.Context(), userID)
		if err != nil || user.Role != "admin" {
			platform.RenderError(w, r, http.StatusForbidden, "forbidden", "Admin access required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) ListAbuseReports(w http.ResponseWriter, r *http.Request) {
	reports, err := h.userService.ListAbuseReports(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		if errors.Is(err, ErrInvalidAbuseStatus) {
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_status", "Invalid abuse report status")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "list_failed", "Failed to list abuse reports")
		}
		return
	}
	render.JSON(w, r, map[string]any{"reports": reports})
}

func (h *Handler) UpdateAbuseReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	err := h.userService.UpdateAbuseReport(r.Context(), chi.URLParam(r, "reportId"), req.Status)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAbuseStatus):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_status", "Status must be received, investigating, resolved or dismissed")
		case errors.Is(err, ErrAdminTargetNotFound):
			platform.RenderError(w, r, http.StatusNotFound, "report_not_found", "Abuse report not found")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "update_failed", "Failed to update abuse report")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DisableLink(w http.ResponseWriter, r *http.Request) {
	err := h.userService.AdminDisableLink(r.Context(), chi.URLParam(r, "linkId"))
	if err != nil {
		if errors.Is(err, ErrAdminTargetNotFound) {
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "disable_failed", "Failed to disable link")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.userService.ListUsers(r.Context())
	if err != nil {
		platform.RenderError(w, r, http.StatusInternalServerError, "list_failed", "Failed to list users")
		return
	}
	render.JSON(w, r, map[string]any{"users": users})
}

func (h *Handler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	adminID, _ := r.Context().Value(platform.UserIDKey).(string)
	err := h.userService.SetUserStatus(r.Context(), adminID, chi.URLParam(r, "userId"), req.Status)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidUserStatus):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_status", "Status must be active or suspended")
		case errors.Is(err, ErrCannotSuspendSelf):
			platform.RenderError(w, r, http.StatusBadRequest, "cannot_suspend_self", "You cannot suspend your own account")
		case errors.Is(err, ErrAdminTargetNotFound):
			platform.RenderError(w, r, http.StatusNotFound, "user_not_found", "User not found")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "update_failed", "Failed to update user")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
