# LinkDrop Deployment Guide

**Version:** 1.0  
**Target:** Coolify (Docker Compose)  
**Related:** [Architecture](architecture.md), [Runbooks](runbooks/)

---

## 1. Prerequisites

- Coolify instance (v4+) with Docker Swarm or standalone Docker
- Domain with DNS control (A/AAAA + CNAME)
- PostgreSQL 16+ (managed or self-hosted)
- SMTP server for transactional emails
- Object storage for backups (S3-compatible) — optional but recommended

---

## 2. Repository Structure for Deployment

```
linkdrop/
├── deployments/
│   └── docker/
│       ├── Dockerfile.api
│       ├── Dockerfile.web
│       ├── nginx.conf
│       └── docker-compose.prod.yml
├── Dockerfile              # Multi-service build (optional)
├── compose.yaml            # Local development
└── .env.example            # Template for environment variables
```

---

## 3. Environment Variables

### 3.1 Required (All Environments)

```bash
# Application
APP_ENV=production
APP_BASE_URL=https://linkdrop.example.com
PORT=8080

# Database
DATABASE_URL=postgres://user:pass@host:5432/linkdrop?sslmode=require

# Session (32+ bytes, base64 or hex)
SESSION_SECRET=base64:xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx

# Quick Link Encryption (32 bytes = 256 bits, base64)
QUICK_LINK_ENCRYPTION_KEY=base64:xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
QUICK_LINK_KEY_VERSION=v1

# Rate Limiting (requests per window)
RATE_LIMIT_ANONYMOUS=10/minute
RATE_LIMIT_AUTHENTICATED=100/minute
RATE_LIMIT_AUTH_STRICT=5/minute
RATE_LIMIT_CIPHERTEXT=30/minute
RATE_LIMIT_ABUSE=3/hour

# Logging
LOG_LEVEL=info
LOG_FORMAT=json

# Trusted Proxies (CIDR notation, comma-separated)
TRUSTED_PROXY_CIDRS=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
```

### 3.2 Email (Required for Production)

```bash
SMTP_HOST=smtp.example.com
SMTP_PORT=587
SMTP_USERNAME=linkdrop@example.com
SMTP_PASSWORD=xxxxxxxx
SMTP_FROM="LinkDrop <noreply@linkdrop.example.com>"
SMTP_TLS=true
```

### 3.3 Optional / Advanced

```bash
# GeoIP for analytics (MaxMind DB path)
GEOIP_DB_PATH=/data/GeoIP2-Country.mmdb

# Backup encryption (age public key)
BACKUP_ENCRYPTION_KEY=age1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx

# Metrics (Prometheus)
METRICS_ENABLED=true
METRICS_PORT=9090

# Sentry (error tracking)
SENTRY_DSN=https://xxx@sentry.io/xxx

# Feature flags
ENABLE_E2EE=true
ENABLE_CUSTOM_ALIASES=false
MAX_ALIAS_LENGTH=32
```

---

## 4. Coolify Setup

### 4.1 Create Project
1. New Project → "Docker Compose"
2. Connect Git repository
3. Set build path to `deployments/docker/docker-compose.prod.yml`

### 4.2 Services

#### `db` (PostgreSQL)
- **Image:** `postgres:16-alpine`
- **Volumes:** `pgdata:/var/lib/postgresql/data`
- **Environment:** `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`
- **Healthcheck:** `pg_isready -U $POSTGRES_USER`
- **Backups:** Coolify scheduled backup → S3

#### `api` (Go Backend)
- **Build:** `context: ../../..` `dockerfile: deployments/docker/Dockerfile.api`
- **Ports:** `8080:8080`
- **Depends on:** `db` (condition: `service_healthy`)
- **Environment:** All variables from Section 3
- **Secrets:** `SESSION_SECRET`, `QUICK_LINK_ENCRYPTION_KEY`, `SMTP_PASSWORD`, `DATABASE_URL`
- **Healthcheck:** `GET /health/ready` (timeout 10s, interval 30s)
- **Deploy:** Rolling update, max 1 replica for MVP

#### `web` (Frontend)
- **Build:** `context: ../../..` `dockerfile: deployments/docker/Dockerfile.web`
- **Ports:** `80:80` (nginx serves static files)
- **Depends on:** `api`
- **Environment:** `VITE_API_BASE_URL=https://api.linkdrop.example.com/api/v1`

#### `worker` (Future)
- Only enable when async jobs exist (email queue, cleanup, etc.)

### 4.3 Proxy / Domains
- **API:** `api.linkdrop.example.com` → `api:8080`
- **Web:** `linkdrop.example.com` → `web:80`
- **Redirect:** `r.linkdrop.example.com` → `api:8080` (for `/r/{code}`)
- **SSL:** Let's Encrypt (Coolify auto)
- **Headers:** Coolify adds security headers; verify in nginx.conf

### 4.4 Secrets Management
- Use Coolify **Environment Variables** (encrypted at rest)
- Mark sensitive vars as **Secret** (hidden in UI)
- Never commit `.env` to git

---

## 5. Dockerfiles

### 5.1 `deployments/docker/Dockerfile.api`

```dockerfile
# Build stage
FROM golang:1.22-alpine AS builder
WORKDIR /app

# Install build deps
RUN apk add --no-cache git make

# Cache dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY . .

# Build static binary
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w -extldflags=-static" \
    -o /linkdrop-api ./cmd/api

# Final stage
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata

# Non-root user
RUN addgroup -g 1000 linkdrop && \
    adduser -D -u 1000 -G linkdrop linkdrop

WORKDIR /app
COPY --from=builder /linkdrop-api /app/linkdrop-api
COPY --from=builder /app/migrations /app/migrations

USER linkdrop

EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD wget -qO- http://localhost:8080/health/ready | grep -q '"status":"ok"'

ENTRYPOINT ["/app/linkdrop-api"]
```

### 5.2 `deployments/docker/Dockerfile.web`

```dockerfile
# Build stage
FROM node:20-alpine AS builder
WORKDIR /app

COPY apps/web/package*.json ./
RUN npm ci

COPY apps/web/ ./
RUN npm run build

# Final stage - nginx
FROM nginx:alpine
COPY --from=builder /app/dist /usr/share/nginx/html
COPY deployments/docker/nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -qO- http://localhost/health || exit 1
```

### 5.3 `deployments/docker/nginx.conf`

```nginx
server {
    listen 80;
    server_name _;
    root /usr/share/nginx/html;
    index index.html;

    # Security headers
    add_header X-Content-Type-Options nosniff;
    add_header X-Frame-Options DENY;
    add_header Referrer-Policy no-referrer;
    add_header Content-Security-Policy "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self' https://api.linkdrop.example.com; frame-ancestors 'none'; base-uri 'self'; form-action 'self'";

    # SPA routing
    location / {
        try_files $uri $uri/ /index.html;
    }

    # API proxy (if not using separate domain)
    location /api/ {
        proxy_pass http://api:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # Health
    location /health {
        return 200 "ok\n";
        add_header Content-Type text/plain;
    }

    # Caching for static assets
    location ~* \.(js|css|png|jpg|jpeg|gif|ico|svg|woff|woff2)$ {
        expires 1y;
        add_header Cache-Control "public, immutable";
    }

    # No caching for HTML
    location ~* \.html$ {
        expires -1;
        add_header Cache-Control "no-store, no-cache, must-revalidate";
    }
}
```

### 5.4 `deployments/docker/docker-compose.prod.yml`

```yaml
version: '3.8'

services:
  db:
    image: postgres:16-alpine
    environment:
      POSTGRES_DB: linkdrop
      POSTGRES_USER: linkdrop
      POSTGRES_PASSWORD_FILE: /run/secrets/db_password
    volumes:
      - pgdata:/var/lib/postgresql/data
    secrets:
      - db_password
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U linkdrop"]
      interval: 10s
      timeout: 5s
      retries: 5

  api:
    build:
      context: ../..
      dockerfile: deployments/docker/Dockerfile.api
    environment:
      APP_ENV: production
      APP_BASE_URL: https://api.linkdrop.example.com
      PORT: "8080"
      DATABASE_URL: postgres://linkdrop:{{DB_PASSWORD}}@db:5432/linkdrop?sslmode=disable
      SESSION_SECRET_FILE: /run/secrets/session_secret
      QUICK_LINK_ENCRYPTION_KEY_FILE: /run/secrets/quick_link_key
      QUICK_LINK_KEY_VERSION: v1
      RATE_LIMIT_ANONYMOUS: "10/minute"
      RATE_LIMIT_AUTHENTICATED: "100/minute"
      RATE_LIMIT_AUTH_STRICT: "5/minute"
      RATE_LIMIT_CIPHERTEXT: "30/minute"
      RATE_LIMIT_ABUSE: "3/hour"
      LOG_LEVEL: info
      LOG_FORMAT: json
      TRUSTED_PROXY_CIDRS: "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"
      SMTP_HOST: smtp.example.com
      SMTP_PORT: "587"
      SMTP_USERNAME: linkdrop@example.com
      SMTP_PASSWORD_FILE: /run/secrets/smtp_password
      SMTP_FROM: "LinkDrop <noreply@linkdrop.example.com>"
      SMTP_TLS: "true"
    secrets:
      - db_password
      - session_secret
      - quick_link_key
      - smtp_password
    depends_on:
      db:
        condition: service_healthy
    deploy:
      replicas: 1
      update_config:
        parallelism: 1
        delay: 10s
        order: start-first
      restart_policy:
        condition: on-failure

  web:
    build:
      context: ../..
      dockerfile: deployments/docker/Dockerfile.web
    environment:
      VITE_API_BASE_URL: https://api.linkdrop.example.com/api/v1
    depends_on:
      - api

volumes:
  pgdata:

secrets:
  db_password:
    external: true
  session_secret:
    external: true
  quick_link_key:
    external: true
  smtp_password:
    external: true
```

---

## 6. Database Migrations

### 6.1 Apply on Deploy
```bash
# In Coolify "Deploy Command" for api service:
/app/linkdrop-api migrate up
```
Or use a separate init container.

### 6.2 Migration Tool
Use `goose` (installed in builder stage, binary copied):
```go
// internal/platform/migrate.go
func Migrate(databaseURL string) error {
    // Embedded migrations via go:embed
}
```

### 6.3 Rollback Procedure
1. Coolify → Deployments → Previous version → Redeploy
2. If migration already applied: manual `goose down` via `docker exec`
3. Point-in-time recovery (PITR) from PostgreSQL backup if data corrupted

---

## 7. Backups & Disaster Recovery

### 7.1 Automated Backups (Coolify)
- Schedule: Daily 03:00 UTC
- Retention: 30 daily, 12 weekly, 12 monthly
- Destination: S3-compatible (encrypted)
- Encryption: `age` with public key, private key offline

### 7.2 Restore Test (Quarterly)
1. Create test Coolify project
2. Restore latest backup to test DB
3. Deploy API against test DB
4. Run smoke tests (`/health/ready`, create/link/redirect)
5. Document RTO/RPO

### 7.3 RTO/RPO Targets (MVP)
- **RPO:** 24 hours (daily backup)
- **RTO:** < 2 hours (manual restore + deploy)

---

## 8. Monitoring & Alerting

### 8.1 Health Endpoints
- `GET /health/live` — Process alive (k8s liveness)
- `GET /health/ready` — DB reachable, migrations applied (k8s readiness)

### 8.2 Key Metrics (Prometheus)
| Metric | Type | Alert Threshold |
|--------|------|-----------------|
| `http_requests_total` | Counter | — |
| `http_request_duration_seconds` | Histogram | p99 > 500ms |
| `link_redirects_total` | Counter | — |
| `link_creates_total` | Counter | — |
| `rate_limit_exceeded_total` | Counter | > 100/min |
| `db_connections_active` | Gauge | > 80% pool |
| `session_count` | Gauge | — |

### 8.3 Log Aggregation
- JSON logs to stdout → Coolify/Loki
- Structured fields: `level`, `msg`, `request_id`, `user_id`, `link_id`, `duration_ms`
- **Never** log: passwords, tokens, keys, destinations, fragments

---

## 9. Incident Response Runbooks

See `docs/runbooks/`:
- `database-down.md`
- `high-error-rate.md`
- `rate-limit-exhausted.md`
- `secret-rotation.md`
- `backup-restore.md`

---

## 10. Secret Rotation Procedure

### 10.1 Session Secret
1. Generate new 32-byte secret
2. Add as `SESSION_SECRET_NEW` in Coolify
3. Deploy — API reads both old + new for validation, issues new with new
4. After session TTL (24h), remove old
5. Update `SESSION_SECRET` to new value

### 10.2 Quick Link Encryption Key
1. Generate new key, increment `QUICK_LINK_KEY_VERSION` (v2)
2. Add new key as `QUICK_LINK_ENCRYPTION_KEY_V2`
3. Deploy — API encrypts new links with v2, decrypts both v1/v2
4. Background job: re-encrypt v1 links to v2 (optional)
5. After re-encryption, remove v1 key

### 10.3 Database Password
1. Generate new password in PostgreSQL
2. Update Coolify secret `db_password`
3. Rolling restart API (zero-downtime with pool)

---

## 11. Scaling Considerations (Post-MVP)

| Component | Trigger | Action |
|-----------|---------|--------|
| API CPU > 70% | Sustained 10m | Horizontal scale (add replicas) |
| DB connections > 80% | Sustained | Increase pool, add read replica |
| Redirect latency p99 > 1s | Sustained | Redis cache for hot codes |
| Rate limit hits > 1000/min | Attack | WAF rule, increase limits |

**Redis** only when:
- Distributed rate limiting needed (multiple API replicas)
- Hot link caching proven beneficial
- Async job queue required

---

## 12. Local Development with Docker Compose

```bash
# From linkdrop/
docker compose -f compose.yaml up -d

# Services:
# - db: localhost:5432
# - api: localhost:8080
# - web: localhost:3000 (Vite dev server)
# - mailhog: localhost:8025 (email testing)

# Run migrations
go run ./cmd/api migrate up

# View logs
docker compose logs -f api
```

`compose.yaml` includes hot-reload for both API (Air) and frontend (Vite).

---

## 13. Checklist for Production Deploy

- [ ] All secrets configured in Coolify (not in repo)
- [ ] Domain DNS points to Coolify proxy
- [ ] SSL certificates issued (Let's Encrypt)
- [ ] Database backups configured + encryption
- [ ] SMTP tested (receive verification email)
- [ ] Health checks passing (`/health/ready`)
- [ ] Rate limits tuned for expected traffic
- [ ] Log aggregation working
- [ ] Metrics scraping configured
- [ ] Alerting rules created
- [ ] Runbooks reviewed by team
- [ ] Restore test completed (at least once)
- [ ] Security headers verified (securityheaders.com)
- [ ] CSP tested on E2EE intermediate page
- [ ] Referrer-Policy: no-referrer on redirect