import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Shield, Zap, Key } from 'lucide-react'
import { api, shortUrl } from '@/lib/api'
import { useAuth } from '@/modules/auth/hooks/useAuth'
import { encryptPrivateLink, exportKey, generateContentKey } from '@/crypto/e2ee'

interface CreatedLink {
  code: string
  short_url: string
}

export function HomePage() {
  const { user } = useAuth()
  const [url, setUrl] = useState('')
  const [privacyMode, setPrivacyMode] = useState<'quick' | 'e2ee'>('quick')
  const [alias, setAlias] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<{ code: string; url: string } | null>(null)

  const handleCreate = async () => {
    setLoading(true)
    setError('')
    try {
      let payload: unknown
      let fragment = ''
      if (privacyMode === 'quick') {
        payload = { destination: url }
      } else {
        const key = await generateContentKey()
        payload = await encryptPrivateLink({ destination: url }, key)
        fragment = `#k=${await exportKey(key)}`
      }
      const res = await api.post<CreatedLink>('/links', {
        privacy_mode: privacyMode,
        payload,
        alias: alias || undefined,
      })
      setResult({ code: res.code, url: `${shortUrl(res.code)}${fragment}` })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create link')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="space-y-16">
      {/* Hero */}
      <section className="text-center space-y-6 py-12">
        <h1 className="text-5xl md:text-7xl font-extrabold text-gray-900 tracking-tight">
          Short links. <span className="text-primary-600">Private</span> by design.
        </h1>
        <p className="text-xl text-gray-600 max-w-2xl mx-auto">
          Choose Quick Link for speed or Private Link for end-to-end encryption.
        </p>
      </section>

      {/* Create Box */}
      <section className="card max-w-2xl mx-auto p-8 shadow-xl">
        <h2 className="text-2xl font-bold text-gray-900 mb-6">Create a link</h2>

        {!user && (
          <div className="mb-4 p-3 bg-blue-50 border border-blue-200 rounded-lg text-sm text-blue-800">
            <Link to="/login" className="font-medium underline">Sign in</Link>
            {' '}or{' '}
            <Link to="/register" className="font-medium underline">create an account</Link>
            {' '}to create links.
          </div>
        )}

        <div className="space-y-4">
          <div>
            <label htmlFor="url" className="label">Destination URL</label>
            <input
              id="url"
              type="url"
              className="input"
              placeholder="https://example.com/long-path"
              value={url}
              onChange={e => setUrl(e.target.value)}
            />
          </div>

          <div className="grid grid-cols-2 gap-4">
            <button
              onClick={() => setPrivacyMode('quick')}
              className={`p-4 rounded-xl border-2 transition-all text-left ${privacyMode === 'quick' ? 'border-primary-600 bg-primary-50' : 'border-gray-200 hover:border-gray-300'}`}
            >
              <Zap className="w-5 h-5 text-primary-600 mb-2" />
              <h3 className="font-semibold">Quick Link</h3>
              <p className="text-xs text-gray-500">Server-encrypted at rest. Instant redirect.</p>
            </button>
            <button
              onClick={() => setPrivacyMode('e2ee')}
              className={`p-4 rounded-xl border-2 transition-all text-left ${privacyMode === 'e2ee' ? 'border-purple-600 bg-purple-50' : 'border-gray-200 hover:border-gray-300'}`}
            >
              <Shield className="w-5 h-5 text-purple-600 mb-2" />
              <h3 className="font-semibold">Private Link (E2EE)</h3>
              <p className="text-xs text-gray-500">Encrypted in browser. Server never sees destination.</p>
            </button>
          </div>

          <div>
            <label htmlFor="alias" className="label">Custom alias (optional)</label>
            <input
              id="alias"
              className="input"
              placeholder="my-link"
              value={alias}
              onChange={e => setAlias(e.target.value)}
              maxLength={32}
            />
          </div>

          {error && (
            <div className="p-3 bg-red-50 text-red-700 rounded-lg text-sm">{error}</div>
          )}

          <button onClick={handleCreate} disabled={loading || !url || !user} className="btn-primary w-full py-3 text-lg">
            {loading ? 'Creating...' : 'Create Link'}
          </button>
        </div>

        {result && (
          <div className="mt-6 p-4 bg-green-50 border border-green-200 rounded-xl animate-fade-in">
            <h3 className="font-semibold text-green-800 mb-2">Link created!</h3>
            <div className="flex items-center gap-2 mb-2">
              <code className="bg-green-100 px-2 py-1 rounded text-sm font-mono break-all">{result.url}</code>
            </div>
            <p className="text-sm text-green-600">Status: <span className="font-medium">Active</span></p>
            {privacyMode === 'e2ee' && (
              <p className="mt-2 text-sm text-green-700">Save this full URL including the #k=... fragment: without it the link cannot be decrypted.</p>
            )}
          </div>
        )}
      </section>

      {/* Features */}
      <section className="grid md:grid-cols-3 gap-8">
        <div className="card p-6">
          <Zap className="w-10 h-10 text-primary-600 mb-4" />
          <h3 className="text-xl font-bold mb-2">Quick Link</h3>
          <p className="text-gray-600 text-sm leading-relaxed">Immediate redirect with AES-256-GCM encryption at rest. Perfect for analytics and fast sharing.</p>
        </div>
        <div className="card p-6">
          <Shield className="w-10 h-10 text-purple-600 mb-4" />
          <h3 className="text-xl font-bold mb-2">Private Link (E2EE)</h3>
          <p className="text-gray-600 text-sm leading-relaxed">Client-side encryption using Web Crypto API. The server never receives your destination URL.</p>
        </div>
        <div className="card p-6">
          <Key className="w-10 h-10 text-amber-600 mb-4" />
          <h3 className="text-xl font-bold mb-2">Your links, managed</h3>
          <p className="text-gray-600 text-sm leading-relaxed">Register for dashboard access, vault management, and analytics.</p>
        </div>
      </section>
    </div>
  )
}
