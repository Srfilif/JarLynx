# Contributing

## Desarrollo local

Requisitos: Go 1.26+, Node.js 20+, Docker.

```bash
# Stack completo (db + api + web + mailhog)
docker compose up -d

# o a mano: base de datos con Docker y procesos locales
docker compose up -d db
cp .env.example .env        # rellena SESSION_SECRET y QUICK_LINK_ENCRYPTION_KEY
go run ./cmd/api            # terminal 1
cd apps/web && npm install && npm run dev   # terminal 2
```

Genera secretos válidos (32 bytes en base64) con `openssl rand -base64 32`.

## Tests y lint (deben pasar antes de abrir un PR)

```bash
# Backend
go vet ./...
go test ./...
gofmt -l .            # debe salir vacío

# Frontend
cd apps/web
npm ci
npm run lint
npx vitest run
npm run build

# Imágenes Docker
docker build -f deployments/docker/Dockerfile.api -t linkdrop-api:dev .
docker build -f deployments/docker/Dockerfile.web -t linkdrop-web:dev .
```

## Convenciones

- **Go**: handlers finos (HTTP ↔ errores centinela), services con la
  lógica y el SQL explícito parametrizado. Sin conexión directa a BD
  desde handlers. Nombres de error `ErrXxx` y mapeo con `errors.Is`.
- **Sin placeholders falsos**: nada de respuestas simuladas, dominios de
  ejemplo en respuestas ni TODOs silenciosos. Si algo no está
  implementado, se documenta en `docs/architecture.md` (limitaciones).
- **Secretos**: nunca en git, imágenes ni logs. `.env` está en
  `.gitignore`; producción se configura en Coolify.
- **Cambios en esquema**: nueva migración en `migrations/` con
  `goose create`, nunca editar una ya aplicada.
- **Commits**: mensajes convencionales (`feat:`, `fix:`, `refactor:`,
  `docs:`, `chore:`), cuerpo con el porqué.
