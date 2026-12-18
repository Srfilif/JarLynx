import { useEffect, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { Loader2, CheckCircle2, AlertCircle } from 'lucide-react'
import { api } from '@/lib/api'
import { Logo } from '@/components/Logo'

type State = 'loading' | 'done' | 'error' | 'notoken'

export function VerifyEmailPage() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const [state, setState] = useState<State>(token ? 'loading' : 'notoken')
  const ran = useRef(false)

  useEffect(() => {
    if (!token || ran.current) return
    ran.current = true
    api
      .post('/auth/verify-email', { token })
      .then(() => setState('done'))
      .catch(() => setState('error'))
  }, [token])

  return (
    <div className="min-h-screen flex items-center justify-center px-4 py-12">
      <div className="w-full max-w-md">
        <div className="text-center mb-8">
          <Link to="/" className="inline-flex mb-6">
            <Logo imgClassName="h-11 w-11" textClassName="text-2xl" />
          </Link>
          <h1 className="text-3xl font-bold text-gray-900">Email verification</h1>
        </div>

        <div className="card p-6">
          {state === 'loading' && (
            <div className="text-center py-6">
              <Loader2 className="w-8 h-8 mx-auto animate-spin text-primary-600 mb-3" />
              <p className="text-gray-600">Verifying your email…</p>
            </div>
          )}
          {state === 'done' && (
            <div className="text-center py-4">
              <CheckCircle2 className="w-10 h-10 text-green-600 mx-auto mb-3" />
              <p className="text-gray-700">Your email is verified. Thanks for confirming.</p>
              <Link to="/login" className="btn-primary inline-block mt-5">
                Continue to sign in
              </Link>
            </div>
          )}
          {state === 'error' && (
            <div className="text-center py-4">
              <AlertCircle className="w-10 h-10 text-red-600 mx-auto mb-3" />
              <p className="text-gray-700">
                This verification link is invalid or has expired. Sign in and request a new one from
                your account settings.
              </p>
              <Link to="/login" className="btn-primary inline-block mt-5">
                Sign in
              </Link>
            </div>
          )}
          {state === 'notoken' && (
            <div className="text-center py-4">
              <p className="text-gray-700">This page needs a verification token from your email link.</p>
              <Link to="/" className="btn-primary inline-block mt-5">
                Go home
              </Link>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
