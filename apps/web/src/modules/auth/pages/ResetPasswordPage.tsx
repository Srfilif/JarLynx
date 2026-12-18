import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Lock, Loader2, CheckCircle2 } from 'lucide-react'
import { api } from '@/lib/api'
import { Logo } from '@/components/Logo'

const resetSchema = z
  .object({
    password: z.string().min(12, 'Password must be at least 12 characters'),
    confirm: z.string().min(1, 'Please confirm your password'),
  })
  .refine((data) => data.password === data.confirm, {
    message: 'Passwords do not match',
    path: ['confirm'],
  })

type ResetForm = z.infer<typeof resetSchema>

export function ResetPasswordPage() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const [done, setDone] = useState(false)
  const [error, setError] = useState('')

  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<ResetForm>({ resolver: zodResolver(resetSchema) })

  const onSubmit = async (data: ResetForm) => {
    setError('')
    try {
      await api.post('/auth/password/reset', { token, password: data.password })
      setDone(true)
    } catch {
      setError('This reset link is invalid or expired. Request a new one.')
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center px-4 py-12">
      <div className="w-full max-w-md">
        <div className="text-center mb-8">
          <Link to="/" className="inline-flex mb-6">
            <Logo imgClassName="h-11 w-11" textClassName="text-2xl" />
          </Link>
          <h1 className="text-3xl font-bold text-gray-900">Choose a new password</h1>
          <p className="mt-2 text-gray-600">All your sessions will be signed out after the reset</p>
        </div>

        <div className="card p-6">
          {!token ? (
            <div className="text-center py-4">
              <p className="text-gray-700">This page needs a reset token from your email link.</p>
              <Link to="/forgot-password" className="btn-primary inline-block mt-5">
                Request a new reset link
              </Link>
            </div>
          ) : done ? (
            <div className="text-center py-4">
              <CheckCircle2 className="w-10 h-10 text-green-600 mx-auto mb-3" />
              <p className="text-gray-700">Password changed. Sign in with your new password.</p>
              <Link to="/login" className="btn-primary inline-block mt-5">
                Sign in
              </Link>
            </div>
          ) : (
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-5" noValidate>
              {error && (
                <div className="p-3 bg-red-50 border border-red-200 rounded-lg text-red-700 text-sm" role="alert">
                  {error}
                </div>
              )}
              <div>
                <label htmlFor="password" className="block text-sm font-medium text-gray-700 mb-1.5">
                  New password
                </label>
                <div className="relative">
                  <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
                  <input
                    id="password"
                    type="password"
                    autoComplete="new-password"
                    placeholder="At least 12 characters"
                    className="input pl-11"
                    {...register('password')}
                  />
                </div>
                {errors.password && <p className="mt-1.5 text-sm text-red-600">{errors.password.message}</p>}
              </div>
              <div>
                <label htmlFor="confirm" className="block text-sm font-medium text-gray-700 mb-1.5">
                  Confirm new password
                </label>
                <div className="relative">
                  <Lock className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-gray-400" />
                  <input
                    id="confirm"
                    type="password"
                    autoComplete="new-password"
                    className="input pl-11"
                    {...register('confirm')}
                  />
                </div>
                {errors.confirm && <p className="mt-1.5 text-sm text-red-600">{errors.confirm.message}</p>}
              </div>
              <button type="submit" disabled={isSubmitting} className="btn-primary w-full py-3">
                {isSubmitting ? <Loader2 className="w-5 h-5 mx-auto animate-spin" /> : 'Reset password'}
              </button>
            </form>
          )}
        </div>
      </div>
    </div>
  )
}
