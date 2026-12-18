// Genera todos los assets raster de JarLynx desde los SVG maestros (brand/svg/).
//
// Uso (desde la raíz del repo, con las deps web instaladas):
//   npm --prefix apps/web ci   # solo la primera vez (aporta Playwright)
//   node brand/build.mjs
//
// Salidas: brand/png/**, brand/social/og-image.png, docs/screenshots/banner.png,
// apps/web/public/{favicon.ico,favicon.svg,apple-touch-icon.png,android-chrome-*.png,og-image.png,site.webmanifest}
import { createRequire } from 'node:module'
import { readFileSync, writeFileSync, mkdirSync, copyFileSync } from 'node:fs'
import { dirname, resolve, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const brandDir = dirname(fileURLToPath(import.meta.url))
const rootDir = resolve(brandDir, '..')
const require = createRequire(join(rootDir, 'apps/web/package.json'))
const { chromium } = require('playwright')

const INK = '#0B1220'
const svgIcon = readFileSync(join(brandDir, 'svg/icon.svg'), 'utf8')
const svgLockup = readFileSync(join(brandDir, 'svg/lockup.svg'), 'utf8')
const svgLockupLight = readFileSync(join(brandDir, 'svg/lockup-light.svg'), 'utf8')
const svgStacked = readFileSync(join(brandDir, 'svg/lockup-stacked.svg'), 'utf8')
const svgWordmark = readFileSync(join(brandDir, 'svg/wordmark.svg'), 'utf8')

const browser = await chromium.launch({ headless: true })

// Renderiza un SVG a PNG de w×h. scale = fracción del icono sobre el lienzo;
// bg = color de fondo a sangre completa (null = transparente).
async function renderSVG(svg, { width, height, scale = 1, bg = null }) {
  const page = await browser.newPage({ viewport: { width, height } })
  const innerW = Math.round(width * scale)
  const innerH = Math.round(height * scale)
  await page.setContent(
    `<body style="margin:0;width:${width}px;height:${height}px;` +
    `display:grid;place-items:center;${bg ? `background:${bg};` : ''}">` +
    `<div style="width:${innerW}px;height:${innerH}px">${svg.replace('<svg ', '<svg width="100%" height="100%" ')}</div></body>`,
    { waitUntil: 'load' },
  )
  const buf = await page.screenshot({ omitBackground: !bg })
  await page.close()
  return buf
}

function write(rel, buf) {
  const dest = join(rootDir, rel)
  mkdirSync(dirname(dest), { recursive: true })
  writeFileSync(dest, buf)
  console.log('  ', rel)
}

// ICO: cabecera ICONDIR + entradas con PNG incrustados (16/32/48).
function makeICO(pngs) {
  const header = Buffer.alloc(6)
  header.writeUInt16LE(0, 0)
  header.writeUInt16LE(1, 2)
  header.writeUInt16LE(pngs.length, 4)
  const entries = []
  let offset = 6 + pngs.length * 16
  for (const { size, buf } of pngs) {
    const e = Buffer.alloc(16)
    e.writeUInt8(size >= 256 ? 0 : size, 0)
    e.writeUInt8(size >= 256 ? 0 : size, 1)
    e.writeUInt16LE(1, 4)
    e.writeUInt16LE(32, 6)
    e.writeUInt32LE(buf.length, 8)
    e.writeUInt32LE(offset, 12)
    entries.push(e)
    offset += buf.length
  }
  return Buffer.concat([header, ...entries, ...pngs.map((p) => p.buf)])
}

console.log('iconos PNG (floor transparente, tile incluido):')
const iconPngs = {}
for (const size of [16, 24, 32, 48, 64, 128, 256, 512, 1024]) {
  const buf = await renderSVG(svgIcon, { width: size, height: size })
  iconPngs[size] = buf
  write(`brand/png/icon/icon-${size}.png`, buf)
}

console.log('iconos de app opacos y maskable:')
const apple180 = await renderSVG(svgIcon, { width: 180, height: 180, bg: INK })
write('brand/png/icon/apple-touch-icon.png', apple180)
write('apps/web/public/apple-touch-icon.png', apple180)
const android192 = await renderSVG(svgIcon, { width: 192, height: 192, bg: INK })
const android512 = await renderSVG(svgIcon, { width: 512, height: 512, bg: INK })
write('brand/png/icon/android-chrome-192x192.png', android192)
write('brand/png/icon/android-chrome-512x512.png', android512)
write('apps/web/public/android-chrome-192x192.png', android192)
write('apps/web/public/android-chrome-512x512.png', android512)
const maskable = await renderSVG(svgIcon, { width: 512, height: 512, scale: 0.78, bg: '#1D4ED8' })
write('brand/png/icon/icon-maskable-512.png', maskable)
write('brand/appicons/icon-maskable-512.png', maskable)

console.log('lockups y wordmark:')
async function renderLockup(svg, aspectW, aspectH, targetW, rel) {
  const targetH = Math.round((targetW * aspectH) / aspectW)
  write(rel, await renderSVG(svg, { width: targetW, height: targetH }))
}
for (const w of [512, 1024, 2048]) {
  await renderLockup(svgLockup, 370, 100, w, `brand/png/lockup/lockup-${w}.png`)
  await renderLockup(svgStacked, 300, 190, w > 1024 ? 1024 : w, `brand/png/lockup/lockup-stacked-${w > 1024 ? 1024 : w}.png`)
}
await renderLockup(svgLockupLight, 370, 100, 1024, 'brand/png/lockup/lockup-light-1024.png')
for (const w of [512, 1024]) {
  await renderLockup(svgWordmark, 230, 100, w, `brand/png/lockup/wordmark-${w}.png`)
}

console.log('favicon.ico + svg + manifiesto web:')
const ico = makeICO([
  { size: 16, buf: iconPngs[16] },
  { size: 32, buf: iconPngs[32] },
  { size: 48, buf: iconPngs[48] },
])
write('brand/png/icon/favicon.ico', ico)
write('apps/web/public/favicon.ico', ico)
copyFileSync(join(brandDir, 'svg/icon.svg'), join(rootDir, 'apps/web/public/favicon.svg'))
console.log('   apps/web/public/favicon.svg')
write('apps/web/public/favicon-32x32.png', iconPngs[32])
const manifest = {
  name: 'JarLynx',
  short_name: 'JarLynx',
  description: 'Short links. Private by design.',
  start_url: '/',
  display: 'standalone',
  background_color: INK,
  theme_color: '#2563EB',
  icons: [
    { src: '/android-chrome-192x192.png', sizes: '192x192', type: 'image/png' },
    { src: '/android-chrome-512x512.png', sizes: '512x512', type: 'image/png' },
    { src: '/android-chrome-512x512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
  ],
}
write('apps/web/public/site.webmanifest', Buffer.from(JSON.stringify(manifest, null, 2) + '\n'))
write('brand/appicons/site.webmanifest', Buffer.from(JSON.stringify(manifest, null, 2) + '\n'))

console.log('banner README y Open Graph:')
async function shootHTML(htmlRel, width, height, outRel) {
  const page = await browser.newPage({ viewport: { width, height } })
  await page.goto(pathToFileURL(join(rootDir, htmlRel)).href, { waitUntil: 'networkidle' })
  await page.waitForTimeout(350)
  const buf = await page.screenshot()
  await page.close()
  write(outRel, buf)
}
await shootHTML('docs/banner.html', 1600, 600, 'docs/screenshots/banner.png')
await shootHTML('brand/social/og.html', 1200, 630, 'brand/social/og-image.png')
copyFileSync(join(rootDir, 'brand/social/og-image.png'), join(rootDir, 'apps/web/public/og-image.png'))
console.log('   apps/web/public/og-image.png')

await browser.close()
console.log('brand assets generados OK')
