# LinkDrop

A privacy-first URL shortener with end-to-end encryption support.

## Quick Start

### Prerequisites
- Go 1.22+
- Node.js 20+
- PostgreSQL 16+
- Docker & Docker Compose (optional)

### Local Development

```bash
# Start infrastructure
docker compose up -d db

# Backend
cd linkdrop
cp .env.example .env
go mod download
go run ./cmd/api

# Frontend (separate terminal)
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
├── apps/web/              # React + TypeScript frontend
├── cmd/api/               # Go API entry point
├── cmd/worker/            # Background worker (future)
├── internal/              # Private Go packages
│   ├── auth/              # Authentication & sessions
│   ├── accounts/          # User account management
│   ├── links/             # Link CRUD & business logic
│   ├── redirect/          # Link resolution & redirection
│   ├── crypto/            # Cryptographic operations
│   ├── analytics/         # Minimal analytics
│   ├── abuse/             # Abuse reporting
│   └── platform/          # Shared utilities
├── migrations/            # SQL migrations (goose)
├── deployments/docker/    # Dockerfiles & compose
├── docs/                  # Architecture, threat model, OpenAPI
└── tests/                 # Integration, security, load tests
```

## Features

- **Quick Links**: Server-side encrypted, immediate HTTP redirect
- **Private Links (E2EE)**: Client-side encrypted, zero-knowledge
- **Anonymous creation** with strict rate limits
- **User accounts** with dashboard, vault, and link management
- **Minimal analytics**: aggregated, no PII
- **Abuse reporting** without authentication

## Security

- Argon2id password hashing
- HttpOnly, Secure, SameSite cookies with `__Host-` prefix
- AES-256-GCM for encryption (server and client)
- Content Security Policy on all pages
- Rate limiting at multiple levels
- No secrets in logs, images, or git

## Documentation

- [Architecture](docs/architecture.md)
- [Threat Model](docs/security/threat-model.md)
- [API Specification](docs/openapi.yaml)
- [Privacy Policy](docs/privacy.md)
- [Deployment Guide](docs/deployment.md)
- [Runbooks](docs/runbooks/)

## License

MIT