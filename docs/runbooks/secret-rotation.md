# Secret Rotation Runbook

**Severity:** High (P1) — Scheduled / Incident-driven  
**Frequency:** Session secret: 90 days | Quick Link key: 180 days | DB password: 90 days  
**Impact:** Brief authentication disruption (sessions), zero-downtime for others

---

## 1. Session Secret Rotation

**Why:** Limit blast radius of cookie theft, comply with rotation policy  
**Downtime:** None (overlapping validity)

### Procedure

```bash
# 1. Generate new secret (32 bytes, base64)
openssl rand -base64 32
# Output: NEW_SESSION_SECRET

# 2. Add to Coolify as SESSION_SECRET_NEW (Secret type)
# Coolify UI → Project → Environment Variables → Add

# 3. Deploy API (reads both SESSION_SECRET and SESSION_SECRET_NEW for validation)
# API issues new cookies signed with SESSION_SECRET_NEW
# Old cookies still valid until expiry (24h)

# 4. Wait 24 hours (max session TTL)

# 5. Remove SESSION_SECRET, rename SESSION_SECRET_NEW → SESSION_SECRET
# Coolify UI → Edit variable

# 6. Deploy API (cleanup old secret reference)
```

### Verification
```bash
# Check new cookies being issued
curl -v https://api.linkdrop.example.com/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"password123"}' \
  2>&1 | grep -i "set-cookie"

# Should see __Host-linkdrop_session=... with new signature
```

### Rollback
If issues: revert Coolify env var, redeploy. All sessions invalidated (users re-login).

---

## 2. Quick Link Encryption Key Rotation

**Why:** Limit exposure of at-rest encrypted destinations  
**Downtime:** None (versioned decryption)

### Procedure

```bash
# 1. Generate new key (32 bytes, base64)
openssl rand -base64 32
# Output: NEW_QUICK_LINK_KEY

# 2. Increment key version: v1 → v2
# Add to Coolify:
# QUICK_LINK_ENCRYPTION_KEY_V2=NEW_QUICK_LINK_KEY
# QUICK_LINK_KEY_VERSION=v2

# 3. Deploy API
# - New links encrypted with v2
# - Reads: tries v2, falls back to v1

# 4. (Optional) Re-encrypt existing v1 links
# Run background job:
go run ./cmd/api reencrypt-quick-links --from v1 --to v2

# 5. After re-encryption complete (verify 0 v1 links remain):
# Remove QUICK_LINK_ENCRYPTION_KEY (v1)
# Coolify UI → Delete variable

# 6. Deploy API (cleanup)
```

### Verification
```bash
# Check key version on new links
psql ... -c "SELECT code, encryption_key_version FROM links WHERE encryption_key_version = 'v2';"

# Test decrypt old + new
go run ./cmd/api test-decrypt --code <quick-link-code>
```

### Rollback
Revert `QUICK_LINK_KEY_VERSION=v1`, redeploy. New links use v1 again.

---

## 3. Database Password Rotation

**Why:** Credential hygiene, compliance  
**Downtime:** ~10s (rolling restart)

### Procedure

```bash
# 1. Generate new password
openssl rand -base64 32
# Output: NEW_DB_PASSWORD

# 2. Update PostgreSQL user
psql -U postgres -c "ALTER USER linkdrop PASSWORD 'NEW_DB_PASSWORD';"

# 3. Update Coolify secret db_password
# Coolify UI → Secrets → db_password → Update value

# 4. Rolling restart API (Coolify handles with deploy_config)
# coolify service redeploy api

# 5. Verify connections
docker logs linkdrop-api | grep -i "database connected"
```

### Verification
```bash
# Test connection
psql "postgres://linkdrop:NEW_DB_PASSWORD@host:5432/linkdrop" -c "SELECT 1"
```

### Rollback
Revert PostgreSQL password + Coolify secret simultaneously, redeploy.

---

## 4. SMTP Password Rotation

**Why:** Credential hygiene  
**Downtime:** None (stateless)

### Procedure
```bash
# 1. Generate new SMTP password (provider-specific)
# 2. Update Coolify secret smtp_password
# 3. Redeploy API
# 4. Test: trigger password reset email
```

---

## 5. Emergency Rotation (Compromise Suspected)

**Trigger:** Suspected secret leak, security incident  
**Procedure:** Execute all rotations above **immediately**, in parallel  
**Priority:** Session secret → DB password → Quick Link key → SMTP  
**Communication:** Document in incident log, notify team

---

## 6. Automation (Future)

- CronJob in Coolify for scheduled rotation
- `go run ./cmd/api rotate-secrets --type=session`
- Slack/email notification on completion
- Integration with HashiCorp Vault / AWS Secrets Manager (when adopted)

---

## 7. Checklist

- [ ] Rotation scheduled in calendar (90/180 days)
- [ ] Runbook tested in staging
- [ ] Team knows procedure
- [ ] Monitoring alerts on rotation failures
- [ ] Post-rotation verification steps documented