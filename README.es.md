<p align="center">
  <img src="docs/screenshots/banner.png" alt="LinkDrop — Enlaces cortos. Privacidad por diseño." width="100%">
</p>

<p align="center">
  <b>Enlaces cortos. Privacidad por diseño.</b> Un acortador de URLs de código abierto con enlaces rápidos
  cifrados en el servidor y enlaces privados cifrados de extremo a extremo: el servidor nunca ve tus destinos.
</p>

<p align="center">
  <a href="LICENSE"><img alt="Licencia: MIT" src="https://img.shields.io/badge/license-MIT-ffb22e?style=flat-square&labelColor=1c1a17"></a>
  <a href="https://github.com/SrFilif/linkdrop/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/SrFilif/linkdrop/ci.yml?style=flat-square&labelColor=1c1a17"></a>
  <img alt="Tests" src="https://img.shields.io/badge/tests-49%20passing-3ecf8e?style=flat-square&labelColor=1c1a17">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00add8?style=flat-square&labelColor=1c1a17">
  <img alt="React" src="https://img.shields.io/badge/React-18-61dafb?style=flat-square&labelColor=1c1a17">
  <img alt="PostgreSQL" src="https://img.shields.io/badge/PostgreSQL-16-4169e1?style=flat-square&labelColor=1c1a17">
  <a href="CONTRIBUTING.md"><img alt="PRs welcome" src="https://img.shields.io/badge/PRs-welcome-ffb22e?style=flat-square&labelColor=1c1a17"></a>
</p>

<p align="center">
  <a href="#-inicio-rápido">Inicio rápido</a> ·
  <a href="#-características">Características</a> ·
  <a href="#-arquitectura">Arquitectura</a> ·
  <a href="#-ingeniería-destacada">Ingeniería destacada</a> ·
  <a href="#-hoja-de-ruta">Hoja de ruta</a> ·
  <a href="README.md">Read in English</a>
</p>

---

## ¿Qué es LinkDrop?

LinkDrop (el nombre lo dice: sueltas un enlace largo y obtienes uno corto) es un acortador de URLs con dos
modos de privacidad fundamentalmente distintos. Los **enlaces rápidos** se cifran en reposo en el servidor
y redirigen al instante. Los **enlaces privados** se cifran de extremo a extremo en tu navegador: el destino
nunca llega al servidor, y la clave de descifrado viaja en el fragmento de la URL (`#k=...`), que los
navegadores nunca envían por la red.

Está construido como un **proyecto de código abierto de nivel portafolio**: cuentas reales, sesiones con
hash, protección CSRF, cifrado AES-256-GCM con formato versionado en ambos lados, un canal de reporte de
abuso y una pipeline de CI que construye ambas imágenes Docker. Sin datos falsos — y con la sana costumbre
de documentar lo que *no* está hecho.

<p align="center">
  <img src="docs/screenshots/home.png" alt="Página principal de LinkDrop con el formulario de creación" width="49%">
  <img src="docs/screenshots/dashboard.png" alt="Panel con enlaces rápidos y privados" width="49%">
  <img src="docs/screenshots/link-detail.png" alt="Detalle de enlace con estadísticas" width="49%">
  <img src="docs/screenshots/login.png" alt="Página de inicio de sesión" width="49%">
</p>
<p align="center"><sub>Capturas de una instancia local de desarrollo: inicio, panel, detalle de enlace e ingreso.</sub></p>

## ✨ Características

### Crear
- **Enlaces rápidos** — destino cifrado en el servidor (AES-256-GCM), redirect `302` instantáneo, sin
  referrer y sin caché por diseño.
- **Enlaces privados (E2EE)** — destino cifrado en el navegador con Web Crypto; el servidor solo guarda el
  ciphertext. Al abrir un enlace privado, el descifrado ocurre en el navegador en una página intermedia con
  CSP estricta servida por la API.
- **Alias personalizados**, expiración opcional y límite de usos, y códigos aleatorios base62 con
  generación segura ante colisiones.

### Gestionar
- **Cuentas y panel** — regístrate, inicia sesión (el registro abre tu sesión), lista, desactiva, reactiva
  y borra tus enlaces; los enlaces de otros usuarios responden `404`, nunca `403`.
- **Analítica mínima** — totales por enlace y conteos diarios de los últimos 30 días. Sin IPs, sin
  user-agent y sin referrers completos, nunca.
- **Reporte de abuso** — cualquiera puede reportar un enlace como phishing/malware/spam sin tener cuenta;
  los reportes se guardan con referencia resoluble al enlace.

### Privacidad y seguridad
- **Contraseñas Argon2id** (parámetros OWASP registrados en cada hash), sesiones opacas guardadas como
  hashes SHA-256, cookies `__Host-` HttpOnly Secure y CSRF double-submit en cada mutación.
- **Endurecimiento en todas las superficies**: CSP estricta por superficie (incluida la página E2EE),
  cabeceras de seguridad, rate limiting por endpoint, secretos solo por entorno y logs estructurados que
  nunca contienen destinos ni tokens.

### Experiencia de desarrollo
- **Especificación OpenAPI**, endpoints de salud (`/health/live`, `/health/ready` con ping real a la BD),
  logging `slog` en JSON/texto, migraciones goose embebidas aplicadas al arrancar y despliegues Docker/
  Coolify con un solo comando.

## 🚀 Inicio rápido

Requisitos: **Go 1.26+**, **Node.js 20+** y **Docker** (para PostgreSQL y el stack completo con un comando).

```bash
git clone https://github.com/SrFilif/linkdrop.git
cd linkdrop
docker compose up -d                       # db :5432 · api :8080 · web :3000 · mailhog :8025
```

Abre <http://localhost:3000>. Las migraciones corren automáticamente al arrancar la API, y registrarte
abre tu sesión de inmediato: crea tu primer enlace desde la página principal.

¿Prefieres ejecutar los procesos en local? Levanta solo la base de datos con Docker:

```bash
docker compose up -d db
cp .env.example .env        # rellena SESSION_SECRET y QUICK_LINK_ENCRYPTION_KEY (openssl rand -base64 32)
go run ./cmd/api            # terminal 1 — API en :8080
cd apps/web && npm install && npm run dev   # terminal 2 — web en :3000
```

| Comando | Qué hace |
|---|---|
| `docker compose up -d` | Stack completo de desarrollo (PostgreSQL, API, web, MailHog) |
| `go run ./cmd/api` | Solo la API (necesita `.env` y un PostgreSQL alcanzable) |
| `make test` | Tests del backend (más los web cuando hay Node) |
| `make dev-up` / `make dev-down` | Levantar / apagar el stack Docker de desarrollo |
| `make generate-keys` | Imprimir dos secretos frescos de 32 bytes para `.env` |
| `docker compose -f docker-compose.prod.yml config` | Validar el compose de producción |

## 🐳 Despliegue

Producción corre en **Coolify** con un único dominio público: `docker-compose.prod.yml` construye las
imágenes de API y web, PostgreSQL conserva sus datos en un volumen con nombre, y nginx proxya `/api/` y
`/r/` hacia la API, así los enlaces cortos funcionan en tu dominio principal. Variables requeridas,
configuración de dominio y comprobaciones posteriores al despliegue:
**[docs/COOLIFY.md](docs/COOLIFY.md)** (checklist en [.env.production.example](.env.production.example)).

## 🧱 Arquitectura

```mermaid
flowchart LR
  subgraph Client["apps/web — React 18 · TypeScript · Vite"]
    UI[Páginas: inicio · panel · autenticación]
    E2EE[Web Crypto: cifrar al crear]
  end
  subgraph Server["cmd/api — Go · Chi · pgx"]
    REST[REST /api/v1]
    Redir["/r/{code}: 302 o página E2EE"]
    Page["Página E2EE: decrypt.js (embebido)"]
  end
  Crypto[["internal/crypto<br/>AES-256-GCM, versionado"]]
  DB[(PostgreSQL)]
  UI --> REST
  E2EE -. solo ciphertext .-> REST
  REST --> DB
  Redir --> DB
  Redir --> Crypto
  REST --> Crypto
```

| Área | Tecnología |
|---|---|
| Cliente | React 18, React Router 6, TanStack Query, Tailwind CSS 3, Vite 5 |
| Servidor | Go 1.26, Chi 5, pgx (SQL explícito, sin ORM), migraciones goose |
| Criptografía | AES-256-GCM (servidor y Web Crypto en cliente), Argon2id, hashes SHA-256 de tokens |
| Tests | Unitarios en Go (crypto, auth, links, platform), Vitest + jsdom para el cliente cripto web |
| CI | GitHub Actions (vet + formato + tests + build, lint + tests + build, ambas imágenes Docker), Dependabot |

```
linkdrop/
├── apps/web/             Cliente React (modules/auth, modules/links, lib/, crypto/)
├── cmd/api/              Servidor HTTP, rutas y cableado (un solo binario)
├── internal/
│   ├── auth/             registro, login, sesiones, cookies, CSRF, reportes de abuso
│   ├── links/            CRUD, propiedad, generación de códigos, validación de payloads
│   ├── redirect/         resolución de enlaces cortos + plantillas/JS E2EE embebidos
│   ├── crypto/           sobre AES-256-GCM versionado
│   └── platform/         configuración, middleware, renderizado, health checks
├── migrations/           Migraciones SQL goose (embebidas en el binario)
├── deployments/docker/   Dockerfile.api, Dockerfile.web, nginx.conf
└── docs/                 arquitectura, guía Coolify, OpenAPI, modelo de amenazas, runbooks, capturas
```

## 🔧 Ingeniería destacada

Lo que este proyecto demuestra, más allá de "guarda un redirect":

- **Dos modos de privacidad honestamente distintos.** Los enlaces rápidos se cifran en reposo con una clave
  de servidor en un sobre versionado (`versión | clave_versión | nonce | ciphertext`) pensado para rotar;
  los enlaces privados nunca exponen el destino al servidor: solo viaja ciphertext, con la clave en el
  fragmento de la URL.
- **Una página E2EE que sobrevive a su propia CSP.** La página intermedia es una plantilla
  `html/template` con escape automático y un script *externo* embebido (`/r/assets/decrypt.js`), así la
  política estricta `script-src 'self'` la protege sin bloquear su propio JavaScript.
- **Propiedad sin filtraciones.** Cada operación autenticada sobre enlaces verifica la propiedad en la
  capa de servicio y responde `404` ante enlaces ajenos: la existencia nunca se confirma a terceros.
- **Credenciales hechas como se debe.** Los parámetros Argon2id viajan dentro de cada hash (los hashes
  antiguos siguen verificando tras subir los parámetros nuevos), las sesiones y tokens de recuperación se
  guardan solo como hashes SHA-256, y cada cuenta nueva obtiene una sesión real: nada de logins fingidos
  solo en estado del cliente.
- **Tests en el nivel correcto.** 49 casos automatizados: round-trips y manipulación en cripto, hashes de
  contraseña incluidos parámetros legacy, validación de URLs/alias/UUID, reglas de payload E2EE, parseo
  de rate limits y round-trips WebCrypto del cliente — más el build de ambas imágenes de producción en CI.
- **Alcance honesto.** Las limitaciones se documentan, no se esconden (ver [Seguridad](SECURITY.md) y
  [Limitaciones conocidas](#-limitaciones-conocidas)). Sin dominios placeholder, sin UUIDs falsos, sin
  arquitecturas muertas.

## 🔐 Seguridad

Las contraseñas usan Argon2id; las sesiones son tokens opacos guardados como hashes en cookies
`__Host-` HttpOnly Secure; cada mutación exige un token CSRF double-submit; los destinos se validan
contra una lista blanca `http/https` (credenciales embebidas rechazadas); y las respuestas llevan una
Content-Security-Policy estricta y las cabeceras habituales de endurecimiento. El modelo de amenazas
completo está en **[docs/security/threat-model.md](docs/security/threat-model.md)**; reportar una
vulnerabilidad sigue **[SECURITY.md](SECURITY.md)**.

## 🚧 Limitaciones conocidas

- **El correo transaccional aún no está implementado.** Los tokens de verificación y recuperación se
  generan, se hashean, se guardan y caducan correctamente, pero el paso de envío SMTP está pendiente: por
  eso `SMTP_*` es opcional y la verificación de email no bloquea el uso de la app.
- **Sin creación anónima de enlaces.** Crear enlaces requiere cuenta (el reporte de abuso es la única
  escritura anónima). Los enlaces rápidos anónimos con límites estrictos están en la hoja de ruta, no en
  el producto.
- **Sin vault de cliente todavía.** La tabla `user_vaults` existe, pero no hay gestión de claves por
  usuario en el navegador; cada enlace privado lleva su propia clave en su fragmento.
- **Supuestos de una sola réplica.** El rate limiting es en memoria y los eventos de uso se registran
  desde una goroutine: correcto para el despliegue actual de una réplica, a revisar antes de escalar.
- **Se asume HTTPS.** Las cookies `Secure`/`__Host-` apuntan a despliegues HTTPS (más allá de localhost);
  un dominio de producción en HTTP plano no mantendrá sesiones.
- No se ha hecho ninguna auditoría formal de accesibilidad ni pentest.

## 🧭 Hoja de ruta

Los planes detallados viven en [`docs/`](docs). Siguiente:

- [ ] Correo transaccional (SMTP) para verificación y recuperación de contraseña
- [ ] Vault de cliente: gestión de claves E2EE por usuario con clave de recuperación
- [ ] Enlaces rápidos anónimos opcionales, tras límites estrictos y controles antiabuso
- [ ] Worker en segundo plano (`cmd/worker`): limpieza de sesiones, retención de eventos, reintentos de correo
- [ ] Rate limiting compartido (Redis) antes de despliegues con varias réplicas
- [ ] Endpoint de métricas Prometheus

## 🤝 Contribuir

Las contribuciones son bienvenidas: reportes de errores, traducciones, tests, arreglos de accesibilidad
y funcionalidades. Empieza por **[CONTRIBUTING.md](CONTRIBUTING.md)** y el
**[Código de Conducta](CODE_OF_CONDUCT.md)**. ¿Encontraste una vulnerabilidad? Sigue
**[SECURITY.md](SECURITY.md)** en lugar de abrir un issue público.

## 📄 Licencia

El código se publica bajo la **[Licencia MIT](LICENSE)**. El nombre *LinkDrop* y su logotipo no están
licenciados para usarse como identidad de otro proyecto.

## 👤 Créditos

Creado y mantenido por **Andres Felipe Angel Imbacuan** ([**Srfilif**](https://github.com/Srfilif)) —
[**www.srfilif.dev**](https://www.srfilif.dev).

Si LinkDrop te resulta útil, o eres un reclutador o ingeniero a quien le gustaría hablar sobre el código,
me encantaría saber de ti: ⭐ el repositorio, abre un issue o saluda desde el sitio web.

Construido con ayuda de la comunidad de código abierto: Go, Chi, React, PostgreSQL, Tailwind CSS, Vite y
Docker. Gracias.

<p align="center"><sub>🔗 Corto · Privado · Tuyo</sub></p>
