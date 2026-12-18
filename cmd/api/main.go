package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/joho/godotenv/autoload"
	"github.com/pressly/goose/v3"

	"jarlynx/internal/auth"
	"jarlynx/internal/links"
	"jarlynx/internal/platform"
	"jarlynx/internal/redirect"
	"jarlynx/migrations"
)

const (
	shutdownTimeout = 30 * time.Second
)

func main() {
	// Load configuration
	cfg, err := platform.LoadConfig()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// Setup logger
	logger := setupLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	// Database connection pool
	dbpool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to create database pool", "error", err)
		os.Exit(1)
	}
	defer dbpool.Close()

	// Run migrations
	if err := runMigrations(cfg); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	// Initialize services
	authCfg := &auth.Config{
		AppBaseURL:    cfg.AppBaseURL,
		SMTPHost:      cfg.SMTPHost,
		SMTPPort:      cfg.SMTPPort,
		SMTPUsername:  cfg.SMTPUsername,
		SMTPPassword:  cfg.SMTPPassword,
		SMTPFrom:      cfg.SMTPFrom,
		SMTPTLS:       cfg.SMTPTLS,
		TokenExpiry:   24 * time.Hour,
		RateLimitAuth: cfg.RateLimitAuthStrict,
		AdminEmail:    cfg.AdminEmail,
	}
	sessionStore := auth.NewSessionStore(dbpool)
	var mailer platform.Mailer = platform.LogMailer{}
	if cfg.SMTPHost != "" {
		mailer = platform.NewSMTPMailer(cfg)
		slog.Info("smtp mailer enabled", "host", cfg.SMTPHost, "port", cfg.SMTPPort, "tls", cfg.SMTPTLS)
	}
	userService := auth.NewUserService(dbpool, authCfg, mailer)
	linkService := links.NewService(dbpool, cfg)
	redirectService := redirect.NewService(dbpool, linkService, cfg)

	// Initialize handlers
	authHandler := auth.NewHandler(userService, sessionStore, authCfg)
	linkHandler := links.NewHandler(linkService, cfg.AppBaseURL)
	redirectHandler := redirect.NewHandler(redirectService)

	// Build router
	router := chi.NewRouter()
	setupMiddleware(router, cfg)
	setupRoutes(router, authHandler, linkHandler, redirectHandler, cfg, dbpool)

	// HTTP Server
	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("starting server", "port", cfg.Port, "env", cfg.AppEnv)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("forced shutdown", "error", err)
	} else {
		slog.Info("server stopped gracefully")
	}
}

func setupLogger(level, format string) *slog.Logger {
	var handler slog.Handler
	opts := &slog.HandlerOptions{
		Level: parseLogLevel(level),
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// Remove sensitive data from logs
			if a.Key == "password" || a.Key == "token" || a.Key == "secret" || a.Key == "key" || a.Key == "fragment" {
				return slog.Attr{Key: a.Key, Value: slog.StringValue("[REDACTED]")}
			}
			return a
		},
	}

	if format == "json" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	return slog.New(handler)
}

func parseLogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// runMigrations aplica las migraciones SQL embebidas (migrations.FS) cuando
// RUN_MIGRATIONS=true. En producción (Coolify) se activa siempre para que un
// despliegue nuevo cree el esquema sin pasos manuales. goose.Up es idempotente:
// solo aplica las migraciones pendientes.
func runMigrations(cfg *platform.Config) error {
	if !cfg.RunMigrations {
		return nil
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open database for migrations: %w", err)
	}
	defer db.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	slog.Info("running database migrations...")
	if err := goose.Up(db, "."); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}
	slog.Info("database migrations applied")
	return nil
}

func setupMiddleware(router chi.Router, cfg *platform.Config) {
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(platform.StructuredLogger)
	router.Use(platform.SecurityHeaders)
	router.Use(middleware.Timeout(30 * time.Second))

	// Rate limiting
	router.Use(httprate.Limit(
		cfg.RateLimitAnonymous,
		time.Minute,
		httprate.WithKeyFuncs(httprate.KeyByIP, httprate.KeyByEndpoint),
		httprate.WithLimitHandler(platform.RateLimitExceededHandler),
	))
}

func setupRoutes(router chi.Router, authHandler *auth.Handler, linkHandler *links.Handler, redirectHandler *redirect.Handler, cfg *platform.Config, dbpool *pgxpool.Pool) {
	// Health endpoints (no auth, no rate limit) — pass real dbpool
	router.Get("/health/live", platform.LivenessHandler)
	router.Get("/health/ready", platform.ReadinessHandler(dbpool))

	// Public redirect endpoints (separate rate limit). El JS de
	// descifrado E2EE se sirve como asset: /r/assets/decrypt.js
	// (chi resuelve el segmento estático antes que {code}).
	redirectGroup := router.With(httprate.Limit(
		cfg.RateLimitRedirect,
		time.Minute,
		httprate.WithKeyFuncs(httprate.KeyByIP),
	))
	redirectGroup.Get("/r/assets/decrypt.js", redirectHandler.DecryptScript)
	redirectGroup.Get("/r/{code}", redirectHandler.Resolve)

	// API v1
	router.Route("/api/v1", func(r chi.Router) {
		// Public endpoints (stricter rate limit)
		r.With(httprate.Limit(
			cfg.RateLimitAuthStrict,
			time.Minute,
			httprate.WithKeyFuncs(httprate.KeyByIP),
		)).Group(func(r chi.Router) {
			r.Post("/auth/register", authHandler.Register)
			r.Post("/auth/login", authHandler.Login)
			r.Post("/auth/verify-email", authHandler.VerifyEmail)
			r.Post("/auth/password/forgot", authHandler.ForgotPassword)
			r.Post("/auth/password/reset", authHandler.ResetPassword)
			r.Post("/abuse-reports", authHandler.CreateAbuseReport)
		})

		// E2EE ciphertext retrieval (public but rate limited)
		r.With(httprate.Limit(
			cfg.RateLimitCiphertext,
			time.Minute,
			httprate.WithKeyFuncs(httprate.KeyByIP),
		)).Get("/public-links/{code}/ciphertext", linkHandler.GetCiphertext)

		// Protected endpoints (require authentication)
		r.Group(func(r chi.Router) {
			r.Use(authHandler.RequireAuth())
			r.Use(platform.CSRFProtection)

			// Auth
			r.Post("/auth/change-password", authHandler.ChangePassword)
			r.Post("/auth/logout", authHandler.Logout)
			r.Post("/auth/logout-all", authHandler.LogoutAll)
			r.Get("/auth/me", authHandler.Me)

			// Links
			r.Post("/links", linkHandler.Create)
			r.Get("/links", linkHandler.List)
			r.Get("/links/{linkId}", linkHandler.Get)
			r.Patch("/links/{linkId}", linkHandler.Update)
			r.Delete("/links/{linkId}", linkHandler.Delete)
			r.Post("/links/{linkId}/disable", linkHandler.Disable)
			r.Post("/links/{linkId}/enable", linkHandler.Enable)
			r.Get("/links/{linkId}/stats", linkHandler.Stats)

			// Admin / moderation (role: admin only).
			r.Group(func(r chi.Router) {
				r.Use(authHandler.RequireAdmin)

				r.Get("/admin/abuse-reports", authHandler.ListAbuseReports)
				r.Patch("/admin/abuse-reports/{reportId}", authHandler.UpdateAbuseReport)
				r.Post("/admin/links/{linkId}/disable", authHandler.DisableLink)
				r.Get("/admin/users", authHandler.ListUsers)
				r.Patch("/admin/users/{userId}", authHandler.UpdateUserStatus)
			})
		})
	})
}
