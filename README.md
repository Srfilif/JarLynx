# LinkDrop

A privacy-first URL shortener with end-to-end encryption support.

## Quick Start

### Prerequisites
- Go 1.26+
- Node.js 20+
- PostgreSQL 16+ (o Docker)
- Docker & Docker Compose (opcional, recomendado)

### Local Development (Docker Compose)

```bash
docker compose up -d
# web:    http://localhost:3000
# api:    http://localhost:8080  (/health/ready)
# db:     localhost:5432
# mailhog: http://localhost:8025
```

Las migraciones se aplican automáticamente al arrancar la API en local y
en producción (`RUN_MIGRATIONS=true`).

### Local Development (sin Docker para db)

```bash
docker compose up -d db
cp .env.example .env   # rellena SESSION_SECRET y QUICK_LINK_ENCRYPTION_KEY
go mod download
go run ./cmd/api

# Frontend (terminal aparte)
cd apps/web
npm install
npm run dev
```

### Environment Variables

Copy `.env.example` to `.env` and configure:

```env
APP_ENV=development
APP_BASE_URL=http://localhost:8080
PORT=8080
DATABASE_URL=postgres://linkdrop:linkdrop@localhost:5432/linkdrop?sslmode=disable
SESSION_SECRET=your-32-byte-secret-here
QUICK_LINK_ENCRYPTION_KEY=your-32-byte-base64-key
QUICK_LINK_KEY_VERSION=v1
RATE_LIMIT_ANONYMOUS=10/minute
RATE_LIMIT_AUTHENTICATED=100/minute
LOG_LEVEL=debug
TRUSTED_PROXY_CIDRS=127.0.0.1/32,::1/128
```

## Project Structure

```
linkdrop/
├── apps/web/              # React + TypeScript frontend (Vite)
├── cmd/api/               # Go API entry point (HTTP server + wiring)
├── internal/              # Paquetes privados de Go
│   ├── auth/              # Registro/login, sesiones, cookies, CSRF
│   ├── links/             # CRUD de enlaces, cifrado y validación
│   ├── redirect/          # Resolución /r/{code} y página E2EE
│   ├── crypto/            # AES-256-GCM versionado
│   └── platform/          # Config, middleware, render, health
├── migrations/            # SQL migrations (goose, embebidas en el binario)
├── compose.yaml           # Dev local · docker-compose.prod.yml (Coolify)
├── deployments/docker/    # Dockerfile.api, Dockerfile.web, nginx.conf
└── docs/                  # Arquitectura, threat model, OpenAPI, runbooks
```

Arquitectura modular en capas (handler → service → PostgreSQL vía pgx).
Detalle en [docs/architecture.md](docs/architecture.md).

## Features

- **Quick Links**: destino cifrado en servidor (AES-256-GCM), redirect 302 inmediato
- **Private Links (E2EE)**: destino cifrado en el navegador; el servidor solo guarda ciphertext y la clave viaja en el fragmento `#k=...`
- **Cuentas de usuario** con dashboard, gestión de enlaces y estadísticas agregadas (requiere registro; la creación anónima no está soportada)
- **Analítica mínima**: contadores diarios agregados, sin IP ni user-agent
- **Reporte de abuso** sin autenticación (`POST /api/v1/abuse-reports`)

## Security

- Argon2id password hashing
- HttpOnly, Secure, SameSite cookies with `__Host-` prefix
- AES-256-GCM for encryption (server and client)
- Content Security Policy on all pages
- Rate limiting at multiple levels
- No secrets in logs, images, or git

## Producción (Coolify)

Despliegue con Docker Compose en Coolify usando `docker-compose.prod.yml`:

1. Crea un recurso **Docker Compose** en Coolify desde este repositorio
   (rama `main`, compose path `docker-compose.prod.yml`).
2. Define las variables de entorno de `.env.production.example` en la UI
   de Coolify (las secretas, marcadas como Secret).
3. Asigna tu dominio al servicio `web` (puerto 80). Solo hace falta un
   dominio: nginx proxya `/api/` y `/r/` a la API.
4. Deploy. Las migraciones se aplican solas al arrancar.

Guía completa paso a paso: [docs/COOLIFY.md](docs/COOLIFY.md).

## Documentation

- [Coolify Deployment](docs/COOLIFY.md)
- [Architecture](docs/architecture.md)
- [Threat Model](docs/security/threat-model.md)
- [API Specification](docs/openapi.yaml)
- [Privacy Policy](docs/privacy.md)
- [Runbooks](docs/runbooks/)
- [Security Policy](SECURITY.md)
- [Contributing](CONTRIBUTING.md)

## License

MIT