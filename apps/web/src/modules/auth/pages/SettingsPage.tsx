import { useState } from 'react'
import { LogOut, ShieldCheck } from 'lucide-react'
import { useAuth } from '../hooks/useAuth'

export function SettingsPage() {
  const { user, logoutAll } = useAuth()
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  const handleLogoutAll = async () => {
    setBusy(true)
    setMessage('')
    try {
      await logoutAll()
      setMessage('Signed out from all devices.')
    } catch (err) {
      setMessage(err instanceof Error ? err.message : 'Failed to sign out everywhere.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-6 max-w-2xl">
      <h1 className="text-3xl font-bold text-gray-900">Settings</h1>

      <div className="card p-6">
        <h2 className="text-lg font-semibold text-gray-900 mb-4">Account</h2>
        <dl className="grid grid-cols-2 gap-4 text-sm">
          <div>
            <dt className="text-gray-500">Email</dt>
            <dd className="font-medium text-gray-900 break-all">{user?.email ?? '—'}</dd>
          </div>
          <div>
            <dt className="text-gray-500">Email verified</dt>
            <dd className="font-medium text-gray-900 flex items-center gap-1">
              {user?.email_verified ? (
                <>
                  <ShieldCheck className="w-4 h-4 text-green-600" /> Yes
                </>
              ) : (
                'No'
              )}
            </dd>
          </div>
        </dl>
      </div>

      <div className="card p-6">
        <h2 className="text-lg font-semibold text-gray-900 mb-2">Sessions</h2>
        <p className="text-sm text-gray-600 mb-4">
          Sign out from this and all other devices. You will need to sign in again.
        </p>
        {message && (
          <div className="mb-4 p-3 bg-blue-50 border border-blue-200 rounded-lg text-blue-800 text-sm">
            {message}
          </div>
        )}
        <button onClick={handleLogoutAll} disabled={busy} className="btn-danger text-sm">
          <LogOut className="w-4 h-4 mr-2" />
          {busy ? 'Signing out...' : 'Sign out everywhere'}
        </button>
      </div>
    </div>
  )
}
