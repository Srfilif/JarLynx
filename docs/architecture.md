# LinkDrop Architecture

**Status:** Implemented (MVP público)
**Stack:** Go 1.26 + Chi + PostgreSQL (pgx) · React + TypeScript + Vite · Docker + Coolify

Este documento describe el sistema tal como está implementado. El modelo
de amenazas completo está en [security/threat-model.md](security/threat-model.md)
y la API en [openapi.yaml](openapi.yaml).

---

## 1. Visión general

LinkDrop es un acortador de URLs con dos modos de privacidad:

1. **Quick Link**: el destino se cifra en el servidor (AES-256-GCM) y al
   abrir el enlace corto la API responde `302` al destino.
2. **Private Link (E2EE)**: el destino se cifra en el navegador del
   creador. El servidor solo guarda ciphertext + nonce; la clave de
   contenido viaja en el fragmento de la URL (`#k=...`), que nunca llega
   al servidor. Al abrir el enlace, la API sirve una página intermedia
   cuyo JavaScript descifra en el navegador y navega al destino.

La creación de enlaces requiere cuenta registrada. El reporte de abuso
es el único endpoint de escritura anónimo.

```
Internet ──HTTPS──> Coolify/Traefik ──> web (nginx :80)
                                        │  ├── /            → SPA (React)
                                        │  ├── /api/        → api :8080
                                        │  └── /r/          → api :8080
                                        ▼
                                     api (Go :8080) ──> PostgreSQL 16
```

Un solo dominio público: el frontend usa la API en relativo (`/api/v1`)
y nginx proxya `/api/` y `/r/` al servicio `api`. En desarrollo, el
proxy de Vite hace lo mismo.

## 2. Backend: monolito modular en capas

Un único binario (`cmd/api`). Sin servicios internos ni colas: con este
tamaño, una llamada entre paquetes es suficiente y Redis no se justifica.

```
HTTP ─> routes/middleware (cmd/api)
          │
          ├─ auth.Handler ──> auth.UserService ──┐
          ├─ links.Handler ─> links.LinkService ─┤ SQL explícito (pgx)
          └─ redirect.Handler> redirect.Service ─┘
                                │
                         crypto (AES-GCM) · platform (config, logging, health)
```

| Paquete | Responsabilidad |
|---|---|
| `internal/auth` | Registro/login (Argon2id), sesiones con token hasheado (SHA-256), cookies `__Host-`, CSRF double-submit, verificación de email y reset de contraseña (tokens de un solo uso, hasheados) |
| `internal/links` | CRUD de enlaces con ownership, generación de códigos base62, cifrado quick en servidor, validación E2EE, estadísticas diarias |
| `internal/redirect` | Resolución `/r/{code}`: redirect 302 (quick) o página intermedia E2EE con plantillas embebidas |
| `internal/crypto` | AES-256-GCM con formato versionado `versión \| clave_version \| nonce \| ciphertext` |
| `internal/platform` | Config por entorno, middleware (logging `slog`, security headers, CSRF), render de errores, healthchecks |
| `migrations` | Migraciones goose embebidas con `go:embed`; la API las aplica al arrancar si `RUN_MIGRATIONS=true` |

Convenciones:

- Handlers finos: parsean HTTP, llaman al service y mapean errores
  centinela (`errors.Is`) a códigos HTTP. Sin lógica de negocio en HTTP.
- Services concentran reglas y SQL explícito (sin ORM). Nada de SQL
  dinámico con datos del usuario sin parametrizar (`$1..$n`).
- Errores centinela por paquete (`ErrLinkNotFound`, `ErrAliasExists`…);
  los handlers no comparan strings. Quien no es dueño de un enlace recibe
  `404`, nunca `403`, para no revelar existencia.
- Secretos solo por entorno o fichero (`/run/secrets/...`); nunca en git
  ni en logs. Los logs estructurados (`slog`) no incluyen destinos,
  tokens ni fragmentos de URL.
- Rate limiting por capa con `httprate` (global, auth estricto,
  ciphertext, redirects).

## 3. Flujos clave

**Crear enlace rápido:** validación de URL (solo `http/https`, sin
credenciales embebidas) → código aleatorio base62 de 10 caracteres con
reintentos ante colisión (o alias personalizado validado) → cifrado con
`QUICK_LINK_ENCRYPTION_KEY` → INSERT → respuesta con `short_url`
(`APP_BASE_URL/r/{code}`).

**Abrir enlace rápido:** lookup por código → checks de estado/caducidad/
max_uses → descifrado → `302` con `Referrer-Policy: no-referrer` y
`Cache-Control: no-store, private`. Evento y contadores en goroutine
con log de errores (pérdida tolerada: son estadísticas).

**Crear enlace privado (E2EE):** el navegador genera clave AES-256,
cifra `{destination}` con Web Crypto, envía solo ciphertext/nonce →
la API valida formato/nonce/clave de 12 bytes → al compartir se entrega
la URL con `#k=` (la clave). Copiar sin el fragmento produce un enlace
inútil, y así se advierte en la UI.

**Abrir enlace privado:** la API sirve la página intermedia (CSP
estricta, `script-src 'self'` desde `/r/assets/decrypt.js` embebido) →
el JS lee la clave del fragmento, la limpia de la barra de direcciones,
descifra, valida que el destino sea `http/https` y navega. La clave
nunca sale del navegador.

**Autenticación:** registro (email + contraseña ≥12, Argon2id
m=64MiB,t=3,p=4; los parámetros viajan en el hash y se respetan al
verificar) → sesión opaca de 24 h (solo se guarda su SHA-256) →
cookie `__Host-linkdrop_session` (Secure, HttpOnly, SameSite=Strict) +
cookie CSRF legible por JS para double-submit en mutaciones.

## 4. Datos

PostgreSQL 16, migraciones goose (`migrations/001_initial_schema.sql`):
`users`, `sessions`, `links`, `link_events`, `link_daily_stats`,
`abuse_reports`, `email_verification_tokens`,
`password_reset_tokens`, `user_vaults` (tabla prevista, sin uso todavía).

IDs UUID, timestamps `TIMESTAMPTZ` UTC, borrado lógico de enlaces
(`deleted_at`), contadores diarios con upsert atómico. Sin IP, sin
user-agent y sin referrer completo en los eventos.

## 5. Frontend

React + TypeScript + Vite + Tailwind, organizado por módulos
(`modules/auth`, `modules/links`) con TanStack Query para estado de
servidor. Cliente HTTP único (`lib/api.ts`) con credenciales y token
CSRF automáticos. El cifrado E2EE al crear vive en `crypto/e2ee.ts`
(Web Crypto API).

## 6. Despliegue y CI

- `docker-compose.prod.yml` para Coolify (web + api + db, un dominio,
  migraciones automáticas, secretos por entorno). Ver [COOLIFY.md](COOLIFY.md).
- `compose.yaml` para desarrollo local (con MailHog).
- GitHub Actions (`.github/workflows/ci.yml`): `go vet` + tests +
  build, lint + tests + build web, build de ambas imágenes Docker.
- Dependabot semanal para Go, npm y Actions.

## 7. Limitaciones conocidas (roadmap honesto)

- **Correo transaccional no implementado**: los tokens de verificación y
  reset se guardan y caducan, pero el envío SMTP está pendiente. Por eso
  `SMTP_*` es opcional y la verificación de email no bloquea el uso.
- **Sin creación anónima de enlaces**: requiere cuenta (reducción de
  abuso). El reporte de abuso sí es anónimo.
- **Vault E2EE sin implementar**: la tabla `user_vaults` existe, pero no
  hay gestión de claves de usuario en cliente todavía.
- **Sin worker**: la limpieza de sesiones/estadísticas y los reintentos
  de correo esperan a un proceso `cmd/worker` cuando exista cola real.
- **Rate limiting en memoria**: correcto con 1 réplica (el despliegue
  actual). Con varias réplicas hará falta un limiter compartido.
