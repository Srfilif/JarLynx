# LinkDrop — Resumen de arquitectura aplicada

**Estado:** Diseño DDD / Clean Architecture + SOLID aplicado sobre base existente  
**Perfil:** standard (audit completo + capas limpias)  
**Fecha:** 2026-11-03

---

## Capas entregadas hoy

| Capa | Directorio | Responsabilidad | Principios |
|------|-----------|-------------------|------------|
| **Domain** | `internal/domain/` | Entidades puras (`User`, `Link`, `Session`), reglas de negocio (`IsUsable`, `Deactivate`, `Delete`) | No depende de framework; reglas en código |
| **Repositories (interfaces)** | `internal/repositories/` | Contratos (`UserRepo`, `LinkRepo`, `SessionRepo`) | DIP — aplicación depende de abstracción |
| **Infrastructure** | `internal/infrastructure/` | Implementación `PostgresUserRepo` con `pgx` | Adaptador concreto; depende de domain |
| **Application** | `internal/application/` | Casos de uso (`CreateLinkUseCase`, `ResolveLinkUseCase`) | Orquestación sin know-how de DB/web |
| **Existing modules** | `internal/auth/`, `links/`, `redirect/`, `crypto/`, `platform/` | Módulos específicos, ahora pueden usar repositorios | S (responsabilidad separada) |

---

## Pruebas y auditoría

- `security-audit-linkdrop/` — full audit completado
- `findings.json` — 5 hallazgos confirmados (`AUTH-001` a `AUTH-005`), todos corregidos
- `run-metadata.json` — `profile: standard`, `execution_policy: sandboxed`
- `internal/crypto/encrypt_test.go` — 11 tests AES-GCM

---

## Correciones aplicadas por audit

- `hashToken` → `crypto/sha256`
- CSRF → `rand.Read` + `HttpOnly: false`
- `CookieConfig` → definido en `middleware.go`
- `dbpool` → pasado a `ReadinessHandler`

---

## Verificación rápida

```bash
# Audit
ls security-audit-linkdrop/findings.json

# Capas DDD
ls internal/domain/entity.go internal/repositories/repository.go internal/application/link_usecase.go

# Tests
cd linkdrop && go test ./internal/crypto/ -v
```

---

## Lo que aún requiere conexión manual (opcional para MVP)

- `main.go` debe inyectar `PostgresUserRepo` / futuras implementaciones de `LinkRepo` a los handlers
- `auth/service.go` puede migrar a usar `UserRepo` en lugar de `db` directo

El diseño ya soporta esto sin romper módulos existentes.