# LinkDrop Architecture

**Version:** 1.0  
**Status:** Implementation in progress  
**Type:** Public URL shortener with privacy by design  
**Stack:** Go, Chi, PostgreSQL, React, TypeScript, Docker, Coolify

---

## 1. Product Vision

LinkDrop allows any visitor to create short links without registration. Registered users get a dashboard to organize, view, and administer their links. The system offers two distinct privacy modes:

1. **Quick Link**: Immediate HTTP redirect, URL encrypted at rest.
2. **Private Link (E2EE)**: Destination and private metadata encrypted in browser. Server stores only ciphertext, never receives decryption keys.

Analytics are minimal, aggregated, and privacy-respecting.

---

## 2. Technology Stack

### 2.1 Backend
- **Go** (stable version pinned in `go.mod`)
- `net/http` for HTTP server
- **Chi** for routing and middleware groups
- `pgx` + `pgxpool` for PostgreSQL
- Explicit SQL for critical queries and transactions
- **goose** for migrations
- `slog` for structured logging
- `prometheus/client_golang` for metrics (when needed)
- `go test`, `httptest`, integration tests

No heavy ORM by default. Data access queries must be explicit, reviewable, and efficient.

### 2.2 Frontend
- **React** + **TypeScript** (strict mode)
- **Vite** for build/dev
- **Tailwind CSS** for styling
- **React Router** for navigation
- **TanStack Query** for server state
- **React Hook Form** + **Zod** for forms/validation
- **Vitest** + **React Testing Library** for unit tests
- **Playwright** for E2E tests
- **Web Crypto API** for client-side cryptography

### 2.3 Infrastructure
- **PostgreSQL** as primary persistence
- **Docker** for reproducible packaging
- **Coolify** for deployment
- HTTPS mandatory
- Reverse proxy with rate limits and security headers
- **GitHub Actions** for CI
- Automated backups with periodic restore tests

Redis is not required for MVP. May be added for distributed rate limiting, caching, or queues when demonstrably needed.

### 2.4 Dependency Management
- Pin tool and dependency versions
- Commit `go.sum` and frontend lockfile
- Run dependency vulnerability scanning in CI
- Avoid unmaintained or over-privileged dependencies
- Generate dependency inventory and retain audit results

---

## 3. Threat Model & Privacy Guarantees

### 3.1 Assets to Protect
- Destination URLs
- Cryptographic keys
- Credentials and sessions
- Private link configuration
- Account data
- Recovery codes
- Metadata and statistics
- Link integrity and permissions
- Service availability

### 3.2 Adversaries Considered
1. Visitor accessing another's links
2. Malicious authenticated user
3. Automated link/request creation
4. Database copy theft
5. Session theft
6. Curious/malicious infrastructure admin
7. Dependency vulnerability
8. Server or served JavaScript compromise
9. User device/extension compromise

### 3.3 Quick Link: Encryption at Rest
Destination encrypted with server-managed key stored outside database.

**Guarantees:**
- Isolated DB copy doesn't reveal destinations
- Key not stored with ciphertext
- Admin permissions checked in backend

**Limitations:**
- Server can decrypt destination
- Server knows destination during redirect
- Server/key compromise reveals destinations
- No confidentiality vs service operator

### 3.4 Private Link: E2EE
Browser encrypts destination and private metadata before sending. Server receives only ciphertext and essential operational metadata.

**Guarantees:**
- Server doesn't need decryption key
- DB copy can't recover destination without key
- API never receives destination in plaintext
- Private read/edit operations happen client-side

**Limitations:**
- Short code, link existence, operational state visible
- Server knows access timing, can count requests
- Server observes IPs and HTTP headers (minimized)
- Server can't verify E2EE destination safety without client disclosure
- E2EE doesn't protect against device malware, privileged extensions, or compromised client
- Malicious web server could serve modified JS to steal keys

**We do not claim** LinkDrop is completely anonymous or that admins can never access any information. Guarantees limited to effectively encrypted data and documented threat model.

### 3.5 Visibility Matrix

| Data | Quick Link | Private Link E2EE |
|------|------------|-------------------|
| Short code | Server visible | Server visible |
| Destination URL | Server decryptable | Encrypted from server |
| Decryption key | N/A (server) | Client only |
| Link existence | Visible | Visible |
| Operational expiry | Visible | Visible if server-enforced |
| Active/inactive state | Visible | Visible |
| Name, tags, private notes | Per design/permissions | Client-encrypted |
| Aggregated access count | Available | Available |
| Request IP | Potentially in infra | Potentially in infra |
| Destination in server logs | **Forbidden** | **Forbidden** |

### 3.6 Documented Threat Model
Maintain `docs/security/threat-model.md` with:
- Asset
- Adversary
- Attack vector
- Impact
- Mitigation
- Residual risk
- Verification test

Privacy decisions not complete until tests exist and E2EE design reviewed.

---

## 4. Functional Architecture

### 4.1 Components

#### Frontend
- Registration & login
- Link creation
- Own link administration
- Private Link encryption/decryption
- Aggregated analytics visualization
- Local key & E2EE recovery management

#### Go API
- Authentication & sessions
- Authorization & resource isolation
- Short code generation
- Persistence & queries
- Rate limiting
- Expiration & usage limit enforcement
- Quick Link at-rest encryption
- Minimal event collection

#### Link Resolution
**Quick Link:**
1. Receive code
2. Find active link
3. Check expiry & limits
4. Decrypt destination with server key
5. Record minimal event
6. Return HTTP redirect

**Private Link:**
1. Receive code
2. Serve intermediate trust page
3. Client fetches ciphertext
4. Browser uses key from URL fragment
5. Client decrypts & validates destination
6. Browser navigates to destination

E2EE key never sent to ciphertext retrieval endpoint or API calls.

#### PostgreSQL
Stores:
- Accounts & sessions
- Link codes
- Encrypted data
- Minimal operational config
- Aggregated events
- Abuse & audit logs (minimized)

### 4.2 Architectural Style
**Modular monolith** with clear boundaries between:
- `auth`
- `accounts`
- `links`
- `redirect`
- `crypto`
- `analytics`
- `abuse`
- `platform`

No internal HTTP service communication if a module call suffices.

### 4.3 Creation Flow

**Quick Link:**
1. Validate URL
2. Generate cryptographically random code
3. Encrypt destination in backend
4. Persist ciphertext & metadata
5. Return short link

**Private Link:**
1. Generate random code (client or server)
2. Generate content key in client
3. Encrypt destination & private metadata
4. Send code & ciphertext to server
5. Persist ciphertext
6. Build link with key in fragment
7. Show link to user

Key must never appear in request body, query params, logs, or analytics.

---

## 5. Short Codes & Redirects

### 5.1 Codes
- Minimum 128 bits entropy for random codes
- Base62 or equivalent encoding
- Cryptographically secure generator
- Not derived from sequential ID
- `UNIQUE` constraint in database
- Bounded retry for collisions
- Limit custom alias attempts

Security depends on entropy, not just visual length.

### 5.2 Quick Link Redirects
- HTTP 302 by default
- No 301 (caches permanently)
- Disable shared cache storage of redirect responses
- No destination from redirect request params
- No open proxy via redirect path
- Validate allowed scheme (initially `https`, optionally `http`)
- Reject `javascript:`, `data:`, `file:`, `ftp:`, unknown schemes
- No auto-resolve/fetch destination on creation
- Add `Referrer-Policy: no-referrer` and security headers

### 5.3 E2EE Redirects
Intermediate page must:
- Have strict CSP
- Load no third-party scripts, images, fonts, analytics
- Not transmit fragment to APIs
- Not write fragment to logs
- Avoid including keys in error reports
- Validate decrypted URL scheme before navigation
- Show clear errors when key missing or ciphertext invalid

Server knows code and serves ciphertext, but cannot produce valid destination without client key.

---

## 6. Cryptographic Design

### 6.1 Principles
- Standardized primitives only
- No custom algorithms
- Separate auth, data encryption, at-rest encryption keys
- Unique nonces where required
- Version ciphertext format
- No unsafe key/nonce reuse
- Define rotation, recovery, deletion
- Review crypto dependencies and client code

### 6.2 Quick Link (At-Rest)
- **AES-256-GCM**
- 256-bit random keys
- 96-bit random nonce per encryption
- Keys via env secrets or key manager
- Per-environment key separation
- Key versioning in ciphertext
- Documented rotation

Format: `version | key_id | nonce | ciphertext | auth_tag`

Nonce not secret. Never reuse with same AES-GCM key.

Production: prefer external key manager. Small deployment: secure mounted secret with explicit rotation/recovery plan.

### 6.3 Private Link E2EE
Client generates random 256-bit content key, encrypts private data object using AES-256-GCM via Web Crypto API.

**Private Data Object:**
- Destination URL
- Optional title
- Optional description
- Tags
- Private configuration
- Private expiry (when not server-enforced)
- Format version

**Ciphertext Format:**
`format_version | nonce | ciphertext`

Nonce unique per encryption with same key. New content key per link recommended; new key or nonce per content update.

### 6.4 Keys in Fragment
Format: `https://ld.example/r/AbC123#k=BASE64URL_KEY`

Browser doesn't send fragment in initial HTTP request. However, fragment exposed to browser, extensions, screenshots, link recipients.

**Requirements:**
- Base64URL encode key without padding
- Don't use fragment as persistent user key storage
- Remove/replace fragment from address bar after reading (when viable), keeping in memory
- Don't log `location.href` in analytics
- Don't send fragment to any server
- `Referrer-Policy: no-referrer`
- No third-party scripts on intermediate page
- Don't store key in `localStorage`
- Don't reuse key across links

Removing fragment from bar doesn't guarantee erasing all browser history/extension traces. Document this limitation.

### 6.5 Account Vault Encryption
For registered users to manage E2EE links:

1. Generate random vault key
2. Encrypt in client under password-derived wrapping key or recovery mechanism
3. Store only wrapped vault key + parameters
4. Decrypt vault client-side after valid auth
5. Decrypt names, notes, private configs locally

Login password must not be used directly as encryption key.

If using password-based KDF: audit Argon2id implementation for client, document parameters. Server never receives vault password or derived key.

Login and encryption are distinct: authenticating a person doesn't automatically reveal E2EE key.

### 6.6 Recovery
Offer one-time randomly generated recovery key.

- Store only wrapped recovery key if needed
- Support cannot decrypt content
- Warn: losing all keys may make links unrecoverable
- Don't claim email recovery restores E2EE content if server lacks keys
- Test recovery procedure in clean browser

### 6.7 Fundamental E2EE Web Limitation
If operator controls delivered JavaScript, they can modify it to exfiltrate keys. Thus web E2EE depends on client integrity and origin security.

**Product Promise:** Server doesn't need or store decryption keys, doesn't receive destination in plaintext via API. **Not claiming** operator incapable of attacking client via malicious web code.

---

## 7. PostgreSQL Data Model

### 7.1 Conventions
- Internal IDs: UUID
- Timestamps: UTC via `TIMESTAMPTZ`
- DB constraints + Go validations
- Indexes per real queries
- Soft delete only when concretely needed
- No unnecessary visitor data

### 7.2 Table `users`
| Column | Type | Constraints |
|--------|------|-------------|
| `id` | UUID | PRIMARY KEY |
| `email_normalized` | TEXT | UNIQUE NOT NULL |
| `password_hash` | TEXT | NOT NULL |
| `email_verified_at` | TIMESTAMPTZ | NULL |
| `status` | TEXT | NOT NULL |
| `created_at` | TIMESTAMPTZ | NOT NULL |
| `updated_at` | TIMESTAMPTZ | NOT NULL |

Password hash: Argon2id with maintained, reviewable parameters. No plaintext passwords.

### 7.3 Table `sessions`
| Column | Type | Constraints |
|--------|------|-------------|
| `id` | UUID | PRIMARY KEY |
| `user_id` | UUID | NOT NULL REFERENCES users(id) |
| `token_hash` | BYTEA | UNIQUE NOT NULL |
| `created_at` | TIMESTAMPTZ | NOT NULL |
| `expires_at` | TIMESTAMPTZ | NOT NULL |
| `last_seen_at` | TIMESTAMPTZ | NULL |
| `revoked_at` | TIMESTAMPTZ | NULL |

Browser gets random session token. PostgreSQL stores hash, not plaintext token.

### 7.4 Table `links`
| Column | Type | Constraints |
|--------|------|-------------|
| `id` | UUID | PRIMARY KEY |
| `code` | TEXT | UNIQUE NOT NULL |
| `owner_user_id` | UUID | NULL REFERENCES users(id) |
| `privacy_mode` | TEXT | NOT NULL CHECK ('quick','e2ee') |
| `payload_ciphertext` | BYTEA | NOT NULL |
| `payload_nonce` | BYTEA | NOT NULL |
| `encryption_key_version` | TEXT | NULL |
| `status` | TEXT | NOT NULL |
| `expires_at` | TIMESTAMPTZ | NULL |
| `max_uses` | BIGINT | NULL |
| `use_count` | BIGINT | NOT NULL DEFAULT 0 |
| `created_at` | TIMESTAMPTZ | NOT NULL |
| `updated_at` | TIMESTAMPTZ | NOT NULL |
| `deleted_at` | TIMESTAMPTZ | NULL |

Constraints:
- `privacy_mode` ∈ {quick, e2ee}
- `status` ∈ defined states
- `max_uses` > 0 when not null
- `use_count` ≥ 0
- Crypto fields consistent with mode
- Codes valid format

Quick Link: `payload_ciphertext` = server-encrypted destination. E2EE: client-encrypted private object.

`payload_nonce` may be integrated in versioned binary envelope; don't store two ways without explicit spec.

Never store E2EE destination plaintext, or E2EE tags/notes unencrypted.

### 7.5 Table `link_events`
| Column | Type | Constraints |
|--------|------|-------------|
| `id` | BIGINT | GENERATED ALWAYS AS IDENTITY PRIMARY KEY |
| `link_id` | UUID | NOT NULL REFERENCES links(id) |
| `event_type` | TEXT | NOT NULL |
| `occurred_at` | TIMESTAMPTZ | NOT NULL |
| `country_code` | TEXT | NULL (if reliable source & policy allows) |
| `referrer_category` | TEXT | NULL |
| `device_category` | TEXT | NULL |

No full IP, full user-agent, or full referrer URLs.

E2EE events must not contain key or destination. Only usage metrics.

Short retention policy with automatic cleanup.

### 7.6 Table `link_daily_stats`
| Column | Type | Constraints |
|--------|------|-------------|
| `link_id` | UUID | NOT NULL REFERENCES links(id) |
| `day` | DATE | NOT NULL |
| `click_count` | BIGINT | NOT NULL DEFAULT 0 |
| **PK** | **(link_id, day)** | |

Atomic counter updates. If high spikes needed, add queue or post-aggregation.

### 7.7 Table `abuse_reports`
| Column | Type | Constraints |
|--------|------|-------------|
| `id` | UUID | PRIMARY KEY |
| `link_id` | UUID | NULL REFERENCES links(id) |
| `category` | TEXT | NOT NULL |
| `reporter_contact` | TEXT | NULL |
| `status` | TEXT | NOT NULL |
| `created_at` | TIMESTAMPTZ | NOT NULL |
| `resolved_at` | TIMESTAMPTZ | NULL |

Avoid storing additional report content unless necessary.

### 7.8 Table `user_vaults`
| Column | Type | Constraints |
|--------|------|-------------|
| `user_id` | UUID | PRIMARY KEY REFERENCES users(id) |
| `vault_format_version` | INTEGER | NOT NULL |
| `wrapped_vault_key` | BYTEA | NOT NULL |
| `wrap_nonce` | BYTEA | NOT NULL |
| `kdf_algorithm` | TEXT | NOT NULL |
| `kdf_salt` | BYTEA | NOT NULL |
| `kdf_parameters` | JSONB | NOT NULL |
| `recovery_wrapped_key` | BYTEA | NULL |
| `created_at` | TIMESTAMPTZ | NOT NULL |
| `updated_at` | TIMESTAMPTZ | NOT NULL |

Validate KDF parameters against allowed limits to prevent resource exhaustion. Server never receives plaintext vault key.

### 7.9 Indexes
- `UNIQUE (code)` on `links`
- `INDEX (owner_user_id, created_at DESC)` on `links`
- `INDEX (status, expires_at)` on `links` for maintenance
- `INDEX (link_id, occurred_at DESC)` on `link_events`
- `INDEX (occurred_at)` on `link_events` for retention
- `INDEX (expires_at)` on `sessions`

Partial indexes when improving real queries. Avoid duplicate indexes.

### 7.10 Isolation
All administrative link queries must filter by authenticated owner.

Authorization not based solely on UUID existence or guessability.

Evaluate Row-Level Security as additional defense, not substitute for correct app-level authorization.

---

## 8. API Contract

**Prefix:** `/api/v1`

**Error Format:**
- `400` invalid input
- `401` unauthenticated
- `403` forbidden (when appropriate)
- `404` not found/not accessible (avoid leakage)
- `409` alias/state conflict
- `413` payload too large
- `422` business rule violation
- `429` rate limited
- `500` generic internal error

All errors include request ID. No stack traces, keys, or internal info.

### 8.1 Authentication
- `POST /api/v1/auth/register`
- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `POST /api/v1/auth/logout-all`
- `GET /api/v1/auth/me`
- `POST /api/v1/auth/verify-email`
- `POST /api/v1/auth/password/forgot`
- `POST /api/v1/auth/password/reset`

CSRF protection for mutable ops with session cookies. Password recovery doesn't grant automatic E2EE vault access.

### 8.2 Links
- `POST /api/v1/links`
- `GET /api/v1/links`
- `GET /api/v1/links/{linkId}`
- `PATCH /api/v1/links/{linkId}`
- `DELETE /api/v1/links/{linkId}`
- `POST /api/v1/links/{linkId}/disable`
- `POST /api/v1/links/{linkId}/enable`
- `GET /api/v1/links/{linkId}/stats`

Every read/modify operation checks ownership and permissions.

### 8.3 Redirects
- `GET /r/{code}`

Resolves Quick Links or serves E2EE intermediate page per mode.

No `?url=` parameter allowing arbitrary redirection.

### 8.4 E2EE Ciphertext Retrieval
- `GET /api/v1/public-links/{code}/ciphertext`

Returns only encrypted payload and essential operational metadata.

No auth for public links, but rate limited. Never returns link key.

### 8.5 Abuse Reports
- `POST /api/v1/abuse-reports`

No account required. Validation, limits, spam protection.

### 8.6 Health
- `GET /health/live` - process responds
- `GET /health/ready` - critical dependencies OK (no config/creds leakage)

### 8.7 OpenAPI
Maintain `docs/openapi.yaml` (OpenAPI 3.1) documenting:
- Methods, paths, schemas
- Response codes
- Session cookie auth
- Size limits
- Validation rules
- Error responses
- Public/private operations
- Versioned ciphertext contracts

### 8.8 Compatibility
- Version ciphertext format
- Version API
- No breaking existing clients without migration strategy
- Securely reject unknown crypto formats
- Document changes affecting link recovery

---

## 9. Application Security

### 9.1 Authentication
- Argon2id password storage
- `HttpOnly`, `Secure`, `SameSite` session cookies
- `__Host-` prefix when host-only requirements met
- Session rotation after login
- Individual & global revocation
- Email verification before sensitive ops (per policy)
- Account enumeration protection
- MFA/passkeys as future enhancement

### 9.2 Authorization
- Verify owner on every private query
- Don't trust frontend-sent IDs
- Visual controls ≠ security
- Enforce data isolation between users
- Cross-access covered by negative tests

### 9.3 CSRF & XSS
- CSRF protection on mutable ops with cookies
- Escape rendered content
- No arbitrary HTML in names/descriptions
- Strict CSP
- No secrets in browser persistent storage
- Review deps, avoid third-party scripts on E2EE pages

### 9.4 SSRF & URL Validation
Service must not make automatic HTTP requests to user-provided destinations.

If preview/reputation check added later:
- Isolate in separate component
- Block private, loopback, link-local, metadata networks
- Validate every resolved address & redirect
- Prevent DNS rebinding
- Time, size, redirect limits
- Not run from main redirect process

### 9.5 Secrets
- Never in git
- No private keys in Docker images
- Separate prod/staging/dev secrets
- Restrict access permissions
- Rotate with tested procedure
- No sensitive env vars in logs/diagnostic endpoints

### 9.6 Rate Limits
Different limits for:
- Anonymous visitors
- Verified accounts
- Auth operations
- Link creation
- Stats reading
- Ciphertext retrieval
- Abuse reports

Initial limits configurable via env. Final values tuned via load testing.

### 9.7 Headers
Per route:
- `Strict-Transport-Security` on HTTPS-ready domains
- `X-Content-Type-Options: nosniff`
- `Referrer-Policy: no-referrer`
- `Content-Security-Policy`
- `Cache-Control: no-store` on sessions, dashboards, sensitive responses

No global CORS with credentials for any origin.

---

## 10. Minimal Analytics

### 10.1 Product Metrics
- Clicks per day
- Total clicks
- Active links
- Expired links
- Aggregated usage by link type
- Redirect errors

### 10.2 Minimization
- No full IP in analytics events
- No full user-agent
- No full referrer URLs
- No advertising tracking cookies
- No browser fingerprinting
- No third-party event sharing by default
- Defined retention & auto-deletion

### 10.3 Counters
- Record event after successful resolution (per click definition)
- Atomic updates
- No unlimited events from malformed requests
- Document: counters ≠ unique persons
- Deduplication only if possible without invasive tracking

### 10.4 E2EE
Server can count requests to short code without knowing destination. Cannot generate content-based analytics if content never revealed.

---

## 11. Repository Structure

```
linkdrop/
├── apps/
│   └── web/
│       ├── src/
│       │   ├── app/
│       │   ├── routes/
│       │   ├── components/
│       │   ├── modules/
│       │   │   ├── auth/
│       │   │   ├── links/
│       │   │   ├── analytics/
│       │   │   └── vault/
│       │   ├── crypto/
│       │   ├── lib/
│       │   └── styles/
│       ├── public/
│       ├── tests/
│       └── package.json
├── cmd/
│   ├── api/
│   │   └── main.go
│   └── worker/
│       └── main.go
├── internal/
│   ├── auth/
│   ├── accounts/
│   ├── links/
│   ├── redirect/
│   ├── crypto/
│   ├── analytics/
│   ├── abuse/
│   └── platform/
├── migrations/
├── deployments/
│   └── docker/
├── docs/
│   ├── architecture.md
│   ├── threat-model.md
│   ├── openapi.yaml
│   ├── privacy.md
│   └── runbooks/
├── tests/
│   ├── integration/
│   ├── security/
│   └── load/
├── scripts/
├── Dockerfile
├── compose.yaml
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

No single thousand-line files. Each module has defined responsibilities and controlled dependencies.

Interfaces introduced where they help testing/decoupling, not by obligation.

---

## 12. Docker & Coolify

### 12.1 Initial Services
- `web`: static frontend via Nginx
- `api`: Go binary
- `db`: PostgreSQL (or managed in Coolify)
- `worker`: optional, only when real async tasks exist

Never expose PostgreSQL directly to internet.

### 12.2 Backend Dockerfile
- Multi-stage build
- Compile with pinned Go image
- Minimal final image
- Run as non-root
- CA certs when needed
- Binary without build tools
- Appropriate healthcheck
- Graceful shutdown signals

### 12.3 Persistence
- Persistent volume for PostgreSQL
- Backups independent of container
- Backup encryption at rest
- Restore tests
- Documented retention
- No reliance on ephemeral app filesystem

### 12.4 Environment Variables
Examples:
- `APP_ENV`
- `APP_BASE_URL`
- `PORT`
- `DATABASE_URL`
- `SESSION_SECRET`
- `QUICK_LINK_ENCRYPTION_KEY`
- `QUICK_LINK_KEY_VERSION`
- `RATE_LIMIT_*`
- `LOG_LEVEL`
- `TRUSTED_PROXY_CIDRS`

Sensitive vars as Coolify secrets. Never store user E2EE keys in env.

### 12.5 Migrations
- Run as controlled deployment step
- No concurrent uncoordinated migration across replicas
- Prefer backward-compatible migrations
- Don't drop columns used by previous version before transition complete
- Recovery procedure for failed migrations

### 12.6 Continuous Deployment
Pipeline:
1. Format Go code
2. `go vet`
3. Go tests
4. Frontend linters & tests
5. Build frontend & backend
6. Scan deps & images
7. Build images
8. Deploy to staging
9. Smoke tests
10. Promote to production
11. Verify healthchecks & metrics

Don't deploy version if mandatory check fails.

---

## 13. Testing & Quality

### 13.1 Unit Tests
- Code generation
- URL validation
- Encryption/decryption
- Expiry validation
- Limit calculation
- Authorization
- Ciphertext format
- Schema validation

### 13.2 Integration Tests
- Quick Link creation & redirect
- E2EE persistence without plaintext
- Registration & login
- Session revocation
- Expiry
- Concurrent usage limits
- Migrations
- Counters & aggregations
- Link deletion
- Vault recovery

### 13.3 Security Tests
- Cross-user link access
- IDOR/BOLA
- CSRF
- XSS
- SQL injection
- Brute force
- Code enumeration
- Ciphertext manipulation
- Nonce reuse
- Accidental key exposure
- Dangerous scheme redirects
- Log injection
- Secret exposure in HTTP responses

### 13.4 E2EE Tests
- DB copy can't decrypt destination without key
- Wrong key → crypto auth failure
- Modified ciphertext → no valid destination
- Server never receives key in create/read
- UI doesn't send private names/notes/tags plaintext
- Lost key → clear error, not false success
- Password recovery doesn't improperly restore decrypt
- Logs don't contain fragment or private destination

### 13.5 Performance
Measure:
- Latency p50, p95, p99
- Redirects/sec
- Link creates/sec
- CPU & memory
- PostgreSQL connection pool
- Errors & timeouts
- Performance under usage limit contention

No fixed concurrent user claim without reproducible test on specified infra.

### 13.6 Quality Gate
Version not ready if:
- Known critical bugs
- Isolation tests fail
- Secrets in logs
- Migration not reproducible
- Keys lack recovery procedure
- Healthcheck doesn't reflect real service state
- E2EE tests rely on false guarantees

---

## 14. Development Roadmap

### Phase 0 — Design
- Document architecture
- Define threats & guarantees
- Create DB schema
- Define API OpenAPI
- Decide versioned ciphertext format
- Prepare CI & local env

**Output:** Approved technical decisions, defined contracts

### Phase 1 — Quick Link MVP
- Anonymous link creation
- Authenticated link creation
- Registration & login
- Own links dashboard
- HTTP redirects
- Expiry & disable
- At-rest encryption
- Rate limiting
- Integration tests
- Docker & Coolify

**Output:** Functional deployed product with documented guarantees

### Phase 2 — E2EE
- Client key generation
- Authenticated encryption
- Versioned payload
- Fragment with key
- Secure intermediate page
- Encrypted vault for users
- Recovery via recovery key
- Security tests & crypto review

**Output:** Verifiable E2EE per defined threat model

### Phase 3 — Analytics & Tools
- Daily counters
- Aggregated stats dashboard
- QR codes
- Search & filters
- Link export
- Abuse reports
- Automatic event retention

**Output:** Complete product experience

### Phase 4 — Growth Preparation
- Load tests
- Metrics & alerting
- Query & index review
- Connection pool optimization
- Redis/queues only if justified
- Dependency audit
- Restore tests
- External security review

**Output:** Version ready for larger audience, known limits

---

## 15. Acceptance Criteria

### Functionality
- Visitor creates & uses link without registration
- Registered user manages exclusively own links
- Links expire, disable, delete
- Password links ≠ E2EE
- Invalid/prohibited scheme URLs rejected

### Privacy
- Quick Link destinations encrypted at rest
- E2EE destinations never plaintext in PostgreSQL
- E2EE keys never sent to server
- E2EE private metadata also encrypted
- Redirect page loads no third-party scripts
- Private link URL never fully logged
- Analytics no full IP or persistent visitor IDs

### Security
- Admin ops require authorization
- Cross-access tests pass
- Sessions revocable
- Excessive requests → `429`
- Secrets not in git, images, logs
- Backups restorable in test env

### Operations
- Reproducible build
- Coolify deploy uses external secrets
- Versioned migrations
- Healthchecks distinguish liveness/readiness
- Pipeline blocks failing mandatory tests
- Deployment, restore, incident response docs

### Documentation
- Local install README
- Architecture
- Threat model
- OpenAPI
- Retention policy
- E2EE guarantees & limitations
- Deployment guide
- Recovery runbook
- Key rotation procedure

---

## 16. Definition of Done

A feature is done only when:
1. Implemented
2. Tested
3. Input validated
4. Respects authorization & privacy
5. Error handling
6. Documented
7. CI integrated
8. Reviewed in architectural context
9. No secrets in logs
10. Verified in target deployment environment

Priority: small, secure, understandable service. Complexity added only when real need justifies it.