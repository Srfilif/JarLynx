-- +goose Up
-- Rol de usuario para moderación: 'user' por defecto, 'admin' para operar
-- la consola de administración (reportes de abuso, suspensiones).
ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user'
    CHECK (role IN ('user', 'admin'));

-- +goose Down
ALTER TABLE users DROP COLUMN role;
