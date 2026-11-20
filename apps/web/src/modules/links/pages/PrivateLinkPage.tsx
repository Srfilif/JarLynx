import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Loader2, Lock } from 'lucide-react'
import { api } from '@/lib/api'
import type { CiphertextResponse } from '../types'
import { clearFragment, decryptPrivateLink, extractKeyFromFragment, importKey } from '@/crypto/e2ee'

export function PrivateLinkPage() {
  const { code } = useParams<{ code: string }>()
  const [status, setStatus] = useState<'loading' | 'error'>('loading')
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false

    async function resolve() {
      try {
        if (!code) throw new Error('Missing link code.')
        const keyB64 = extractKeyFromFragment()
        if (!keyB64) {
          throw new Error('Decryption key not found in URL. Use the full link including the #k=... fragment.')
        }
        clearFragment()
        const payload = await api.get<CiphertextResponse>(`/public-links/${code}/ciphertext`)
        const key = await importKey(keyB64)
        const data = await decryptPrivateLink(
          { ciphertext: payload.ciphertext, nonce: payload.nonce, format_version: payload.format_version },
          key
        )
        if (!data.destination || !/^https?:\/\//.test(data.destination)) {
          throw new Error('Decrypted destination is not a valid URL.')
        }
        window.location.href = data.destination
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : 'Failed to resolve private link.')
          setStatus('error')
        }
      }
    }

    resolve()
    return () => {
      cancelled = true
    }
  }, [code])

  if (status === 'loading') {
    return (
      <div className="card max-w-md mx-auto p-8 text-center">
        <Lock className="w-10 h-10 mx-auto text-primary-600 mb-4" />
        <h1 className="text-xl font-bold text-gray-900">Private Link</h1>
        <p className="text-gray-600 text-sm mt-1 mb-4">Decrypting destination in your browser...</p>
        <Loader2 className="w-6 h-6 mx-auto animate-spin text-primary-600" />
      </div>
    )
  }

  return (
    <div className="card max-w-md mx-auto p-8 text-center">
      <h1 className="text-xl font-bold text-gray-900">Link unavailable</h1>
      <p className="text-gray-600 text-sm mt-2">{error}</p>
      <Link to="/" className="btn-secondary mt-6 text-sm">
        Back to home
      </Link>
    </div>
  )
}
