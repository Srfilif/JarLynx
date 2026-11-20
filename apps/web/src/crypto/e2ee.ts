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

function base64UrlToBytes(b64: string): Uint8Array<ArrayBuffer> {
  const padded = b64.replace(/-/g, '+').replace(/_/g, '/')
  const pad = 4 - (padded.length % 4)
  const str = padded + (pad < 4 ? '='.repeat(pad) : '')
  const binary = atob(str)
  const bytes = new Uint8Array(binary.length)
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
  return bytes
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

export async function decryptPrivateLink(
  payload: EncryptedPayload,
  contentKey: CryptoKey
): Promise<DecryptedData> {
  const ciphertext = base64UrlToBytes(payload.ciphertext)
  const nonce = base64UrlToBytes(payload.nonce)

  const plaintext = await crypto.subtle.decrypt(
    { name: 'AES-GCM', iv: nonce },
    contentKey,
    ciphertext
  )

  const decoder = new TextDecoder()
  return JSON.parse(decoder.decode(plaintext)) as DecryptedData
}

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

export async function importKey(b64: string): Promise<CryptoKey> {
  const raw = base64UrlToBytes(b64)
  return crypto.subtle.importKey('raw', raw, { name: 'AES-GCM', length: 256 }, false, ['decrypt'])
}

// Key in URL fragment: https://ld.example/r/AbC123#k=BASE64URL_KEY
export function extractKeyFromFragment(): string | null {
  const fragment = window.location.hash.substring(1)
  const params = new URLSearchParams(fragment)
  return params.get('k') || null
}

export function clearFragment(): void {
  try {
    history.replaceState(null, '', window.location.pathname + window.location.search)
  } catch {
    // Ignore
  }
}