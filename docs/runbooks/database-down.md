# Database Down Runbook

**Severity:** Critical (P0)  
**Impact:** All link resolution, creation, and API operations fail  
**Detection:** `/health/ready` returns 503, API logs show connection errors

---

## 1. Immediate Triage (0-5 min)

```bash
# 1. Check Coolify service status
coolify status db

# 2. Check container logs
docker logs linkdrop-db --tail 100

# 3. Test direct connection
psql "postgres://user:pass@host:5432/linkdrop?sslmode=require" -c "SELECT 1"

# 4. Check disk space
df -h /var/lib/postgresql/data
```

### Common Causes & Quick Fixes

| Cause | Symptoms | Fix |
|-------|----------|-----|
| OOM killed | Container restarting, OOM in logs | Increase memory limit, check for runaway queries |
| Disk full | `no space left on device` | Clean logs, expand volume, vacuum |
| Connection limit | `too many connections` | Increase `max_connections`, check pool sizing |
| Network partition | Timeout, no response | Check Coolify network, security groups |
| Corrupted data | Panic on startup | Restore from backup (see below) |

---

## 2. Recovery Procedures

### 2.1 Restart Database (Preferred)
```bash
# In Coolify: Services → db → Restart
# Or CLI:
coolify service restart db
```
Wait for healthcheck pass (30-60s), verify `/health/ready`.

### 2.2 Restore from Backup (If Data Corrupted)
```bash
# 1. List available backups (Coolify UI or S3)
# 2. Create new DB instance (or wipe existing)
# 3. Restore:
pg_restore -d linkdrop -U linkdrop -h localhost -p 5432 backup.dump

# 4. Run migrations (if schema version mismatch)
go run ./cmd/api migrate up
```

### 2.3 Point-in-Time Recovery (PITR)
If using managed PostgreSQL with WAL archiving:
```bash
# 1. Stop API to prevent writes
coolify service scale api 0

# 2. Restore to timestamp before incident
# (Provider-specific: AWS RDS, CloudSQL, etc.)

# 3. Verify data integrity
psql ... -c "SELECT count(*) FROM links;"

# 4. Restart API
coolify service scale api 1
```

---

## 3. Post-Recovery

1. Verify `/health/ready` returns 200
2. Test critical path: create link → resolve → redirect
3. Check analytics pipeline (if separate)
4. Monitor error rates for 30 min
5. Document incident in postmortem

---

## 4. Prevention

- Alert on `/health/ready` failures (1 min threshold)
- Alert on DB CPU > 80%, memory > 80%, disk > 70%
- Connection pool: `max_connections = 100`, pool size = 20
- Enable `autovacuum` with aggressive settings
- Quarterly restore drills