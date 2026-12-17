<p align="center">
  <img src="docs/screenshots/banner.png" alt="LinkDrop — Short links. Private by design." width="100%">
</p>

<p align="center">
  <b>Short links. Private by design.</b> An open source URL shortener with server-encrypted quick links
  and end-to-end encrypted private links — where the server never sees your destinations.
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-ffb22e?style=flat-square&labelColor=1c1a17"></a>
  <a href="https://github.com/SrFilif/linkdrop/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/SrFilif/linkdrop/ci.yml?style=flat-square&labelColor=1c1a17"></a>
  <img alt="Tests" src="https://img.shields.io/badge/tests-49%20passing-3ecf8e?style=flat-square&labelColor=1c1a17">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00add8?style=flat-square&labelColor=1c1a17">
  <img alt="React" src="https://img.shields.io/badge/React-18-61dafb?style=flat-square&labelColor=1c1a17">
  <img alt="PostgreSQL" src="https://img.shields.io/badge/PostgreSQL-16-4169e1?style=flat-square&labelColor=1c1a17">
  <a href="CONTRIBUTING.md"><img alt="PRs welcome" src="https://img.shields.io/badge/PRs-welcome-ffb22e?style=flat-square&labelColor=1c1a17"></a>
</p>

<p align="center">
  <a href="#-quick-start">Quick start</a> ·
  <a href="#-features">Features</a> ·
  <a href="#-architecture">Architecture</a> ·
  <a href="#-engineering-highlights">Engineering highlights</a> ·
  <a href="#-roadmap">Roadmap</a> ·
  <a href="README.es.md">Leer en español</a>
</p>

---

## What is LinkDrop?

LinkDrop (the name says it: drop a long link, get a short one) is a privacy-first URL shortener with two
fundamentally different privacy modes. **Quick Links** are encrypted at rest on the server and redirect
instantly. **Private Links** are encrypted end-to-end in your browser: the destination never reaches the
server, and the decryption key travels in the URL fragment (`#k=...`), which browsers never send over the
network.

It is built as a **portfolio-grade open source project**: real accounts, hashed sessions, CSRF protection,
versioned AES-256-GCM encryption on both sides, an abuse-reporting channel, and a CI pipeline that builds
both Docker images. No fake data — and a deliberate habit of documenting what is *not* done.

<p align="center">
  <img src="docs/screenshots/home.png" alt="LinkDrop home with the link creation form" width="49%">
  <img src="docs/screenshots/dashboard.png" alt="Dashboard with quick and private links" width="49%">
  <img src="docs/screenshots/link-detail.png" alt="Link detail with statistics" width="49%">
  <img src="docs/screenshots/login.png" alt="Sign-in page" width="49%">
</p>
<p align="center"><sub>Screenshots from a local dev instance — home, dashboard, link detail and sign-in.</sub></p>

## ✨ Features

### Create
- **Quick Links** — destination encrypted on the server (AES-256-GCM), instant `302` redirect, no-referrer
  and no-store by design.
- **Private Links (E2EE)** — destination encrypted in the browser with Web Crypto; the server stores only
  ciphertext. Opening a private link decrypts locally on a strict-CSP page served by the API.
- **Custom aliases**, optional expiry and max-uses limits, and random base62 codes with collision-safe
  generation.

### Manage
- **Accounts and dashboard** — register, sign in (registration opens your session), list, disable, enable
  and delete your links; other users' links answer `404`, never `403`.
- **Minimal analytics** — per-link totals and daily counts for the last 30 days. No IPs, no user agents,
  no full referrers, ever.
- **Abuse reporting** — anyone can report a link as phishing/malware/spam without an account; reports are
  stored with a resolvable link reference.

### Privacy & security
- **Argon2id passwords** (OWASP parameters recorded in each hash), opaque sessions stored as SHA-256
  hashes, `__Host-` HttpOnly Secure cookies and double-submit CSRF on every mutation.
- **Hardening everywhere**: strict CSP per surface (including the E2EE page), security headers, per-endpoint
  rate limiting, secrets only via environment, structured logs that never contain destinations or tokens.

### Developer experience
- **OpenAPI spec**, health endpoints (`/health/live`, `/health/ready` with a real DB ping), JSON/text
  `slog` logging, embedded goose migrations applied on start, and one-command Docker/Coolify deploys.

## 🚀 Quick start

Requirements: **Go 1.26+**, **Node.js 20+**, and **Docker** (for PostgreSQL and the one-command stack).

```bash
git clone https://github.com/SrFilif/linkdrop.git
cd linkdrop
docker compose up -d                       # db :5432 · api :8080 · web :3000 · mailhog :8025
```

Open <http://localhost:3000>. Migrations run automatically on API start, and registering an account opens
your session right away — create your first link from the home page.

Prefer running processes locally? Start only the database with Docker:

```bash
docker compose up -d db
cp .env.example .env        # fill SESSION_SECRET and QUICK_LINK_ENCRYPTION_KEY (openssl rand -base64 32)
go run ./cmd/api            # terminal 1 — API on :8080
cd apps/web && npm install && npm run dev   # terminal 2 — web on :3000
```

| Command | What it does |
|---|---|
| `docker compose up -d` | Full dev stack (PostgreSQL, API, web, MailHog) |
| `go run ./cmd/api` | API only (needs `.env` and a reachable PostgreSQL) |
| `make test` | Backend tests (plus web tests when Node is available) |
| `make dev-up` / `make dev-down` | Start / stop the Docker dev stack |
| `make generate-keys` | Print two fresh 32-byte secrets for `.env` |
| `docker compose -f docker-compose.prod.yml config` | Validate the production compose file |

## 🐳 Deployment

Production runs on **Coolify** with a single public domain: `docker-compose.prod.yml` builds the API and
web images, PostgreSQL keeps its data in a named volume, and nginx proxies `/api/` and `/r/` to the API —
so short links work on your main domain. Required variables, domain setup and post-deploy checks:
**[docs/COOLIFY.md](docs/COOLIFY.md)** (checklist in [.env.production.example](.env.production.example)).

## 🧱 Architecture

```mermaid
flowchart LR
  subgraph Client["apps/web — React 18 · TypeScript · Vite"]
    UI[Pages: home · dashboard · auth]
    E2EE[Web Crypto: encrypt on create]
  end
  subgraph Server["cmd/api — Go · Chi · pgx"]
    REST[REST /api/v1]
    Redir["/r/{code}: 302 or E2EE page"]
    Page["E2EE page: decrypt.js (embedded)"]
  end
  Crypto[["internal/crypto<br/>AES-256-GCM, versioned"]]
  DB[(PostgreSQL)]
  UI --> REST
  E2EE -. ciphertext only .-> REST
  REST --> DB
  Redir --> DB
  Redir --> Crypto
  REST --> Crypto
```

| Area | Technology |
|---|---|
| Client | React 18, React Router 6, TanStack Query, Tailwind CSS 3, Vite 5 |
| Server | Go 1.26, Chi 5, pgx (explicit SQL, no ORM), goose migrations |
| Crypto | AES-256-GCM (server and Web Crypto client-side), Argon2id, SHA-256 token hashes |
| Tests | Go unit tests (crypto, auth, links, platform), Vitest + jsdom for the web crypto client |
| CI | GitHub Actions (vet + format + tests + build, lint + tests + build, both Docker images), Dependabot |

```
linkdrop/
├── apps/web/             React client (modules/auth, modules/links, lib/, crypto/)
├── cmd/api/              HTTP server, routing and wiring (single binary)
├── internal/
│   ├── auth/             registration, login, sessions, cookies, CSRF, abuse reports
│   ├── links/            CRUD, ownership, code generation, payload validation
│   ├── redirect/         short-link resolution + embedded E2EE templates/JS
│   ├── crypto/           versioned AES-256-GCM envelope
│   └── platform/         config, middleware, rendering, health checks
├── migrations/           goose SQL migrations (embedded in the binary)
├── deployments/docker/   Dockerfile.api, Dockerfile.web, nginx.conf
└── docs/                 architecture, Coolify guide, OpenAPI, threat model, runbooks, screenshots
```

## 🔧 Engineering highlights

What this project demonstrates, beyond "it stores a redirect":

- **Two honestly different privacy modes.** Quick Links encrypt at rest with a server key in a versioned
  envelope (`version | key_version | nonce | ciphertext`) built for rotation; Private Links never expose
  the destination to the server at all — only ciphertext, with the key in the URL fragment.
- **An E2EE page that survives its own CSP.** The intermediate page is an `html/template` template with
  auto-escaping and an *external* embedded script (`/r/assets/decrypt.js`), so the strict
  `script-src 'self'` policy protects it without blocking its own JavaScript.
- **Ownership without leaks.** Every authenticated link operation checks ownership in the service layer
  and answers `404` for someone else's link — existence is never confirmed to non-owners.
- **Credentials done properly.** Argon2id parameters travel inside each password hash (old hashes keep
  verifying after a parameter upgrade), session and reset tokens are stored only as SHA-256 hashes, and
  every new account gets a real session — no state-only pretend logins.
- **Tested at the right level.** 49 automated cases: crypto round-trips and tampering, password hashing
  including legacy parameters, URL/alias/UUID validation, E2EE payload rules, rate-limit parsing, and
  WebCrypto client round-trips — plus CI builds of both production images.
- **Honest scope.** Limitations are documented, not hidden (see [Security](SECURITY.md) and
  [Known limitations](#-known-limitations)). No placeholder domains, no fake UUIDs, no dead architectures.

## 🔐 Security

Passwords use Argon2id; sessions are opaque tokens stored as hashes in `__Host-` HttpOnly Secure cookies;
every mutation requires a double-submit CSRF token; destinations are validated against an `http/https`
allowlist (embedded credentials rejected); and responses carry a strict Content-Security-Policy and the
usual hardening headers. The full threat model lives in
**[docs/security/threat-model.md](docs/security/threat-model.md)**; reporting a vulnerability follows
**[SECURITY.md](SECURITY.md)**.

## 🚧 Known limitations

- **Transactional email is not implemented yet.** Verification and password-reset tokens are generated,
  hashed, stored and expired correctly — but the SMTP send step is pending, so `SMTP_*` is optional and
  email verification does not block using the app.
- **No anonymous link creation.** Creating links requires an account (abuse-report submission is the only
  anonymous write). Strictly rate-limited anonymous quick links are on the roadmap, not in the product.
- **No client vault yet.** The `user_vaults` table exists, but there is no per-user key management in the
  browser; each private link carries its own key in its fragment.
- **Single-replica assumptions.** Rate limiting is in-memory and usage events are recorded from a
  goroutine: correct for the current one-replica deploy, to be revisited before scaling out.
- **HTTPS is assumed.** `Secure`/`__Host-` cookies target HTTPS deployments (localhost aside); a plain
  HTTP production domain will not hold sessions.
- No formal accessibility audit or penetration test has been done.

## 🧭 Roadmap

Detailed plans live in [`docs/`](docs). Next up:

- [ ] Transactional email (SMTP) for verification and password reset
- [ ] Client vault: per-user E2EE key management with a recovery key
- [ ] Optional anonymous quick links behind strict limits and abuse controls
- [ ] Background worker (`cmd/worker`): session cleanup, event retention, email retries
- [ ] Shared rate limiting (Redis) before multi-replica deploys
- [ ] Prometheus metrics endpoint

## 🤝 Contributing

Contributions are welcome — bug reports, translations, tests, accessibility fixes and features.
Start with **[CONTRIBUTING.md](CONTRIBUTING.md)** and the **[Code of Conduct](CODE_OF_CONDUCT.md)**.
Found a vulnerability? Please follow **[SECURITY.md](SECURITY.md)** instead of opening a public issue.

## 📄 License

Code is released under the **[MIT License](LICENSE)**. The name *LinkDrop* and its logo are not licensed
for use as another project's identity.

## 👤 Credits

Created and maintained by **Andres Felipe Angel Imbacuan** ([**Srfilif**](https://github.com/Srfilif)) —
[**www.srfilif.dev**](https://www.srfilif.dev).

If LinkDrop is useful to you, or you are a recruiter or engineer who would like to talk about the code, I
would love to hear from you: ⭐ the repository, open an issue, or say hello through the website.

Built with the help of the open source community: Go, Chi, React, PostgreSQL, Tailwind CSS, Vite and
Docker. Thank you.

<p align="center"><sub>🔗 Short · Private · Yours</sub></p>

