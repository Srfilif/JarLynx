# Roadmap por fases — correo, moderación y worker

Diseño de las siguientes fases de JarLynx, en orden de impacto para operar
un servicio público. Cada fase es un conjunto de commits Conventional
Commits verificables por separado.

## Fase 1 — Correo transaccional y recuperación de cuenta

**Problema:** los tokens de verificación y reset se generan y caducan bien,
pero nunca se envían (el envío era un TODO con el token descartado). Además
el frontend no tiene páginas de forgot/reset/verify: el enlace «Forgot
password?» del login lleva al 404.

**Diseño:**

- `internal/platform/mailer.go`: interfaz `Mailer` con
  `Send(ctx, to, subject, textBody) error` y dos implementaciones:
  - `SMTPMailer`: `net/smtp` de la stdlib, STARTTLS si `SMTP_TLS=true`,
    AUTH PLAIN solo si hay usuario, timeouts por contexto vía dial directo
    con `tls.Dial`/`net.Dial` según TLS. Sin dependencias nuevas.
  - `LogMailer`: cuando no hay `SMTP_HOST` (desarrollo sin MailHog). No
    envía nada y **nunca registra tokens ni enlaces**: solo deja constancia
    de que hubo un envío omitido (logger del servicio pondrá el error).
- Cableado en `cmd/api`: se elige implementación según `SMTP_HOST` y se
  pasa a `auth.UserService` (nuevo campo `mailer`, nuevo parámetro en el
  constructor). Sin SMTP_HOST, la app arranca igual (como hasta ahora).
- `sendVerificationEmail` construye el enlace `{APP_BASE_URL}/verify-email?token=…`
  y lo envía; `sendPasswordResetEmail` igual con `/reset-password?token=…`.
  Los fallos se loguean con `slog.Error` (sin token).
- Nuevo endpoint autenticado `POST /api/v1/auth/change-password`
  `{current_password, new_password}`: verifica la actual, guarda el nuevo
  hash y revoca las *otras* sesiones (la actual sigue viva). Errores
  centinela nuevos: `ErrInvalidCurrentPassword`.
- Frontend (sin dependencias nuevas):
  - `ForgotPasswordPage` (`/forgot-password`): pide email, muestra éxito
    genérico siempre (anti-enumeración, igual que el backend).
  - `ResetPasswordPage` (`/reset-password?token=…`): nueva contraseña ×2.
  - `VerifyEmailPage` (`/verify-email?token=…`): confirma al abrir o con
    botón; maneja token ausente/expirado con mensaje claro.
  - Settings: sección «Cambiar contraseña» con la misma validación.
- Revisa la configuración muerta (`METRICS_*`, `SENTRY_*`, `GEOIP_*` siguen
  sin uso): se retiran de los ejemplos o quedan documentadas como futuras.

**Aceptación:** con MailHog (`compose.yaml` ya lo trae en SMTP_HOST=mailhog
puerto 1025 sin TLS), registrar una cuenta deja el correo de verificación
en la bandeja; el enlace verifica; forgot → reset cambia la clave y revoca
sesiones; change-password funciona sin cerrar la sesión actual. Tests
unitarios del mailer (composición del mensaje y LogMailer) y de la
validación de change-password a nivel de servicio donde sea puro.

## Fase 2 — Rol administrador y moderación

**Problema:** los reportes de abuso se guardan, pero nadie puede revisarlos
ni actuar sin tocar la base de datos a mano.

**Diseño:**

- Migración `002_add_user_role.sql`:
  `ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user','admin'))`.
- Bootstrap sin CLI nueva: si `ADMIN_EMAIL` está definida en el entorno, el
  registro con ese email (normalizado) nace con `role='admin'`. Sin env,
  nadie es admin (se puede promover por SQL en el primer despliegue).
- `User.Role` viaja en `/auth/me` y en las respuestas de login/registro.
- `Handler.RequireAdmin()`: middleware tras `RequireAuth` que carga al
  usuario y exige `role='admin'` (403 en caso contrario).
- Endpoints bajo `/api/v1/admin` (auth + admin + CSRF en mutaciones):
  - `GET /admin/abuse-reports?status=` — lista con código del enlace.
  - `PATCH /admin/abuse-reports/:id` `{status: reviewed|actioned|dismissed}`.
  - `POST /admin/links/:id/disable` — desactiva un enlace ajeno (acción de
    moderación; no pasa por ownership).
  - `GET /admin/users` y `PATCH /admin/users/:id` `{status: active|suspended}`
    (un admin no puede suspenderse a sí mismo).
- Frontend: `AdminPage` (`/admin`) visible en la navegación solo si
  `user.role === 'admin'`: tabla de reportes con acciones, tabla de
  usuarios con suspender/activar, y botón «desactivar enlace» por reporte.

**Aceptación:** con `ADMIN_EMAIL` puesta, esa cuenta ve el menú Admin y
opera; una cuenta normal recibe 403 en `/api/v1/admin/*` aunque lo llame
directo; desactivar un enlace reportado lo deja en 410 al abrirlo.

## Fase 3 — Worker de limpieza en segundo plano

**Problema:** sesiones y tokens caducados se acumulan para siempre; no hay
retención de eventos ni reintentos de correo.

**Diseño:**

- `cmd/worker/main.go`: binario independiente y mínimo. Lee solo
  `DATABASE_URL` y `WORKER_INTERVAL` (defecto `1h`, parseo con
  `time.ParseDuration` y validación) — no exige los secretos de la API.
  Asume el esquema ya migrado (la API lo aplica al arrancar).
- Tareas por ciclo (SQL parametrizado, un `log` por tarea con filas):
  1. Borrar sesiones expiradas o revocadas hace más de 7 días.
  2. Borrar tokens de verificación/reset expirados o usados hace más de 7 días.
  3. Borrar eventos con más de 90 días (los contadores diarios se conservan).
  4. Borrado físico de enlaces con `deleted_at` hace más de 30 días
     (sus eventos y stats caen por FK `ON DELETE CASCADE`).
- `Dockerfile.api` construye también `/jarlynx-worker`; el compose de
  producción añade el servicio `worker` con `command: ["/app/jarlynx-worker"]`,
  mismos env de BD e intervalo, sin puertos.
- Parada limpia por señal (SIGINT/SIGTERM) con `context` cancelable entre
  ciclos; el primer ciclo corre al arrancar.

**Aceptación:** el worker loguea el resumen de limpieza al arrancar y en
cada intervalo; tras insertar filas caducadas de prueba, desaparecen en un
ciclo; `docker compose -f docker-compose.prod.yml config` lo incluye sin
puertos publicados.

## Fuera de estas fases (candidatos)

- Tokens de API para uso programático sin sesión de navegador.
- Rate limiting compartido (Redis) antes de escalar a varias réplicas.
- Métricas Prometheus y Sentry: implementar o retirar su config.
- Tests E2E automatizados con Playwright en CI.
- i18n de la UI (ES/EN), modo oscuro, páginas legales servidas por la app.
- Vault E2EE por usuario y enlaces anónimos (decisiones de producto abiertas).
