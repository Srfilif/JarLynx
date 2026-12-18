import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { useAuth } from '@/modules/auth/hooks/useAuth'

interface AbuseReport {
  id: string
  link_id: string | null
  link_code: string | null
  category: string
  reporter_contact: string | null
  description: string | null
  status: string
  created_at: string
  resolved_at: string | null
}

interface AdminUser {
  id: string
  email: string
  role: string
  status: string
  email_verified: boolean
  created_at: string
}

const ABUSE_STATUSES = ['received', 'investigating', 'resolved', 'dismissed']

export function AdminPage() {
  const { user } = useAuth()
  const queryClient = useQueryClient()
  const [error, setError] = useState<string | null>(null)

  const reportsQuery = useQuery({
    queryKey: ['admin', 'abuse-reports'],
    queryFn: () => api.get<{ reports: AbuseReport[] }>('/admin/abuse-reports'),
    enabled: user?.role === 'admin',
  })

  const usersQuery = useQuery({
    queryKey: ['admin', 'users'],
    queryFn: () => api.get<{ users: AdminUser[] }>('/admin/users'),
    enabled: user?.role === 'admin',
  })

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ['admin'] })
    setError(null)
  }

  const updateReport = useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) =>
      api.patch(`/admin/abuse-reports/${id}`, { status }),
    onSuccess: invalidate,
    onError: (e) => setError(e instanceof Error ? e.message : 'Failed to update report'),
  })

  const disableLink = useMutation({
    mutationFn: (linkId: string) => api.post(`/admin/links/${linkId}/disable`),
    onSuccess: invalidate,
    onError: (e) => setError(e instanceof Error ? e.message : 'Failed to disable link'),
  })

  const updateUser = useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) =>
      api.patch(`/admin/users/${id}`, { status }),
    onSuccess: invalidate,
    onError: (e) => setError(e instanceof Error ? e.message : 'Failed to update user'),
  })

  if (user?.role !== 'admin') {
    return (
      <div className="mx-auto max-w-2xl">
        <h1 className="text-2xl font-bold text-gray-900">Admin</h1>
        <p className="mt-4 text-gray-600">This page is only available to administrators.</p>
      </div>
    )
  }

  const reports = reportsQuery.data?.reports ?? []
  const users = usersQuery.data?.users ?? []

  return (
    <div className="mx-auto max-w-5xl space-y-10">
      <h1 className="text-2xl font-bold text-gray-900">Admin</h1>

      {error && (
        <p className="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700" role="alert">
          {error}
        </p>
      )}

      <section aria-labelledby="abuse-heading">
        <h2 id="abuse-heading" className="text-lg font-semibold text-gray-900">
          Abuse reports
        </h2>
        {reportsQuery.isLoading ? (
          <p className="mt-3 text-gray-600">Loading…</p>
        ) : reports.length === 0 ? (
          <p className="mt-3 text-gray-600">No abuse reports.</p>
        ) : (
          <ul className="mt-3 divide-y divide-gray-200 rounded-xl bg-white shadow-sm">
            {reports.map((report) => (
              <li key={report.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium text-gray-900">
                    {report.category}
                    {report.link_code ? (
                      <span className="ml-2 font-mono text-xs text-primary-700">
                        /r/{report.link_code}
                      </span>
                    ) : null}
                  </p>
                  <p className="text-xs text-gray-500">
                    {new Date(report.created_at).toLocaleString()}
                    {report.reporter_contact ? ` · ${report.reporter_contact}` : ''}
                  </p>
                  {report.description && (
                    <p className="mt-1 text-sm text-gray-600">{report.description}</p>
                  )}
                </div>
                <label className="sr-only" htmlFor={`status-${report.id}`}>
                  Status for report {report.id}
                </label>
                <select
                  id={`status-${report.id}`}
                  className="rounded-lg border border-gray-300 px-2 py-1 text-sm"
                  value={report.status}
                  onChange={(e) =>
                    updateReport.mutate({ id: report.id, status: e.target.value })
                  }
                >
                  {ABUSE_STATUSES.map((s) => (
                    <option key={s} value={s}>
                      {s}
                    </option>
                  ))}
                </select>
                {report.link_id && report.status !== 'resolved' && (
                  <button
                    type="button"
                    className="rounded-lg bg-red-600 px-3 py-1 text-sm font-medium text-white hover:bg-red-700"
                    onClick={() => disableLink.mutate(report.link_id as string)}
                  >
                    Disable link
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      <section aria-labelledby="users-heading">
        <h2 id="users-heading" className="text-lg font-semibold text-gray-900">
          Users
        </h2>
        {usersQuery.isLoading ? (
          <p className="mt-3 text-gray-600">Loading…</p>
        ) : users.length === 0 ? (
          <p className="mt-3 text-gray-600">No users.</p>
        ) : (
          <ul className="mt-3 divide-y divide-gray-200 rounded-xl bg-white shadow-sm">
            {users.map((u) => (
              <li key={u.id} className="flex flex-wrap items-center gap-3 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium text-gray-900">{u.email}</p>
                  <p className="text-xs text-gray-500">
                    {u.role} · {u.status} · {u.email_verified ? 'verified' : 'unverified'} ·{' '}
                    {new Date(u.created_at).toLocaleDateString()}
                  </p>
                </div>
                {u.id !== user.id &&
                  (u.status === 'active' ? (
                    <button
                      type="button"
                      className="rounded-lg border border-red-300 px-3 py-1 text-sm font-medium text-red-700 hover:bg-red-50"
                      onClick={() => updateUser.mutate({ id: u.id, status: 'suspended' })}
                    >
                      Suspend
                    </button>
                  ) : (
                    <button
                      type="button"
                      className="rounded-lg border border-gray-300 px-3 py-1 text-sm font-medium text-gray-700 hover:bg-gray-50"
                      onClick={() => updateUser.mutate({ id: u.id, status: 'active' })}
                    >
                      Reactivate
                    </button>
                  ))}
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  )
}
