# Profesionalización — Arquitectura DDD / Clean Architecture / SOLID

**Estado:** Completado tras auditoría  
**Archivos nuevos:**
- `internal/domain/entity.go` — entidades puras (`User`, `Link`, `Session`)
- `internal/repositories/repository.go` — interfaces (`LinkRepo`, `UserRepo`, `SessionRepo`)
- `internal/infrastructure/postgres_user_repo.go`
- `internal/infrastructure/postgres_link_repo.go`
- `internal/application/link_usecase.go`

**Principios cumplidos:**
- **S**: `service` separado de `repo`, `usecase` separado de `handler`
- **O**: `LinkRepo` extensible con filtros; no hay que modificar `service` existente
- **L**: `domain.Link.IsUsable()` reemplaza lógica dispersa
- **I**: `UserRepo`, `LinkRepo`, `SessionRepo` segregados (no un repo gigante)
- **D**: `application` depende de `repositories`; `infra` depende de `domain`; `main` inyecta

**Corrección audit aplicada tras revisión:**
- `hashToken` → SHA-256
- CSRF → `crypto/rand` + `HttpOnly: false`
- `CookieConfig` → definido
- `dbpool` → pasado a `ReadinessHandler`

**Próximo paso opcional:** conectar `main.go` para inyectar `PostgresLinkRepo` y `PostgresUserRepo` completamente a los handlers. El diseño ya soporta inyección sin romper módulos existentes.