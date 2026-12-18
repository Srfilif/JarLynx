import { useState } from 'react'
import { LogOut, ShieldCheck, KeyRound } from 'lucide-react'
import { useAuth } from '../hooks/useAuth'
import { api } from '@/lib/api'

export function SettingsPage() {
  const { user, logoutAll } = useAuth()
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [pwBusy, setPwBusy] = useState(false)
  const [pwError, setPwError] = useState('')
  const [pwOk, setPwOk] = useState(false)

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault()
    setPwError('')
    setPwOk(false)
    if (newPassword.length < 12) {
      setPwError('New password must be at least 12 characters.')
      return
    }
    if (newPassword !== confirmPassword) {
      setPwError('New passwords do not match.')
      return
    }
    setPwBusy(true)
    try {
      await api.post('/auth/change-password', {
        current_password: currentPassword,
        new_password: newPassword,
      })
      setPwOk(true)
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
    } catch (err) {
      setPwError(err instanceof Error ? err.message : 'Failed to change password.')
    } finally {
      setPwBusy(false)
    }
  }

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
        <h2 className="text-lg font-semibold text-gray-900 mb-2">Password</h2>
        <p className="text-sm text-gray-600 mb-4">
          Other devices will be signed out. This session stays active.
        </p>
        {pwError && (
          <div className="mb-4 p-3 bg-red-50 border border-red-200 rounded-lg text-red-700 text-sm" role="alert">
            {pwError}
          </div>
        )}
        {pwOk && (
          <div className="mb-4 p-3 bg-green-50 border border-green-200 rounded-lg text-green-800 text-sm">
            Password changed successfully.
          </div>
        )}
        <form onSubmit={handleChangePassword} className="space-y-4" noValidate>
          <div>
            <label htmlFor="current-password" className="block text-sm font-medium text-gray-700 mb-1.5">
              Current password
            </label>
            <input
              id="current-password"
              type="password"
              autoComplete="current-password"
              className="input"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              required
            />
          </div>
          <div>
            <label htmlFor="new-password" className="block text-sm font-medium text-gray-700 mb-1.5">
              New password
            </label>
            <input
              id="new-password"
              type="password"
              autoComplete="new-password"
              placeholder="At least 12 characters"
              className="input"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              required
            />
          </div>
          <div>
            <label htmlFor="confirm-new-password" className="block text-sm font-medium text-gray-700 mb-1.5">
              Confirm new password
            </label>
            <input
              id="confirm-new-password"
              type="password"
              autoComplete="new-password"
              className="input"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
            />
          </div>
          <button type="submit" disabled={pwBusy} className="btn-primary text-sm">
            <KeyRound className="w-4 h-4 mr-2" />
            {pwBusy ? 'Changing…' : 'Change password'}
          </button>
        </form>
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
