# Backup & Restore Runbook

**Severity:** High (P1) — Scheduled verification / Incident-driven  
**Frequency:** Automated daily, manual restore test quarterly  
**RPO:** 24 hours | **RTO:** < 2 hours (manual)

---

## 1. Backup Architecture

| Component | Method | Schedule | Retention | Encryption |
|-----------|--------|----------|-----------|------------|
| PostgreSQL | `pg_dump` (Coolify) | Daily 03:00 UTC | 30d daily, 12w weekly, 12m monthly | `age` (public key) |
| Application config | Git (infra repo) | On change | Indefinite | N/A (public) |
| Secrets | Coolify encrypted | N/A | N/A | Coolify KMS |
| Uploads (future) | S3 versioning | Continuous | 90d | SSE-S3 |

### Backup Encryption
```bash
# Public key (stored in repo/infra)
BACKUP_ENCRYPTION_KEY=age1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx

# Private key (offline, printed, stored in safe)
# age-keygen -o backup-key.txt
# age -e -r age1... backup.sql > backup.sql.age
```

---

## 2. Automated Backup (Coolify)

### Configuration
- Coolify → Project → Backups → Enable
- Schedule: `0 3 * * *` (daily 03:00 UTC)
- Target: S3-compatible (MinIO, AWS S3, Backblaze B2)
- Pre-backup script: `pg_dump --no-owner --no-privileges --format=custom`
- Post-backup: encrypt with `age`, upload

### Verification (Automated)
```bash
# Coolify runs after backup:
# 1. Download latest backup
# 2. Decrypt with age (private key in CI secret)
# 3. pg_restore --list → verify tables present
# 4. Alert on failure
```

---

## 3. Manual Restore Procedure

### 3.1 Prerequisites
- Private age key (offline)
- S3 access credentials
- Clean PostgreSQL instance (or willingness to wipe)

### 3.2 Restore Steps

```bash
# 1. Download latest backup
aws s3 cp s3://linkdrop-backups/daily/backup_20260115_030000.sql.age ./backup.sql.age

# 2. Decrypt (requires private key file)
age -d -i backup-key.txt backup.sql.age > backup.sql

# 3. Create fresh database
psql -U postgres -c "DROP DATABASE IF EXISTS linkdrop_restore;"
psql -U postgres -c "CREATE DATABASE linkdrop_restore;"

# 4. Restore
pg_restore -d linkdrop_restore -U postgres -h localhost -p 5432 backup.sql

# 5. Verify
psql -d linkdrop_restore -c "
  SELECT 'links' as table, count(*) FROM links
  UNION ALL SELECT 'users', count(*) FROM users
  UNION ALL SELECT 'sessions', count(*) FROM sessions
  UNION ALL SELECT 'link_events', count(*) FROM link_events;
"

# 6. Run migrations (if needed)
DATABASE_URL=postgres://postgres:pass@localhost:5432/linkdrop_restore \
  go run ./cmd/api migrate up
```

### 3.3 Point-in-Time Recovery (Managed PG)
If using RDS/CloudSQL with PITR:
```bash
# 1. Stop API writes
coolify service scale api 0

# 2. Provider console → Restore to timestamp
# e.g., "2026-01-15 14:30:00 UTC" (before incident)

# 3. Verify restored data
psql "restored-db-url" -c "SELECT max(created_at) FROM links;"

# 4. Update DATABASE_URL in Coolify to restored instance
# 5. Restart API
coolify service scale api 1
```

---

## 4. Quarterly Restore Drill

**Schedule:** First Monday of each quarter  
**Owner:** Platform team  
**Duration:** ~1 hour

### Drill Steps
1. Announce in #ops channel
2. Execute Section 3.2 to `linkdrop_restore_YYYYMMDD`
3. Deploy test API against restored DB (separate Coolify project)
4. Run smoke tests:
   ```bash
   # Health
   curl https://test-api.linkdrop.example.com/health/ready
   
   # Create link
   curl -X POST https://test-api.linkdrop.example.com/api/v1/links \
     -H "Content-Type: application/json" \
     -d '{"privacy_mode":"quick","payload":{"destination":"https://example.com"}}'
   
   # Resolve
   curl -v https://test-r.linkdrop.example.com/r/<code>
   ```
5. Verify analytics pipeline (if separate)
6. Document results: RTO actual, data consistency, issues
7. Cleanup test resources
8. Update runbook if gaps found

### Success Criteria
- [ ] Restore completes < 60 min
- [ ] Test API passes all smoke tests
- [ ] Data consistent (no missing links, users)
- [ ] No manual intervention beyond runbook

---

## 5. Disaster Scenarios

| Scenario | Recovery Path | Estimated RTO |
|----------|---------------|---------------|
| Accidental `DROP TABLE` | Restore latest daily backup | 60 min |
| Ransomware encrypts DB | Restore from offline backup (S3) | 90 min |
| Region outage (managed PG) | Failover to replica / PITR | 15 min |
| Coolify server loss | Reinstall Coolify, restore DB, redeploy | 2 hours |
| Secret compromise | Rotate all secrets (runbook), restore DB if needed | 30 min |

---

## 6. Backup Monitoring Alerts

| Alert | Condition | Severity |
|-------|-----------|----------|
| Backup failed | Coolify backup job status ≠ success | Critical |
| Backup age > 36h | No successful backup in 36h | Critical |
| Backup size anomaly | Size < 50% or > 200% of 7-day avg | Warning |
| Restore drill overdue | Last drill > 100 days | Warning |

---

## 7. Offline Key Storage

| Key | Location | Access |
|-----|----------|--------|
| Age private key (backups) | Printed QR + paper, fireproof safe | 2-person |
| Age private key (digital) | Encrypted USB, offline laptop | 1-person |
| Coolify recovery codes | Password manager (team vault) | Team leads |

**Test:** Annual key recovery drill — decrypt test file with offline key.

---

## 8. Checklist

- [ ] Daily backups running (verify in Coolify)
- [ ] Backup encryption working (test decrypt monthly)
- [ ] S3 lifecycle policies set (transition to Glacier after 30d)
- [ ] Quarterly restore drill on calendar
- [ ] Offline keys accessible and tested
- [ ] RTO/RPO documented and communicated
- [ ] Runbook reviewed quarterly