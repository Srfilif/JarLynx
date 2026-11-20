package redirect

import (
	"context"
	"errors"
	"fmt"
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
			Type:         ResolveTypeRedirect,
			Destination:  destination,
			Link:         link,
		}, nil

	case links.PrivacyModeE2EE:
		// For E2EE, we return the ciphertext for client-side decryption
		// The intermediate page will be served by the handler
		return &ResolveResult{
			Type:        ResolveTypeE2EE,
			Link:        link,
			Ciphertext:  link.PayloadCiphertext,
			Nonce:       link.PayloadNonce,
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
	cfg     *platform.Config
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
		switch err {
		case ErrLinkNotFound:
			platform.RenderError(w, r, http.StatusNotFound, "link_not_found", "Link not found")
		case ErrLinkDisabled:
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(e2eeErrorPage("Link has been disabled")))
		case ErrLinkExpired:
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(e2eeErrorPage("Link has expired")))
		case ErrMaxUsesExceeded:
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(e2eeErrorPage("Link has reached maximum uses")))
		default:
			platform.RenderError(w, r, http.StatusInternalServerError, "resolve_failed", "Failed to resolve link")
		}
		return
	}

	switch result.Type {
	case ResolveTypeRedirect:
		// Record event asynchronously
		go func() {
			ctx := context.Background()
			h.service.RecordEvent(ctx, result.Link.ID, "redirect")
			h.service.IncrementDailyStats(ctx, result.Link.ID)
			h.service.linkService.IncrementUseCount(ctx, result.Link.Code)
		}()

		// Redirect with security headers
		w.Header().Set("Location", result.Destination)
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store, private")
		w.WriteHeader(http.StatusFound)

	case ResolveTypeE2EE:
		// Serve intermediate page for client-side decryption
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", platform.E2EEPageCSP())
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")

		// Prepare data for template
		ciphertextB64 := crypto.EncodeBase64Std(result.Ciphertext)
		nonceB64 := crypto.EncodeBase64Std(result.Nonce)

		html := e2eeIntermediatePage(ciphertextB64, nonceB64, result.Link.Code)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(html))
	}
}

func e2eeIntermediatePage(ciphertext, nonce, code string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>LinkDrop - Private Link</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; 
               display: flex; align-items: center; justify-content: center; min-height: 100vh; 
               background: #f5f5f5; color: #333; padding: 20px; }
        .container { background: white; padding: 40px; border-radius: 8px;
                     box-shadow: 0 2px 10px rgba(0,0,0,0.1); max-width: 400px; width: 100%%; text-align: center; }
        h1 { color: #2563eb; margin-bottom: 16px; font-size: 24px; }
        p { margin-bottom: 24px; line-height: 1.6; color: #666; }
        .loading { display: flex; align-items: center; justify-content: center; gap: 12px; }
        .spinner { width: 24px; height: 24px; border: 3px solid #e5e7eb; border-top-color: #2563eb;
                   border-radius: 50%%; animation: spin 1s linear infinite; }
        @keyframes spin { to { transform: rotate(360deg); } }
        .error { color: #dc2626; display: none; }
        .link-info { background: #f9fafb; padding: 16px; border-radius: 6px; margin-top: 24px; 
                     font-size: 14px; color: #6b7280; text-align: left; }
        .link-info code { background: #e5e7eb; padding: 2px 6px; border-radius: 4px; }
    </style>
</head>
<body>
    <div class="container">
        <h1>🔐 Private Link</h1>
        <p>Decrypting link destination...</p>
        <div class="loading" id="loading">
            <div class="spinner"></div>
            <span>Decrypting with your key</span>
        </div>
        <p class="error" id="error"></p>
        <div class="link-info">
            <strong>Link:</strong> <code>%s</code><br>
            <strong>Mode:</strong> End-to-End Encrypted
        </div>
    </div>

    <script>
        (function() {
            'use strict';
            
            // Get key from URL fragment
            const fragment = window.location.hash.substring(1);
            const params = new URLSearchParams(fragment);
            const keyB64 = params.get('k');
            
            if (!keyB64) {
                showError('Decryption key not found in URL. Please use the full link including the #k=... fragment.');
                return;
            }
            
            // Clean fragment from URL bar (best effort)
            try {
                history.replaceState(null, '', window.location.pathname);
            } catch (e) {
                // Ignore
            }
            
            // Decrypt
            decryptAndNavigate(keyB64, '%s', '%s')
                .catch(err => showError(err.message));
            
            async function decryptAndNavigate(keyB64, ciphertextB64, nonceB64) {
                // Decode base64
                const key = base64ToBytes(keyB64);
                const ciphertext = base64ToBytes(ciphertextB64);
                const nonce = base64ToBytes(nonceB64);
                
                // Import key
                const cryptoKey = await window.crypto.subtle.importKey(
                    'raw', key, { name: 'AES-GCM' }, false, ['decrypt']
                );
                
                // Decrypt
                const plaintext = await window.crypto.subtle.decrypt(
                    { name: 'AES-GCM', iv: nonce },
                    cryptoKey, ciphertext
                );
                
                // Parse decrypted data
                const decoder = new TextDecoder();
                const data = JSON.parse(decoder.decode(plaintext));
                
                // Validate URL
                const url = data.destination;
                if (!url || (!url.startsWith('https://') && !url.startsWith('http://'))) {
                    throw new Error('Invalid destination URL');
                }
                
                // Navigate
                window.location.href = url;
            }
            
            function base64ToBytes(b64) {
                // Handle URL-safe base64 (no padding)
                let str = b64.replace(/-/g, '+').replace(/_/g, '/');
                // Add padding if needed
                switch (str.length %% 4) {
                    case 2: str += '=='; break;
                    case 3: str += '='; break;
                }
                const binary = atob(str);
                const bytes = new Uint8Array(binary.length);
                for (let i = 0; i < binary.length; i++) {
                    bytes[i] = binary.charCodeAt(i);
                }
                return bytes;
            }
            
            function showError(msg) {
                document.getElementById('loading').style.display = 'none';
                const errorEl = document.getElementById('error');
                errorEl.textContent = msg;
                errorEl.style.display = 'block';
            }
        })();
    </script>
</body>
</html>`, code, ciphertext, nonce)
}

func e2eeErrorPage(message string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>LinkDrop - Link Unavailable</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; 
               display: flex; align-items: center; justify-content: center; min-height: 100vh; 
               background: #f5f5f5; color: #333; padding: 20px; }
        .container { background: white; padding: 40px; border-radius: 8px;
                     box-shadow: 0 2px 10px rgba(0,0,0,0.1); max-width: 400px; width: 100%%; text-align: center; }
        h1 { color: #dc2626; margin-bottom: 16px; }
        p { color: #666; line-height: 1.6; }
        a { color: #2563eb; text-decoration: none; }
        a:hover { text-decoration: underline; }
    </style>
</head>
<body>
    <div class="container">
        <h1>Link Unavailable</h1>
        <p>%s</p>
        <p><a href="/">Return to LinkDrop</a></p>
    </div>
</body>
</html>`, message)
}