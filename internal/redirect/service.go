package redirect

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"linkdrop/internal/crypto"
	"linkdrop/internal/links"
	"linkdrop/internal/platform"
)

var (
	ErrLinkNotFound    = errors.New("link not found")
	ErrLinkExpired     = errors.New("link expired")
	ErrLinkDisabled    = errors.New("link disabled")
	ErrMaxUsesExceeded = errors.New("maximum uses exceeded")
	ErrDecryptFailed   = errors.New("decryption failed")
)

type Service struct {
	db           *pgxpool.Pool
	linkService  *links.LinkService
	quickLinkKey []byte
	keyVersion   string
	cfg          *platform.Config
}

func NewService(db *pgxpool.Pool, linkService *links.LinkService, cfg *platform.Config) *Service {
	return &Service{
		db:           db,
		linkService:  linkService,
		quickLinkKey: cfg.QuickLinkEncryptionKey,
		keyVersion:   cfg.QuickLinkKeyVersion,
		cfg:          cfg,
	}
}

func (s *Service) Resolve(ctx context.Context, code string) (*ResolveResult, error) {
	link, err := s.linkService.GetByCode(ctx, code)
	if err != nil {
		if errors.Is(err, links.ErrLinkNotFound) {
			return nil, ErrLinkNotFound
		}
		return nil, fmt.Errorf("get link: %w", err)
	}

	// Check status
	if link.Status != links.LinkStatusActive {
		return nil, ErrLinkDisabled
	}

	// Check expiration
	if link.ExpiresAt != nil && time.Now().UTC().After(*link.ExpiresAt) {
		return nil, ErrLinkExpired
	}

	// Check max uses
	if link.MaxUses != nil && link.UseCount >= *link.MaxUses {
		return nil, ErrMaxUsesExceeded
	}

	// Resolve based on privacy mode
	switch link.PrivacyMode {
	case links.PrivacyModeQuick:
		destination, err := s.decryptQuickLink(link)
		if err != nil {
			return nil, fmt.Errorf("decrypt quick link: %w", err)
		}
		return &ResolveResult{
			Type:        ResolveTypeRedirect,
			Destination: destination,
			Link:        link,
		}, nil

	case links.PrivacyModeE2EE:
		// For E2EE, we return the ciphertext for client-side decryption
		// The intermediate page will be served by the handler
		return &ResolveResult{
			Type:       ResolveTypeE2EE,
			Link:       link,
			Ciphertext: link.PayloadCiphertext,
			Nonce:      link.PayloadNonce,
		}, nil

	default:
		return nil, fmt.Errorf("unknown privacy mode: %s", link.PrivacyMode)
	}
}

func (s *Service) decryptQuickLink(link *links.Link) (string, error) {
	plaintext, _, err := crypto.DecryptWithKeyVersion(s.quickLinkKey, link.PayloadCiphertext)
	if err != nil {
		return "", ErrDecryptFailed
	}
	return string(plaintext), nil
}

func (s *Service) RecordEvent(ctx context.Context, linkID string, eventType string) error {
	// Record minimal event (async in production)
	_, err := s.db.Exec(ctx, `
		INSERT INTO link_events (link_id, event_type, occurred_at)
		VALUES ($1, $2, NOW())
	`, linkID, eventType)
	return err
}

func (s *Service) IncrementDailyStats(ctx context.Context, linkID string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO link_daily_stats (link_id, day, click_count)
		VALUES ($1, CURRENT_DATE, 1)
		ON CONFLICT (link_id, day) DO UPDATE SET click_count = link_daily_stats.click_count + 1
	`, linkID)
	return err
}

type ResolveType string

const (
	ResolveTypeRedirect ResolveType = "redirect"
	ResolveTypeE2EE     ResolveType = "e2ee"
)

type ResolveResult struct {
	Type        ResolveType
	Destination string
	Link        *links.Link
	Ciphertext  []byte
	Nonce       []byte
}

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Resolve(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if code == "" {
		platform.RenderError(w, r, http.StatusBadRequest, "missing_code", "Link code is required")
		return
	}

	result, err := h.service.Resolve(r.Context(), code)
	if err != nil {
		switch {
		case errors.Is(err, ErrLinkNotFound):
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case errors.Is(err, ErrLinkDisabled):
			h.renderErrorPage(w, "Link has been disabled")
		case errors.Is(err, ErrLinkExpired):
			h.renderErrorPage(w, "Link has expired")
		case errors.Is(err, ErrMaxUsesExceeded):
			h.renderErrorPage(w, "Link has reached maximum uses")
		default:
			slog.Error("resolve link", "code", code, "error", err)
			platform.RenderError(w, r, http.StatusInternalServerError, "resolve_failed", "Failed to resolve link")
		}
		return
	}

	switch result.Type {
	case ResolveTypeRedirect:
		// Registrar evento en segundo plano; los fallos se loguean.
		go func() {
			ctx := context.Background()
			if err := h.service.RecordEvent(ctx, result.Link.ID, "redirect"); err != nil {
				slog.Error("record redirect event", "link_id", result.Link.ID, "error", err)
			}
			if err := h.service.IncrementDailyStats(ctx, result.Link.ID); err != nil {
				slog.Error("increment daily stats", "link_id", result.Link.ID, "error", err)
			}
			if err := h.service.linkService.IncrementUseCount(ctx, result.Link.Code); err != nil {
				slog.Error("increment use count", "link_id", result.Link.ID, "error", err)
			}
		}()

		w.Header().Set("Location", result.Destination)
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store, private")
		w.WriteHeader(http.StatusFound)

	case ResolveTypeE2EE:
		// PÃ¡gina intermedia servida por la API: el JS externo
		// (/r/assets/decrypt.js) descifra en el navegador con la clave
		// del fragmento. Cumple la CSP estricta (script-src 'self').
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", platform.E2EEPageCSP())
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		if err := e2eeTemplate.Execute(w, map[string]any{
			"Code":       result.Link.Code,
			"Ciphertext": crypto.EncodeBase64Std(result.Ciphertext),
			"Nonce":      crypto.EncodeBase64Std(result.Nonce),
		}); err != nil {
			slog.Error("render e2ee page", "link_id", result.Link.ID, "error", err)
		}
	}
}

func (h *Handler) renderErrorPage(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusGone)
	if err := errorTemplate.Execute(w, map[string]any{"Message": message}); err != nil {
		slog.Error("render error page", "error", err)
	}
}

// DecryptScript sirve el JS de descifrado E2EE embebido.
func (h *Handler) DecryptScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, private")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(decryptJS)
}

// Plantillas y JS embebidos: html/template escapa automáticamente los
// valores del código/ciphertext en atributos, sin concatenación manual.
//
//go:embed templates
var templatesFS embed.FS

var (
	e2eeTemplate  = template.Must(template.ParseFS(templatesFS, "templates/e2ee.html"))
	errorTemplate = template.Must(template.ParseFS(templatesFS, "templates/error.html"))
)

//go:embed templates/decrypt.js
var decryptJS []byte
