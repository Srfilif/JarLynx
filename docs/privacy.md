# LinkDrop Privacy Policy

**Effective Date:** 2026-11-02  
**Version:** 1.0  
**Contact:** privacy@linkdrop.example.com

---

## 1. Data We Collect

### 1.1 Account Data (Registered Users Only)
- **Email address** — normalized, used for authentication and verification
- **Password hash** — Argon2id, never stored in plaintext
- **Email verification status** — boolean + timestamp
- **Account status** — active, suspended, deleted
- **Timestamps** — account creation, last update

### 1.2 Link Data
| Data | Quick Link | Private Link (E2EE) |
|------|------------|---------------------|
| Short code | Stored | Stored |
| Destination URL | Encrypted at rest (AES-256-GCM) | **Never stored** — encrypted client-side |
| Private metadata (title, tags, notes) | Stored per visibility settings | **Never stored** — encrypted client-side |
| Expiration | Stored | Stored (operational) or encrypted (private) |
| Max uses / use count | Stored | Stored |
| Owner user ID | Stored (nullable) | Stored (nullable) |
| Creation/update timestamps | Stored | Stored |

### 1.3 Analytics Data (Minimal, Aggregated)
- **Daily click counts** per link (no visitor identity)
- **Referrer category** — `direct`, `search`, `social`, `other` (no full URLs)
- **Device category** — `mobile`, `desktop`, `tablet`, `bot` (no fingerprinting)
- **Country code** — ISO 3166-1 alpha-2 from GeoIP (if enabled, configurable)
- **Retention:** 90 days, then automatically purged

### 1.4 Abuse Reports
- Report category
- Link code (if provided)
- Optional reporter contact email
- Status and timestamps
- **No** full destination URLs or private metadata

### 1.5 Technical Data (Infrastructure Logs)
- Request timestamps, HTTP method, path, status code
- **Truncated IP** (last octet zeroed) for rate limiting
- **No** full URLs, request bodies, headers, or response bodies
- **No** session tokens, E2EE keys, or destinations
- Retention: 30 days

---

## 2. Data We Do NOT Collect

- Full visitor IP addresses in analytics
- Browser fingerprinting data
- Advertising identifiers (IDFA, GAID)
- Third-party tracking cookies
- Referrer URLs (full)
- User-Agent strings (full)
- E2EE content keys (never sent to server)
- Private link destinations (E2EE)
- Private link metadata (E2EE)
- Vault encryption keys or recovery keys (wrapped only)

---

## 3. How We Use Data

| Purpose | Legal Basis | Data Used |
|---------|-------------|-----------|
| Provide link shortening service | Contract | Link data, account data |
| Authenticate users | Contract | Email, password hash, session |
| Enforce rate limits | Legitimate interest | Truncated IP, account ID |
| Aggregate usage statistics | Legitimate interest | Anonymous click counts |
| Process abuse reports | Legitimate interest | Abuse report data |
| Security monitoring | Legitimate interest | Technical logs (truncated) |
| Send verification/reset emails | Contract | Email address |

We do **not** use data for advertising, profiling, or selling to third parties.

---

## 4. Encryption Guarantees

### 4.1 Quick Links (Encryption at Rest)
- Destination URLs encrypted with AES-256-GCM before database storage
- Encryption keys stored outside database (environment/key manager)
- Server **can** decrypt for redirect — operator has theoretical access
- Protection against: database backup theft, casual admin access

### 4.2 Private Links (End-to-End Encryption)
- Destination + private metadata encrypted in **your browser** before sending
- AES-256-GCM with per-link random 256-bit key
- Key stored in URL fragment (`#k=...`) — **never sent to server**
- Server stores only ciphertext + nonce + format version
- Server **cannot** decrypt — no access to key
- Protection against: server compromise, database theft, operator access

### 4.3 Account Vault (E2EE Links Management)
- Vault key encrypted with Argon2id-derived key from your password
- Wrapped vault key stored on server — **plaintext never leaves browser**
- Password reset **does not** restore vault access — recovery key required
- Protection against: server compromise, credential stuffing

---

## 5. Data Sharing

We do **not** sell, rent, or share personal data with third parties for marketing.

**Exceptions:**
- Legal obligation (court order, valid subpoena) — we notify user if legally permitted
- Abuse reports shared with hosting provider/registrar if required for takedown
- Aggregated, anonymous statistics may be published (no link-level data)

---

## 6. Data Retention & Deletion

| Data | Retention | Deletion Trigger |
|------|-----------|------------------|
| Account data | Until account deletion | User request or 2 years inactivity |
| Quick Link destinations | Until link deletion | User deletion or admin action |
| E2EE ciphertexts | Until link deletion | User deletion or admin action |
| Analytics events | 90 days | Automatic daily purge |
| Abuse reports | 1 year after resolution | Automatic purge |
| Technical logs | 30 days | Automatic daily purge |
| Backups | 90 days | Rolling retention |

**Account deletion:** Removes all links, vault, analytics. Backups expire per schedule.

---

## 7. Your Rights (GDPR/CCPA)

- **Access:** Request copy of your data via API or email
- **Rectification:** Update email in account settings
- **Erasure:** Delete account in settings — cascades to all links
- **Portability:** Export links as JSON/CSV from dashboard
- **Restriction:** Disable links individually
- **Objection:** Opt out of analytics (delete account)
- **No automated decision-making** with legal effect

Contact: privacy@linkdrop.example.com

---

## 8. International Transfers

Primary hosting: EU (Germany) or US-East (configurable).  
No third-country transfers for core service.  
Subprocessors listed in [Data Processing Addendum](docs/dpa.md) (if applicable).

---

## 9. Security Measures

- TLS 1.2+ everywhere (HSTS, HTTPS-only cookies)
- Argon2id password hashing (OWASP recommended parameters)
- AES-256-GCM for all encryption
- HttpOnly, Secure, SameSite=Strict, `__Host-` prefix cookies
- CSP, Referrer-Policy, X-Content-Type-Options headers
- Rate limiting at edge and application layer
- Regular dependency vulnerability scanning
- Encrypted backups with separate credentials
- No secrets in logs, images, or git

---

## 10. Children's Privacy

LinkDrop is not directed at children under 16. We do not knowingly collect data from children. If discovered, we delete immediately.

---

## 11. Changes to This Policy

Material changes: 30 days notice via email and dashboard banner.  
Version history maintained in git.

---

## 12. E2EE Limitations (Important)

**The server cannot decrypt your Private Links.** However:

- The **URL fragment containing the key** is visible in browser history, bookmarks, and to extensions
- We remove the fragment from the address bar after extraction, but **browser history retains the full URL**
- A **compromised browser extension or malware** on your device can extract keys
- If **we serve malicious JavaScript** (supply chain attack, server compromise), it could exfiltrate keys — this is a fundamental limitation of web-based E2EE
- **Losing all keys (fragment + recovery key) makes links permanently unreadable** — we cannot recover them

We are transparent about these limits. For highest sensitivity, consider a native client or manual encryption.

---

## 13. Contact

**Data Protection Officer:** dpo@linkdrop.example.com  
**General Privacy:** privacy@linkdrop.example.com  
**Abuse:** abuse@linkdrop.example.com