# Security Policy

## Reportar una vulnerabilidad

Por favor, **no abras un issue público** para vulnerabilidades de seguridad.

Envía un correo a `sr.filif@gmail.com` con:

- Descripción del problema y su impacto.
- Pasos para reproducirlo (PoC si existe).
- Versión/commit afectado.

Intentaremos responder en unos días y coordinar la corrección antes de
cualquier divulgación pública. Para vulnerabilidades críticas,
apreciamos especialmente la paciencia hasta que exista parche.

## Alcance y notas de seguridad

El modelo de amenazas y las garantías de privacidad están en
[docs/security/threat-model.md](docs/security/threat-model.md). Resumen:

- Contraseñas con Argon2id; sesiones opacas con hash SHA-256 en BD.
- Cookies `__Host-` (Secure, HttpOnly, SameSite=Strict) + CSRF double-submit.
- Quick Links cifrados en servidor con AES-256-GCM; Private Links E2EE:
  el servidor nunca recibe el destino ni la clave.
- Secretos solo por variables de entorno en Coolify; nunca en el repo.
- Rate limiting por endpoint y cabeceras de seguridad (CSP en nginx/proxy).

## Versiones soportadas

Solo se da soporte de seguridad a la última versión en `main`.
