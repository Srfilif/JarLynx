// E2EE Client Crypto — Web Crypto API wrapper
// Section 6.3 / 6.4 from specification

export interface EncryptedPayload {
  ciphertext: string // Base64URL
  nonce: string     // Base64URL (12 bytes = 96 bits)
  format_version: number
}

export interface DecryptedData {
  destination: string
  title?: string
  tags?: string[]
  expires_at?: string
}

function bytesToBase64Url(bytes: Uint8Array): string {
  const binary = Array.from(bytes, b => String.fromCharCode(b)).join('')
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

export async function encryptPrivateLink(
  data: DecryptedData,
  contentKey: CryptoKey
): Promise<EncryptedPayload> {
  const encoder = new TextEncoder()
  const plaintext = encoder.encode(JSON.stringify(data))

  const nonce = crypto.getRandomValues(new Uint8Array(12))

  const ciphertext = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv: nonce },
    contentKey,
    plaintext
  )

  return {
    ciphertext: bytesToBase64Url(new Uint8Array(ciphertext)),
    nonce: bytesToBase64Url(nonce),
    format_version: 1,
  }
}

// Nota: el descifrado de enlaces privados al abrirlos lo hace la página
// intermedia que sirve la API (/r/assets/decrypt.js), no este módulo.
// Aquí solo vive el cifrado al crear enlaces.

export async function generateContentKey(): Promise<CryptoKey> {
  return crypto.subtle.generateKey(
    { name: 'AES-GCM', length: 256 },
    true,
    ['encrypt', 'decrypt']
  )
}

export async function exportKey(key: CryptoKey): Promise<string> {
  const raw = await crypto.subtle.exportKey('raw', key)
  return bytesToBase64Url(new Uint8Array(raw))
}

// La clave de un enlace privado viaja en el fragmento de su URL:
// https://tu-dominio.com/r/AbC123#k=BASE64URL_KEY