package platform

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// IsUniqueViolation indica si err es una violación de unicidad de
// PostgreSQL (SQLSTATE 23505), p. ej. email o alias duplicado.
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
