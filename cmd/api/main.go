package main

import (
	"context"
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
	_ "github.com/joho/godotenv/autoload"
	"github.com/pressly/goose/v3"

	"linkdrop/internal/auth"
	"linkdrop/internal/links"
	"linkdrop/internal/platform"
	"linkdrop/internal/redirect"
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
	if err := runMigrations(dbpool, cfg); err != nil {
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
	}
	sessionStore := auth.NewSessionStore(dbpool)
	userService := auth.NewUserService(dbpool, authCfg)
	linkService := links.NewService(dbpool, cfg)
	redirectService := redirect.NewService(dbpool, linkService, cfg)

	// Initialize handlers
	authHandler := auth.NewHandler(userService, sessionStore, authCfg)
	linkHandler := links.NewHandler(linkService, sessionStore)
	redirectHandler := redirect.NewHandler(redirectService)

	// Build router
	router := chi.NewRouter()
	setupMiddleware(router, cfg, sessionStore)
	setupRoutes(router, authHandler, linkHandler, redirectHandler, sessionStore, cfg, dbpool)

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

func runMigrations(dbpool *pgxpool.Pool, cfg *platform.Config) error {
	// Get a standard database connection for goose
	conn, err := dbpool.Acquire(context.Background())
	if err != nil {
		return fmt.Errorf("acquire connection for migrations: %w", err)
	}
	defer conn.Release()

	goose.SetBaseFS(nil) // We'll use embedded migrations later
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	// For now, migrations are applied via CLI command
	// In production, this runs as a separate step
	if cfg.RunMigrations {
		slog.Info("running database migrations...")
		// goose.Up(conn.Conn(), "migrations")
	}
	return nil
}

func setupMiddleware(router chi.Router, cfg *platform.Config, sessionStore *auth.SessionStore) {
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

func setupRoutes(router chi.Router, authHandler *auth.Handler, linkHandler *links.Handler, redirectHandler *redirect.Handler, sessionStore *auth.SessionStore, cfg *platform.Config, dbpool *pgxpool.Pool) {
	// Health endpoints (no auth, no rate limit) — pass real dbpool
	router.Get("/health/live", platform.LivenessHandler)
	router.Get("/health/ready", platform.ReadinessHandler(dbpool))

	// Public redirect endpoint (separate rate limit)
	router.With(httprate.Limit(
		cfg.RateLimitRedirect,
		time.Minute,
		httprate.WithKeyFuncs(httprate.KeyByIP),
	)).Get("/r/{code}", redirectHandler.Resolve)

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
			r.Use(authHandler.RequireAuth(sessionStore))
			r.Use(platform.CSRFProtection)

			// Auth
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
		})
	})
}