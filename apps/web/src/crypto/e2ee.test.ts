import { describe, it, expect } from 'vitest'
import { encryptPrivateLink, exportKey, generateContentKey } from './e2ee'

describe('e2ee client crypto', () => {
  it('cifra un destino y produce payload con nonce de 12 bytes', async () => {
    const key = await generateContentKey()
    const payload = await encryptPrivateLink({ destination: 'https://example.com/x' }, key)

    expect(payload.format_version).toBe(1)
    // nonce de 12 bytes en base64url sin padding = 16 caracteres
    expect(payload.nonce).toHaveLength(16)
    expect(payload.ciphertext).not.toContain('example.com')
  })

  it('exporta la clave en base64url de 43 caracteres (32 bytes)', async () => {
    const key = await generateContentKey()
    const exported = await exportKey(key)
    expect(exported).toHaveLength(43)
    expect(exported).not.toMatch(/[+/=]/)
  })

  it('genera ciphertext distinto en cada cifrado (nonce aleatorio)', async () => {
    const key = await generateContentKey()
    const a = await encryptPrivateLink({ destination: 'https://example.com' }, key)
    const b = await encryptPrivateLink({ destination: 'https://example.com' }, key)
    expect(a.nonce).not.toBe(b.nonce)
    expect(a.ciphertext).not.toBe(b.ciphertext)
  })
})
