// Command jarlynx-worker ejecuta tareas periódicas de limpieza sobre la
// base de datos. Configuración mínima: solo DATABASE_URL y WORKER_INTERVAL.
// No necesita los secretos de la API (hash pepper, sesión, SMTP).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// batchSize limita cada sentencia para no bloquear las tablas con un
// borrado masivo en una sola transacción.
const batchSize = 1000

// softDeleteRetention es el plazo tras el cual un enlace borrado "suave"
// (deleted_at no nulo) se elimina físicamente. Sus eventos y estadísticas
// se borran en cascada; los reportes de abuso conservan su fila (SET NULL).
const softDeleteRetention = 30 * 24 * time.Hour

type cleanupJob struct {
	name string
	sql  string
}

// jobs se ejecutan en orden en cada ciclo. Todos son idempotentes: repetir
// un ciclo no cambia el resultado.
var jobs = []cleanupJob{
	{
		name: "delete expired sessions",
		sql: `DELETE FROM sessions
		      WHERE id IN (SELECT id FROM sessions WHERE expires_at < NOW() LIMIT $1)`,
	},
	{
		name: "delete expired email verification tokens",
		sql: `DELETE FROM email_verification_tokens
		      WHERE id IN (SELECT id FROM email_verification_tokens WHERE expires_at < NOW() LIMIT $1)`,
	},
	{
		name: "delete expired password reset tokens",
		sql: `DELETE FROM password_reset_tokens
		      WHERE id IN (SELECT id FROM password_reset_tokens WHERE expires_at < NOW() LIMIT $1)`,
	},
	{
		name: "expire links past their expiry",
		sql: `UPDATE links
		      SET status = 'expired', updated_at = NOW()
		      WHERE id IN (SELECT id FROM links
		                   WHERE status = 'active' AND expires_at IS NOT NULL AND expires_at < NOW()
		                   LIMIT $1)`,
	},
	{
		name: "hard-delete soft-deleted links past retention",
		sql: fmt.Sprintf(`DELETE FROM links
		      WHERE id IN (SELECT id FROM links
		                   WHERE deleted_at IS NOT NULL AND deleted_at < NOW() - INTERVAL '%s'
		                   LIMIT $1)`, retentionInterval()),
	},
}

func retentionInterval() string {
	// INTERVAL de PostgreSQL acepta "720 hours"; se formatea desde la constante.
	return fmt.Sprintf("%d hours", int(softDeleteRetention.Hours()))
}

// parseInterval lee WORKER_INTERVAL (duración Go, p. ej. "1h", "30m").
// Vacío o inválido devuelve el valor por defecto.
func parseInterval(raw string) time.Duration {
	if raw == "" {
		return time.Hour
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return time.Hour
	}
	return d
}

func runCleanup(ctx context.Context, pool *pgxpool.Pool) {
	for _, job := range jobs {
		var total int64
		for {
			tag, err := pool.Exec(ctx, job.sql, batchSize)
			if err != nil {
				slog.Error("cleanup job failed", "job", job.name, "error", err)
				break
			}
			n := tag.RowsAffected()
			total += n
			if n < batchSize {
				break
			}
		}
		if total > 0 {
			slog.Info("cleanup job done", "job", job.name, "rows", total)
		}
	}
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	interval := parseInterval(os.Getenv("WORKER_INTERVAL"))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		slog.Error("failed to create database pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		slog.Error("failed to ping database", "error", err)
		os.Exit(1)
	}

	slog.Info("worker started", "interval", interval.String())
	runCleanup(ctx, pool)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("worker shutting down")
			return
		case <-ticker.C:
			runCleanup(ctx, pool)
		}
	}
}
