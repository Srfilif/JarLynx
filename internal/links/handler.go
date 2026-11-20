package links

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"

	"linkdrop/internal/auth"
	"linkdrop/internal/platform"
)

type Handler struct {
	linkService  *LinkService
	sessionStore *auth.SessionStore
}

func NewHandler(linkService *LinkService, sessionStore *auth.SessionStore) *Handler {
	return &Handler{
		linkService:  linkService,
		sessionStore: sessionStore,
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	var req struct {
		PrivacyMode string          `json:"privacy_mode"`
		Alias       string          `json:"alias,omitempty"`
		Payload     json.RawMessage `json:"payload"`
		ExpiresAt   *time.Time      `json:"expires_at,omitempty"`
		MaxUses     *int64          `json:"max_uses,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	// Parse privacy mode
	var privacyMode PrivacyMode
	switch req.PrivacyMode {
	case "quick":
		privacyMode = PrivacyModeQuick
	case "e2ee":
		privacyMode = PrivacyModeE2EE
	default:
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_privacy_mode", "Privacy mode must be 'quick' or 'e2ee'")
		return
	}

	// Parse payload based on privacy mode
	var payload any
	switch privacyMode {
	case PrivacyModeQuick:
		var p QuickLinkPayload
		if err := json.Unmarshal(req.Payload, &p); err != nil {
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_payload", "Invalid quick link payload")
			return
		}
		payload = p
	case PrivacyModeE2EE:
		var p E2EELinkPayload
		if err := json.Unmarshal(req.Payload, &p); err != nil {
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_payload", "Invalid E2EE payload")
			return
		}
		payload = p
	}

	uid := userID.(string)
	link, err := h.linkService.Create(r.Context(), &uid, CreateLinkRequest{
		PrivacyMode: privacyMode,
		Alias:       req.Alias,
		Payload:     payload,
		ExpiresAt:   req.ExpiresAt,
		MaxUses:     req.MaxUses,
	})
	if err != nil {
		switch err {
		case ErrInvalidURL:
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_url", "Invalid destination URL")
		case ErrInvalidScheme:
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_scheme", "Only HTTPS URLs are allowed")
		case ErrInvalidAlias:
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_alias", "Alias must be 3-32 alphanumeric characters, hyphens or underscores")
		case ErrAliasExists:
			platform.RenderError(w, r, http.StatusConflict, "alias_exists", "Alias already in use")
		case ErrE2EEPayloadRequired:
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_payload", "E2EE payload required for private links")
		case ErrInvalidPrivacyMode:
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_privacy_mode", "Invalid privacy mode")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "creation_failed", "Failed to create link")
		}
		return
	}

	// Build response
	shortURL := buildShortURL(link.Code)
	render.Status(r, http.StatusCreated)
	render.JSON(w, r, map[string]any{
		"id":                link.ID,
		"code":              link.Code,
		"short_url":         shortURL,
		"privacy_mode":      link.PrivacyMode,
		"status":            link.Status,
		"expires_at":        link.ExpiresAt,
		"max_uses":          link.MaxUses,
		"use_count":         link.UseCount,
		"created_at":        link.CreatedAt,
		"updated_at":        link.UpdatedAt,
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	// Parse query params
	page := 1
	perPage := 20
	if p := r.URL.Query().Get("page"); p != "" {
		fmt.Sscanf(p, "%d", &page)
	}
	if pp := r.URL.Query().Get("per_page"); pp != "" {
		fmt.Sscanf(pp, "%d", &perPage)
	}
	if perPage > 100 {
		perPage = 100
	}

	status := r.URL.Query().Get("status")
	privacyMode := r.URL.Query().Get("privacy_mode")

	links, total, err := h.linkService.List(r.Context(), userID.(string), page, perPage, status, privacyMode)
	if err != nil {
		platform.RenderError(w, r, http.StatusInternalServerError, "list_failed", "Failed to list links")
		return
	}

	// Build response
	items := make([]map[string]any, len(links))
	for i, link := range links {
		items[i] = map[string]any{
			"id":                link.ID,
			"code":              link.Code,
			"short_url":         buildShortURL(link.Code),
			"privacy_mode":      link.PrivacyMode,
			"status":            link.Status,
			"expires_at":        link.ExpiresAt,
			"max_uses":          link.MaxUses,
			"use_count":         link.UseCount,
			"created_at":        link.CreatedAt,
			"updated_at":        link.UpdatedAt,
		}
	}

	render.JSON(w, r, map[string]any{
		"links":    items,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	if linkID == "" {
		platform.RenderError(w, r, http.StatusBadRequest, "missing_link_id", "Link ID is required")
		return
	}

	link, err := h.linkService.GetByID(r.Context(), linkID)
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) {
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "get_failed", "Failed to get link")
		}
		return
	}

	// Check ownership
	if link.OwnerUserID == nil || *link.OwnerUserID != userID.(string) {
		platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		return
	}

	render.JSON(w, r, map[string]any{
		"id":                link.ID,
		"code":              link.Code,
		"short_url":         buildShortURL(link.Code),
		"privacy_mode":      link.PrivacyMode,
		"status":            link.Status,
		"expires_at":        link.ExpiresAt,
		"max_uses":          link.MaxUses,
		"use_count":         link.UseCount,
		"created_at":        link.CreatedAt,
		"updated_at":        link.UpdatedAt,
	})
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	if linkID == "" {
		platform.RenderError(w, r, http.StatusBadRequest, "missing_link_id", "Link ID is required")
		return
	}

	var req struct {
		Status    string          `json:"status,omitempty"`
		ExpiresAt *time.Time      `json:"expires_at,omitempty"`
		MaxUses   *int64          `json:"max_uses,omitempty"`
		Payload   json.RawMessage `json:"payload,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		platform.RenderError(w, r, http.StatusBadRequest, "invalid_input", "Invalid JSON")
		return
	}

	var payload any
	if len(req.Payload) > 0 {
		// We need to know the link's privacy mode to parse payload correctly
		// For simplicity, try both
		var quick QuickLinkPayload
		if err := json.Unmarshal(req.Payload, &quick); err == nil && quick.Destination != "" {
			payload = quick
		} else {
			var e2ee E2EELinkPayload
			if err := json.Unmarshal(req.Payload, &e2ee); err == nil && e2ee.Ciphertext != "" {
				payload = e2ee
			}
		}
	}

	link, err := h.linkService.Update(r.Context(), linkID, userID.(string), UpdateLinkRequest{
		Status:    req.Status,
		ExpiresAt: req.ExpiresAt,
		MaxUses:   req.MaxUses,
		Payload:   payload,
	})
	if err != nil {
		switch err {
		case ErrLinkNotFound:
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case ErrUnauthorized:
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case errors.New("invalid status"):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_status", "Status must be 'active' or 'disabled'")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "update_failed", "Failed to update link")
		}
		return
	}

	render.JSON(w, r, map[string]any{
		"id":                link.ID,
		"code":              link.Code,
		"short_url":         buildShortURL(link.Code),
		"privacy_mode":      link.PrivacyMode,
		"status":            link.Status,
		"expires_at":        link.ExpiresAt,
		"max_uses":          link.MaxUses,
		"use_count":         link.UseCount,
		"created_at":        link.CreatedAt,
		"updated_at":        link.UpdatedAt,
	})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	if linkID == "" {
		platform.RenderError(w, r, http.StatusBadRequest, "missing_link_id", "Link ID is required")
		return
	}

	err := h.linkService.Delete(r.Context(), linkID, userID.(string))
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) || errors.Is(err, ErrUnauthorized) {
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "delete_failed", "Failed to delete link")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Disable(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	link, err := h.linkService.Disable(r.Context(), linkID, userID.(string))
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) || errors.Is(err, ErrUnauthorized) {
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "disable_failed", "Failed to disable link")
		}
		return
	}

	render.JSON(w, r, map[string]any{
		"id":                link.ID,
		"code":              link.Code,
		"short_url":         buildShortURL(link.Code),
		"privacy_mode":      link.PrivacyMode,
		"status":            link.Status,
		"expires_at":        link.ExpiresAt,
		"max_uses":          link.MaxUses,
		"use_count":         link.UseCount,
		"created_at":        link.CreatedAt,
		"updated_at":        link.UpdatedAt,
	})
}

func (h *Handler) Enable(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	link, err := h.linkService.Enable(r.Context(), linkID, userID.(string))
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) || errors.Is(err, ErrUnauthorized) {
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "enable_failed", "Failed to enable link")
		}
		return
	}

	render.JSON(w, r, map[string]any{
		"id":                link.ID,
		"code":              link.Code,
		"short_url":         buildShortURL(link.Code),
		"privacy_mode":      link.PrivacyMode,
		"status":            link.Status,
		"expires_at":        link.ExpiresAt,
		"max_uses":          link.MaxUses,
		"use_count":         link.UseCount,
		"created_at":        link.CreatedAt,
		"updated_at":        link.UpdatedAt,
	})
}

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(platform.UserIDKey)
	if userID == nil {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	stats, err := h.linkService.GetStats(r.Context(), linkID, userID.(string))
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) || errors.Is(err, ErrUnauthorized) {
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, "stats_failed", "Failed to get stats")
		}
		return
	}

	daily := make([]map[string]any, len(stats.DailyStats))
	for i, ds := range stats.DailyStats {
		daily[i] = map[string]any{
			"day":    ds.Day.Format("2006-01-02"),
			"clicks": ds.Clicks,
		}
	}

	render.JSON(w, r, map[string]any{
		"link_id":      stats.LinkID,
		"total_clicks": stats.TotalClicks,
		"daily_stats":  daily,
	})
}

func (h *Handler) GetCiphertext(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if code == "" {
		platform.RenderError(w, r, http.StatusBadRequest, "missing_code", "Link code is required")
		return
	}

	resp, err := h.linkService.GetCiphertext(r.Context(), code)
	if err != nil {
		switch err {
		case ErrLinkNotFound:
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case errors.New("not an E2EE link"):
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case ErrLinkDisabled:
			platform.RenderError(w, r, http.StatusGone, "link_disabled", "Link has been disabled")
		case ErrLinkExpired:
			platform.RenderError(w, r, http.StatusGone, "link_expired", "Link has expired")
		case ErrMaxUsesExceeded:
			platform.RenderError(w, r, http.StatusGone, "max_uses_exceeded", "Link has reached maximum uses")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "ciphertext_failed", "Failed to get ciphertext")
		}
		return
	}

	render.JSON(w, r, resp)
}

func buildShortURL(code string) string {
	// In production, this would use the configured base URL
	return "https://ld.example/r/" + code
}