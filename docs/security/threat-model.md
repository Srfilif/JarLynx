# LinkDrop Threat Model

**Version:** 1.0  
**Status:** Living document  
**Related:** [Architecture](architecture.md), [Privacy Policy](privacy.md)

---

## Methodology

This threat model follows a structured approach:
1. **Asset Identification** — What we protect
2. **Adversary Enumeration** — Who might attack
3. **Attack Vectors** — How attacks manifest
4. **Impact Assessment** — Consequences of successful attack
5. **Mitigations** — Controls reducing likelihood/impact
6. **Residual Risk** — Accepted risk after mitigations
7. **Verification** — How we prove mitigations work

Each entry maps to automated tests where possible.

---

## Assets

| ID | Asset | Classification | Description |
|----|-------|----------------|-------------|
| A1 | Destination URLs (Quick Link) | Confidential | Server-encrypted at rest, decrypted for redirect |
| A2 | Destination URLs (E2EE) | Confidential | Client-encrypted, server never sees plaintext |
| A3 | E2EE Content Keys | Confidential | 256-bit keys in URL fragments, client-only |
| A4 | Vault Encryption Keys | Confidential | Wrapped by password-derived key, client-decrypted |
| A5 | Recovery Keys | Confidential | One-time keys for vault recovery |
| A6 | Password Hashes | Confidential | Argon2id hashes in database |
| A7 | Session Tokens | Confidential | Hashed in DB, plaintext in HttpOnly cookie |
| A8 | User Email Addresses | PII | Normalized emails, verified status |
| A9 | Private Link Metadata | Confidential | Titles, descriptions, tags (E2EE encrypted) |
| A10 | Link Codes & Existence | Public | Short codes are unguessable but not secret |
| A11 | Aggregated Analytics | Internal | Daily click counts, no PII |
| A12 | Abuse Reports | Internal | Category, contact, status |
| A13 | Server Encryption Keys | Secret | AES-256 keys for Quick Link at-rest encryption |
| A14 | Application Source Code | Internal | Intellectual property, security logic |
| A15 | Service Availability | Availability | Uptime, redirect latency |

---

## Adversaries

| ID | Adversary | Capabilities | Motivation |
|----|-----------|--------------|------------|
| ADV1 | Anonymous Visitor | Network access, browser, automation tools | Access others' links, enumerate codes, DoS |
| ADV2 | Malicious Registered User | Valid account, authenticated sessions | Access other users' data, privilege escalation |
| ADV3 | Automated Attacker | Botnets, credential stuffing, high-volume requests | Mass link creation, scraping, brute force |
| ADV4 | Database Thief | Stolen DB backup/dump, no app server access | Extract destinations, PII, credentials |
| ADV5 | Session Hijacker | Stolen session cookie/token (XSS, MITM, malware) | Impersonate user, access private links |
| ADV6 | Malicious/Curious Infra Admin | Full server access, DB access, logs, memory | Access E2EE content, decrypt Quick Links |
| ADV7 | Supply Chain Attacker | Compromised dependency, CI/CD, container image | RCE, data exfil, backdoor |
| ADV8 | Server/JS Compromise Attacker | Modified deployed code, served malicious JS | Steal E2EE keys, exfiltrate vault |
| ADV9 | Client-Side Attacker | User device malware, malicious extension, phishing | Steal keys, session cookies, vault password |

---

## Attack Vectors, Impacts & Mitigations

### V1: Unauthorized Link Access (IDOR/BOLA)
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV1, ADV2 |
| **Vector** | Direct API calls to `/api/v1/links/{id}` or `/r/{code}` with guessed/known IDs |
| **Impact** | Read private links, metadata, analytics of other users |
| **Mitigations** | M1: Authorization check on every private endpoint (owner_user_id = current_user)<br>M2: UUIDv7 for link IDs (unguessable)<br>M3: Short codes 128+ bits entropy<br>M4: Rate limiting on enumeration attempts<br>M5: Negative test cases in CI for cross-user access |
| **Residual Risk** | Low — requires valid session + bypassing authorization |
| **Verification** | Integration tests: `TestCrossUserLinkAccessDenied`, `TestCodeEnumerationRateLimited` |

### V2: Quick Link Destination Exposure via DB Theft
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV4 |
| **Vector** | Stolen database backup containing `links.payload_ciphertext` |
| **Impact** | All Quick Link destinations revealed if encryption key also compromised |
| **Mitigations** | M1: AES-256-GCM encryption at rest with key outside DB (env/key manager)<br>M2: Key rotation procedure documented & tested<br>M3: Separate keys per environment<br>M4: Encrypted backups at rest<br>M5: No destination in logs (validated by log scanning tests) |
| **Residual Risk** | Medium — if both DB and key compromised |
| **Verification** | Unit test: `TestQuickLinkEncryptionRoundTrip`, `TestKeyRotation`; Restore test validates encryption |

### V3: E2EE Destination Exposure via DB Theft
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV4, ADV6 |
| **Vector** | Stolen database with `links.payload_ciphertext` (E2EE mode) |
| **Impact** | E2EE destinations remain confidential without content keys |
| **Mitigations** | M1: Client-side encryption — server never receives plaintext<br>M2: Content keys only in URL fragments, never sent to API<br>M3: AES-256-GCM with unique nonce per encryption<br>M4: Ciphertext format versioned for algorithm agility<br>M5: Integration test: DB copy + API access ≠ plaintext destination |
| **Residual Risk** | Low — cryptographically protected; only risk is client-side key compromise |
| **Verification** | `TestE2EECiphertextIndistinguishable`, `TestServerNeverReceivesE2EEKey` |

### V4: E2EE Key Exposure via Referrer Leakage
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV1, ADV6, ADV9 |
| **Vector** | Fragment (`#k=KEY`) sent in Referer header when navigating from intermediate page to destination |
| **Impact** | Destination server/logs receive E2EE key; third party can decrypt link |
| **Mitigations** | M1: `Referrer-Policy: no-referrer` on intermediate page<br>M2: Intermediate page uses `rel="noreferrer"` on links<br>M3: No third-party resources on intermediate page (strict CSP)<br>M4: Client-side navigation via `location.href` after key extraction (no referrer)<br>M5: E2E test with network capture verifies no fragment in Referer |
| **Residual Risk** | Low — browser enforcement of Referrer-Policy; extensions may still leak |
| **Verification** | Playwright test: `TestNoReferrerLeakOnRedirect` |

### V5: E2EE Key Exposure via Browser History/Extensions
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV9 |
| **Vector** | Full URL with fragment stored in browser history, synced to cloud, accessible to extensions |
| **Impact** | Anyone with history/extension access gets key → decrypts link |
| **Mitigations** | M1: Fragment removed from address bar via `history.replaceState()` after extraction<br>M2: Keys never in `localStorage`/`sessionStorage`<br>M3: Documentation warns: fragment visible in history until cleared<br>M4: One-time use keys for high-sensitivity links (future) |
| **Residual Risk** | Medium — fundamental browser limitation; documented in privacy policy |
| **Verification** | Manual test documented; automated: `TestFragmentRemovedFromURL` |

### V6: Session Hijacking
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV5 |
| **Vector** | XSS steals cookie, MITM on non-HTTPS, malware reads cookie store |
| **Impact** | Full account takeover: create/read/delete links, access vault |
| **Mitigations** | M1: `HttpOnly`, `Secure`, `SameSite=Strict` cookies<br>M2: `__Host-` prefix (requires HTTPS, host-only)<br>M3: Session token hashed in DB (bcrypt/argon2)<br>M4: Short session TTL (24h), rotation on login<br>M5: `logout-all` revokes all sessions<br>M6: CSP prevents XSS<br>M7: HSTS enforces HTTPS |
| **Residual Risk** | Low — requires cookie theft despite controls |
| **Verification** | `TestSessionCookieAttributes`, `TestSessionRevocation`, `TestCSPBlocksInlineScript` |

### V7: Brute Force / Credential Stuffing
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV3 |
| **Vector** | High-volume login/register/password reset attempts |
| **Impact** | Account takeover, enumeration of registered emails |
| **Mitigations** | M1: Per-IP rate limits on auth endpoints (stricter than general)<br>M2: Argon2id with high memory cost slows verification<br>M3: Constant-time responses (no email enumeration)<br>M4: Account lockout after N failures (with unlock via email)<br>M5: CAPTCHA/honeypot on register (future) |
| **Residual Risk** | Low — rate limits + slow hashing + no enumeration |
| **Verification** | `TestAuthRateLimiting`, `TestNoEmailEnumeration`, `TestArgon2idParameters` |

### V8: SQL Injection
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV1, ADV2, ADV3 |
| **Vector** | Malicious input in API parameters, link codes, search queries |
| **Impact** | Data exfiltration, modification, deletion, RCE via PG extensions |
| **Mitigations** | M1: All queries use parameterized statements (`pgx`)`<br>M2: No dynamic SQL construction with user input<br>M3: Code review rule: no `fmt.Sprintf` in SQL<br>M4: SAST in CI (gosec, sqlc if adopted)<br>M5: Integration tests with SQL injection payloads |
| **Residual Risk** | Very low — parameterized queries eliminate class |
| **Verification** | `TestSQLInjectionPayloadsRejected`, SAST gate in CI |

### V9: Cross-Site Scripting (XSS)
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV1, ADV2 |
| **Vector** | Malicious link titles, descriptions, tags rendered unsafely |
| **Impact** | Session theft, keystroke logging, malicious actions as user |
| **Mitigations** | M1: React auto-escapes by default — no `dangerouslySetInnerHTML`<br>M2: Strict CSP: `script-src 'self'; object-src 'none'; base-uri 'self'`<br>M3: No user content in HTML attributes without sanitization<br>M4: E2EE pages: no third-party scripts, strictest CSP<br>M5: Content-Type `application/json` on API responses |
| **Residual Risk** | Low — React + CSP defense in depth |
| **Verification** | `TestXSSPayloadsEscaped`, `TestCSPHeadersPresent`, `TestE2EEPageCSP` |

### V10: CSRF
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV1, ADV2 |
| **Vector** | Malicious site submits forms to LinkDrop API using victim's cookies |
| **Impact** | Unauthorized link creation, deletion, settings changes |
| **Mitigations** | M1: `SameSite=Strict` cookies (primary defense)<br>M2: Double-submit cookie pattern or header check for mutable endpoints<br>M3: `Origin`/`Referer` validation on state-changing requests<br>M4: No cookie-based auth for E2EE ciphertext retrieval (public) |
| **Residual Risk** | Very low — SameSite=Strict blocks cross-origin cookie send |
| **Verification** | `TestCSRFProtectedEndpoints`, `TestSameSiteStrict` |

### V11: Open Redirect / SSRF via Destination URL
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV1, ADV2 |
| **Vector** | `javascript:`, `data:`, `file:`, `ftp:` schemes; internal network targets |
| **Impact** | XSS via `javascript:`, internal service access, metadata endpoint access |
| **Mitigations** | M1: Allowlist schemes: `https` only (optionally `http` with warning)<br>M2: Reject `javascript:`, `data:`, `file:`, `ftp:`, unknown<br>M3: No auto-fetch/preview of destinations on creation<br>M4: If preview added: isolated service, block RFC1918/loopback/link-local/metadata IPs<br>M5: DNS rebinding protection (resolve once, validate IP)<br>M6: Redirect endpoint never accepts `?url=` parameter |
| **Residual Risk** | Low — strict scheme validation |
| **Verification** | `TestDangerousSchemesRejected`, `TestNoOpenRedirect`, `TestSSRFProtection` |

### V12: Nonce/Key Reuse in Cryptography
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV4, ADV6, ADV8 |
| **Vector** | Implementation bug reuses AES-GCM nonce with same key |
| **Impact** | Catastrophic: ciphertexts become decryptable, authentication bypassed |
| **Mitigations** | M1: `crypto/rand` for every nonce (96-bit, collision probability negligible)<br>M2: New content key per E2EE link (not reused)<br>M3: Quick Link: new nonce per encryption; key versioning for rotation<br>M4: Ciphertext format includes version + key_id for debugging<br>M5: Unit tests verify nonce uniqueness; property-based tests for crypto |
| **Residual Risk** | Very low — correct use of stdlib crypto |
| **Verification** | `TestNonceUniqueness`, `TestAESGCMNoNonceReuse`, `TestE2EEKeyPerLink` |

### V13: Malicious JavaScript Served by Compromised Server
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV8 |
| **Vector** | Attacker modifies deployed JS bundle to exfiltrate E2EE keys/vault password |
| **Impact** | Full E2EE compromise for users visiting during compromise |
| **Mitigations** | M1: Subresource Integrity (SRI) for third-party assets (none in MVP)<br>M2: CSP `script-src 'self'` prevents inline/injected scripts<br>M3: Build reproducibility — verify deployed hash matches CI artifact<br>M4: Content-addressed deployment (Coolify + Docker image digest)<br>M5: E2EE threat model explicitly documents this limitation<br>M6: Future: signed JS bundles, client-side verification |
| **Residual Risk** | Medium — fundamental web E2EE limitation; mitigated by deployment integrity |
| **Verification** | `TestCSPBlocksExternalScripts`, `TestBuildReproducibility`, documented limitation |

### V14: Denial of Service via Resource Exhaustion
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV3 |
| **Vector** | Mass link creation, large payloads, slow requests, connection pooling exhaustion |
| **Impact** | Service unavailable, legitimate users blocked |
| **Mitigations** | M1: Rate limits per IP & per account (configurable)<br>M2: Request body size limits (nginx + Go)<br>M3: Connection timeouts (read/write/idle)<br>M4: PostgreSQL pool sizing, statement timeouts<br>M5: Async workers for heavy ops (future)<br>M6: Load testing validates limits |
| **Residual Risk** | Medium — volumetric attacks need infra-level protection (Cloudflare, etc.) |
| **Verification** | `TestRateLimitingEffective`, `TestBodySizeLimit`, `TestConnectionTimeouts`; load tests in `tests/load/` |

### V15: Abuse Reporting Spam
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV3 |
| **Vector** | Automated abuse reports flooding DB, drowning real reports |
| **Impact** | Legitimate abuse reports missed, DB bloat |
| **Mitigations** | M1: Strict rate limit on `/api/v1/abuse-reports` (per IP)<br>M2: hCaptcha/turnstile on report form (future)<br>M3: Minimal schema — no large text fields<br>M4: Auto-close stale reports, retention policy |
| **Residual Risk** | Low — rate limit + minimal schema |
| **Verification** | `TestAbuseReportRateLimit`, `TestAbuseReportSchema` |

### V16: Password Reset Doesn't Grant Vault Access
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV5, ADV6 |
| **Vector** | Attacker resets password, expects to decrypt E2EE vault |
| **Impact** | False expectation of E2EE compromise; actual vault remains secure |
| **Mitigations** | M1: Vault key wrapped by password-derived key (Argon2id)<br>M2: Password reset → new password → new derived key ≠ old vault key<br>M3: Recovery key required for vault access after password reset<br>M4: Clear UX: "Password reset doesn't restore encrypted data"<br>M5: Integration test: password reset → vault still locked |
| **Residual Risk** | None — by design; documented |
| **Verification** | `TestPasswordResetDoesNotUnlockVault` |

### V17: Dependency Vulnerability
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV7 |
| **Vector** | CVE in Go/npm dependency, malicious package version |
| **Impact** | RCE, data exfil, supply chain compromise |
| **Mitigations** | M1: `govulncheck` + `npm audit` in CI<br>M2: Pinned versions in `go.sum` / `package-lock.json`<br>M3: Minimal dependencies — prefer stdlib<br>M4: Renovate/Dependabot for updates<br>M5: SBOM generation (cyclonedx) |
| **Residual Risk** | Low — proactive scanning + minimal deps |
| **Verification** | CI gate: `govulncheck`, `npm audit` must pass |

### V18: Log Injection / Secret Leakage
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV6 (log access) |
| **Vector** | User input in structured logs; accidental logging of keys, URLs, tokens |
| **Impact** | Secrets in log aggregation system, accessible to more personnel |
| **Mitigations** | M1: `slog` with sanitization middleware<br>M2: Never log: session tokens, E2EE keys, destinations, passwords<br>M3: Request ID correlation without sensitive data<br>M4: Log scanning test in CI (grep for patterns)<br>M5: Redact middleware for HTTP request/response logging |
| **Residual Risk** | Low — automated scanning + code review |
| **Verification** | `TestNoSecretsInLogs`, CI log scan job |

### V19: Migration Failure / Data Corruption
| Aspect | Detail |
|--------|--------|
| **Adversary** | N/A (operational risk) |
| **Vector** | Failed migration, partial apply, rollback impossible |
| **Impact** | Data loss, downtime, inconsistent schema |
| **Mitigations** | M1: goose migrations with transactions<br>M2: Backward-compatible only (additive)<br>M3: No column drops until version+1 deployed<br>M4: Pre-deploy migration test on staging copy<br>M5: Rollback procedure documented & tested<br>M6: Point-in-time recovery (PITR) on PostgreSQL |
| **Residual Risk** | Low — procedural controls + PITR |
| **Verification** | `TestMigrationUpDown`, staging deploy validates |

### V20: Backup Compromise
| Aspect | Detail |
|--------|--------|
| **Adversary** | ADV4 |
| **Vector** | Unencrypted backup storage, weak access controls |
| **Impact** | Full database exposure |
| **Mitigations** | M1: Backups encrypted at rest (pg_dump + age/gpg or cloud KMS)<br>M2: Separate backup credentials, no access from app server<br>M3: Restore test quarterly<br>M4: Retention policy enforced |
| **Residual Risk** | Low — encryption + isolation |
| **Verification** | Quarterly restore drill documented in runbooks |

---

## Risk Summary

| Risk Level | Vectors | Acceptance |
|------------|---------|------------|
| **Critical** | None (all mitigated to ≤ High) | — |
| **High** | V13 (Malicious JS) | Accepted: fundamental web E2EE limit; documented; deployment integrity controls |
| **Medium** | V2 (Quick Link DB+key), V5 (History/extensions), V14 (DoS) | V2: Key separation + rotation; V5: Documented + fragment cleanup; V14: Rate limits + infra |
| **Low** | V1, V3, V4, V6, V7, V8, V9, V10, V11, V12, V15, V16, V17, V18, V19, V20 | All have automated verification tests |

---

## Verification Matrix

| Mitigation | Test Type | Location | CI Gate |
|------------|-----------|----------|---------|
| Authorization checks | Integration | `tests/integration/authz_test.go` | Required |
| Crypto round-trips | Unit | `internal/crypto/*_test.go` | Required |
| Nonce uniqueness | Property | `internal/crypto/nonce_test.go` | Required |
| Rate limiting | Integration | `tests/integration/ratelimit_test.go` | Required |
| SQL injection payloads | Integration | `tests/integration/sqli_test.go` | Required |
| XSS payloads | Unit/E2E | `apps/web/src/tests/xss.test.tsx` | Required |
| CSP headers | Integration | `tests/integration/security_headers_test.go` | Required |
| CSRF protection | Integration | `tests/integration/csrf_test.go` | Required |
| Scheme validation | Unit | `internal/links/validation_test.go` | Required |
| Referrer leakage | E2E | `apps/web/tests/referrer.spec.ts` | Required |
| Fragment cleanup | E2E | `apps/web/tests/fragment.spec.ts` | Required |
| Session security | Integration | `tests/integration/session_test.go` | Required |
| Password reset ≠ vault | Integration | `tests/integration/vault_test.go` | Required |
| Log secret scanning | Static | `scripts/scan-logs.sh` | Required |
| Dependency vuln scan | Static | CI: `govulncheck`, `npm audit` | Required |
| Migration up/down | Integration | `tests/integration/migration_test.go` | Required |
| Build reproducibility | Build | `scripts/verify-build.sh` | Required |
| Load/performance | Load | `tests/load/` | On release |

---

## Review Cadence

- **Per PR**: Threat model updated if new endpoint, data flow, or crypto change
- **Monthly**: Dependency vulnerability review
- **Quarterly**: Full threat model review, restore drill, load test
- **Annually**: External security assessment (when budget permits)

---

## References

- [OWASP Top 10 2021/2025](https://owasp.org/www-project-top-ten/)
- [OWASP API Security Top 10 2023](https://owasp.org/www-project-api-security/)
- [NIST SP 800-53](https://csrc.nist.gov/publications/detail/sp/800-53/rev-5/final)
- [Mozilla Web Security Guidelines](https://infosec.mozilla.org/guidelines/web_security)
- [Go Cryptography Best Practices](https://go.dev/doc/security/crypto)