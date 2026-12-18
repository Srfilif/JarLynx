# JarLynx — Identidad visual (Signal JL)

Identidad aprobada (concepto 03 de las propuestas): monograma **JL** con orejas de lince y nodo de enlace,
sobre tile en degradado azul → cian. El nombre juega con *jar* (tarro de enlaces) + *lynx* (lince) ≈ *link*.

> Tagline: **Short links. Private by design.**

## El símbolo

- **J** en trazo grueso con dos orejas de lince en la parte superior de su vástago.
- El pie de la **L** comparte la línea base con el gancho de la J.
- El **nodo cian** en el extremo del gancho es el enlace acortado.
- Tile con esquinas muy redondeadas (radio 24/100), pensado como app-icon y favicon.

## Paleta

| Nombre | HEX | Uso |
|---|---|---|
| Signal Blue | `#2563EB` | Color principal, botones, tile (inicio del degradado) |
| Deep Cyan | `#0891B2` | Tile (fin del degradado) |
| Node | `#67E8F9` | Acento puntual (el nodo del enlace) |
| Ink | `#0B1220` | Texto y fondos oscuros |
| Paper | `#FFFFFF` | Fondos claros, glifo del símbolo |

El degradado del tile va de `#2563EB` a `#0891B2` en diagonal (135°).

## Tipografía

- **Titulares y wordmark:** Archivo (800), tracking apretado (-1.5). En la app vive como `font-display`.
- **Texto:** Inter (sistema) para UI; cualquier sans del sistema como fallback.
- Wordmark siempre en **minúsculas**: `jar` en tinta + `lynx` en azul de marca.

## Archivos

### Masters (SVG) — `brand/svg/`

| Archivo | Uso |
|---|---|
| `icon.svg` | Símbolo completo con tile. Favicon, app icon, avatar. |
| `icon-mono-white.svg` | Solo el glifo en blanco, sin tile (overlays sobre foto/color). |
| `icon-mono-ink.svg` | Solo el glifo en tinta, sin tile (documentos, grabado). |
| `lockup.svg` | Horizontal con wordmark, para fondos claros. |
| `lockup-light.svg` | Horizontal con wordmark clara, para fondos oscuros. |
| `lockup-stacked.svg` | Vertical: símbolo arriba, wordmark debajo. |
| `wordmark.svg` | Solo el texto `jarlynx`. |

### Raster generados — `brand/png/`

- `icon/` — PNG del símbolo en 16, 24, 32, 48, 64, 128, 256, 512 y 1024 px (fondo transparente).
- `icon/apple-touch-icon.png` (180) y `android-chrome-192/512.png` (opacos sobre Ink).
- `icon/icon-maskable-512.png` — variante con zona segura para Android adaptativo.
- `icon/favicon.ico` — ICO multi-tamaño (16/32/48).
- `lockup/` — lockups y wordmark en PNG (512–2048 px de ancho).

### Social y app

- `brand/social/og.html` → `og-image.png` (1200×630) para Open Graph/Twitter.
- `brand/appicons/` — copias del set de iconos y del manifiesto para tiendas/WebAPK.
- `docs/banner.html` → `docs/screenshots/banner.png` (1600×600) para el README.
- `apps/web/public/` — `favicon.svg`, `favicon.ico`, `favicon-32x32.png`,
  `apple-touch-icon.png`, `android-chrome-*.png`, `og-image.png`, `site.webmanifest`.

## Regenerar todo

```bash
npm --prefix apps/web ci   # solo la primera vez: aporta Playwright/Chromium
node brand/build.mjs
```

El script rendiza cada SVG a su tamaño exacto, compone el ICO y vuelve a
generar banner, OG y los archivos de `apps/web/public/`. No edites los PNG a
mano: cambia el SVG maestro y regenera.

## Uso correcto

- **Espacio libre:** deja aire alrededor del símbolo igual a la altura de una oreja (≈10 % del ancho).
- **Tamaño mínimo:** icono 16 px (favicon); lockup 96 px de ancho.
- **Sobre fondos:** usa `lockup.svg` sobre claro y `lockup-light.svg` sobre oscuro. El icono con tile
  funciona sobre cualquier fondo.
- **No:** rota el símbolo, cambies el degradado, separes las orejas, escribas `JarLynx` con mayúscula
  interna en el wordmark, o uses el nodo en otro color que no sea el cian de marca.
- **Nombre:** el producto se escribe **JarLynx** en texto corrido y **jarlynx** en minúsculas como
  wordmark y en dominios.
