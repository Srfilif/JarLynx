package links

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"

	"linkdrop/internal/platform"
)

type Handler struct {
	linkService *LinkService
	baseURL     string
}

func NewHandler(linkService *LinkService, baseURL string) *Handler {
	return &Handler{
		linkService: linkService,
		baseURL:     strings.TrimSuffix(baseURL, "/"),
	}
}

// userIDFromContext lee el usuario autenticado que RequireAuth dejó en el
// contexto. Devuelve ok=false si no hay sesión.
func userIDFromContext(r *http.Request) (string, bool) {
	v := r.Context().Value(platform.UserIDKey)
	if v == nil {
		return "", false
	}
	id, ok := v.(string)
	return id, ok && id != ""
}

func (h *Handler) shortURL(code string) string {
	return h.baseURL + "/r/" + code
}

// linkResponse es la representación pública de un enlace (sin payload).
func (h *Handler) linkResponse(link *Link) map[string]any {
	return map[string]any{
		"id":           link.ID,
		"code":         link.Code,
		"short_url":    h.shortURL(link.Code),
		"privacy_mode": link.PrivacyMode,
		"status":       link.Status,
		"expires_at":   link.ExpiresAt,
		"max_uses":     link.MaxUses,
		"use_count":    link.UseCount,
		"created_at":   link.CreatedAt,
		"updated_at":   link.UpdatedAt,
	}
}

func (h *Handler) respondLink(w http.ResponseWriter, r *http.Request, link *Link) {
	render.JSON(w, r, h.linkResponse(link))
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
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

	uid := userID
	link, err := h.linkService.Create(r.Context(), &uid, CreateLinkRequest{
		PrivacyMode: privacyMode,
		Alias:       req.Alias,
		Payload:     payload,
		ExpiresAt:   req.ExpiresAt,
		MaxUses:     req.MaxUses,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidURL):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_url", "Invalid destination URL")
		case errors.Is(err, ErrInvalidScheme):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_scheme", "Only HTTP and HTTPS URLs are allowed")
		case errors.Is(err, ErrInvalidAlias):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_alias", "Alias must be 3-32 alphanumeric characters, hyphens or underscores")
		case errors.Is(err, ErrAliasExists):
			platform.RenderError(w, r, http.StatusConflict, "alias_exists", "Alias already in use")
		case errors.Is(err, ErrE2EEPayloadRequired), errors.Is(err, ErrInvalidPayload):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_payload", "Invalid payload for this privacy mode")
		case errors.Is(err, ErrInvalidPrivacyMode):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_privacy_mode", "Invalid privacy mode")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "creation_failed", "Failed to create link")
		}
		return
	}

	render.Status(r, http.StatusCreated)
	h.respondLink(w, r, link)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	page := 1
	if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n >= 1 {
		page = n
	}
	perPage := 20
	if n, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil && n >= 1 {
		perPage = n
	}
	if perPage > 100 {
		perPage = 100
	}

	status := r.URL.Query().Get("status")
	privacyMode := r.URL.Query().Get("privacy_mode")

	links, total, err := h.linkService.List(r.Context(), userID, page, perPage, status, privacyMode)
	if err != nil {
		platform.RenderError(w, r, http.StatusInternalServerError, "list_failed", "Failed to list links")
		return
	}

	items := make([]map[string]any, len(links))
	for i, link := range links {
		items[i] = h.linkResponse(link)
	}

	render.JSON(w, r, map[string]any{
		"links":    items,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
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

	// Ownership: 404 (no 403) para no revelar enlaces ajenos.
	if link.OwnerUserID == nil || *link.OwnerUserID != userID {
		platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		return
	}

	h.respondLink(w, r, link)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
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
		// El tipo se decide por los campos presentes; el servicio valida
		// contra el privacy_mode real del enlace y rechaza mezclas.
		var probe struct {
			Destination string `json:"destination"`
			Ciphertext  string `json:"ciphertext"`
		}
		if err := json.Unmarshal(req.Payload, &probe); err == nil && probe.Destination != "" {
			var quick QuickLinkPayload
			_ = json.Unmarshal(req.Payload, &quick)
			payload = quick
		} else if err == nil && probe.Ciphertext != "" {
			var e2ee E2EELinkPayload
			_ = json.Unmarshal(req.Payload, &e2ee)
			payload = e2ee
		}
	}

	link, err := h.linkService.Update(r.Context(), linkID, userID, UpdateLinkRequest{
		Status:    req.Status,
		ExpiresAt: req.ExpiresAt,
		MaxUses:   req.MaxUses,
		Payload:   payload,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrLinkNotFound), errors.Is(err, ErrUnauthorized):
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case errors.Is(err, ErrInvalidStatus):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_status", "Status must be 'active' or 'disabled'")
		case errors.Is(err, ErrInvalidPayload), errors.Is(err, ErrE2EEPayloadRequired),
			errors.Is(err, ErrInvalidURL), errors.Is(err, ErrInvalidScheme):
			platform.RenderError(w, r, http.StatusBadRequest, "invalid_payload", "Invalid payload for this link")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "update_failed", "Failed to update link")
		}
		return
	}

	h.respondLink(w, r, link)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	if linkID == "" {
		platform.RenderError(w, r, http.StatusBadRequest, "missing_link_id", "Link ID is required")
		return
	}

	err := h.linkService.Delete(r.Context(), linkID, userID)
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
	h.setStatus(w, r, true)
}

func (h *Handler) Enable(w http.ResponseWriter, r *http.Request) {
	h.setStatus(w, r, false)
}

// setStatus comparte Disable/Enable: cambia el estado y responde el enlace.
func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request, disable bool) {
	userID, ok := userIDFromContext(r)
	if !ok {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	var link *Link
	var err error
	verb := "enable"
	if disable {
		link, err = h.linkService.Disable(r.Context(), linkID, userID)
		verb = "disable"
	} else {
		link, err = h.linkService.Enable(r.Context(), linkID, userID)
	}
	if err != nil {
		if errors.Is(err, ErrLinkNotFound) || errors.Is(err, ErrUnauthorized) {
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		} else {
			platform.RenderError(w, r, http.StatusInternalServerError, verb+"_failed", "Failed to "+verb+" link")
		}
		return
	}

	h.respondLink(w, r, link)
}

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	userID, ok := userIDFromContext(r)
	if !ok {
		platform.RenderError(w, r, http.StatusUnauthorized, "not_authenticated", "Authentication required")
		return
	}

	linkID := chi.URLParam(r, "linkId")
	stats, err := h.linkService.GetStats(r.Context(), linkID, userID)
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
		switch {
		case errors.Is(err, ErrLinkNotFound), errors.Is(err, ErrNotE2EELink):
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case errors.Is(err, ErrLinkDisabled):
			platform.RenderError(w, r, http.StatusGone, "link_disabled", "Link has been disabled")
		case errors.Is(err, ErrLinkExpired):
			platform.RenderError(w, r, http.StatusGone, "link_expired", "Link has expired")
		case errors.Is(err, ErrMaxUsesExceeded):
			platform.RenderError(w, r, http.StatusGone, "max_uses_exceeded", "Link has reached maximum uses")
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "ciphertext_failed", "Failed to get ciphertext")
		}
		return
	}

	render.JSON(w, r, resp)
}
