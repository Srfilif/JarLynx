# Despliegue en Coolify

Guía para desplegar LinkDrop en Coolify con Docker Compose.
Archivo de producción: `docker-compose.prod.yml` (raíz del repo).
Referencia de variables: `.env.production.example`.

## Cómo funciona

```
Internet ──HTTPS──> Coolify (Traefik) ──> web (nginx, puerto 80)
                                              │
                        /api/ y /r/ (proxy)   ▼
                                           api (Go, puerto 8080)
                                              │
                                           db (PostgreSQL 16)
```

- Un solo dominio público basta: nginx sirve el frontend y proxya `/api/`
  y `/r/{code}` a la API. El frontend usa la API en relativo (`/api/v1`).
- `db` y `api` no publican puertos al host; solo existen en la red interna.
- Al arrancar, la API aplica las migraciones SQL embebidas
  (`RUN_MIGRATIONS=true` en el compose de producción). En un despliegue
  nuevo se crea todo el esquema sin pasos manuales.
- Los datos viven en el volumen `pgdata` (persistente entre despliegues).

## Pasos

### 1. Repositorio en GitHub

El proyecto ya está en https://github.com/Srfilif/linkdrop (rama `main`).
Coolify construirá las imágenes desde ese repositorio.

### 2. Crear el recurso en Coolify

1. En Coolify: **New Resource → Docker Compose** (o "Applications → Docker Compose").
2. Conecta el repositorio `Srfilif/linkdrop`, rama `main`.
3. **Compose file path:** `docker-compose.prod.yml`
4. Builders: deja los valores por defecto (Dockerfile.api y Dockerfile.web
   están referenciados desde el compose).

### 3. Variables de entorno

En la pestaña **Environment Variables** del recurso, crea (ver
`.env.production.example` para la lista completa):

| Variable | Obligatoria | Notas |
|---|---|---|
| `APP_BASE_URL` | Sí | URL pública con HTTPS, ej. `https://linkdrop.tu-dominio.com` |
| `POSTGRES_PASSWORD` | Sí | Contraseña larga y aleatoria |
| `SESSION_SECRET` | Sí | `openssl rand -base64 32` |
| `QUICK_LINK_ENCRYPTION_KEY` | Sí | Otro `openssl rand -base64 32` distinto |
| Resto (`RATE_LIMIT_*`, `SMTP_*`, etc.) | No | Tienen valor por defecto en el compose |

Marca como **Secret** las contraseñas y claves. Nunca las subas al repo:
el compose falla a propósito (`:?`) si falta alguna obligatoria.

Generar secretos en PowerShell:

```powershell
$b = New-Object byte[] 32
[System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
[Convert]::ToBase64String($b)   # repite para cada secreto
```

### 4. Dominio

1. DNS: apunta tu dominio (A/AAAA o CNAME) al servidor de Coolify.
2. En el servicio **`web`**: añade el dominio `https://tu-dominio.com`
   con puerto **80**. Coolify emitirá el certificado Let's Encrypt solo.
3. Opcional: dominio propio para la API (`api.tu-dominio.com` → servicio
   `api`, puerto 8080) si quieres enlaces cortos bajo otro host. Con el
   dominio principal ya funcionan en `tu-dominio.com/r/{code}`.

### 5. Desplegar

Pulsa **Deploy**. Primer despliegue: Coolify construye `api` y `web`
(y descarga `postgres:16-alpine`). En los logs de `api` debes ver:

```
running database migrations...
database migrations applied
starting server
```

### 6. Comprobaciones tras el despliegue

- `https://tu-dominio.com/` carga la web.
- `https://tu-dominio.com/health` responde `ok` (nginx).
- `GET https://tu-dominio.com/api/v1/auth/me` responde `401` (sin sesión):
  eso confirma el proxy web → api.
- Crea una cuenta, crea un enlace corto y ábrelo (`/r/{code}`): debe
  redirigir al destino.

## Actualizaciones

1. `git push origin main` desde tu máquina.
2. En Coolify: **Redeploy** (o activa el webhook de GitHub para despliegue
   automático en cada push).
3. Las migraciones nuevas en `migrations/` se aplican solas al arrancar
   la nueva versión. Haz copia de la base de datos antes si la migración
   es destructiva.

## Copias de seguridad

En Coolify, pestaña **Backups** del servicio `db` (o del recurso):
programa copias diarias del volumen `pgdata` hacia almacenamiento S3
compatible, con retención mínima de 7-30 días. Prueba una restauración
antes de necesitarla (ver `docs/runbooks/backup-restore.md`).

## Notas

- **SMTP es opcional por ahora**: el envío de correo (verificación,
  recuperación) aún no está implementado en la aplicación, por eso las
  variables `SMTP_*` existen pero no bloquean el arranque.
- Cookies de sesión con `__Host-` y `Secure`: requieren HTTPS, que es lo
  que termina Coolify/Traefik. No despliegues con dominio HTTP.
- Escala: `api` y `web` son stateless; para escalar, sube réplicas en
  Coolify. Las migraciones simultáneas con varias réplicas son seguras
  en la práctica con goose (advisory lock), pero para el MVP usa 1 réplica.
