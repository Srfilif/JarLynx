import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Eye, EyeOff, Loader2, Trash2 } from 'lucide-react'
import { api, shortUrl } from '@/lib/api'
import type { LinkItem, LinkStatsResponse } from '../types'

export function LinkDetailPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const queryClient = useQueryClient()

  const linkQuery = useQuery({
    queryKey: ['link', id],
    queryFn: () => api.get<LinkItem>(`/links/${id}`),
    enabled: !!id,
  })

  const statsQuery = useQuery({
    queryKey: ['link-stats', id],
    queryFn: () => api.get<LinkStatsResponse>(`/links/${id}/stats`),
    enabled: !!id,
  })

  const deleteMutation = useMutation({
    mutationFn: () => api.delete<void>(`/links/${id}`),
    onSuccess: () => navigate('/dashboard'),
  })

  const toggleMutation = useMutation({
    mutationFn: () => {
      const status = linkQuery.data?.status
      return api.post<void>(`/links/${id}/${status === 'active' ? 'disable' : 'enable'}`)
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['link', id] })
      queryClient.invalidateQueries({ queryKey: ['links'] })
    },
  })

  if (linkQuery.isLoading) {
    return (
      <div className="flex items-center justify-center py-20">
        <Loader2 className="w-8 h-8 animate-spin text-primary-600" />
      </div>
    )
  }

  if (linkQuery.error || !linkQuery.data) {
    return (
      <div className="card p-6 text-center text-red-700">
        Link not found or failed to load.
        <div className="mt-4">
          <Link to="/dashboard" className="btn-secondary">Back to dashboard</Link>
        </div>
      </div>
    )
  }

  const link = linkQuery.data

  return (
    <div className="space-y-6 max-w-3xl">
      <Link to="/dashboard" className="inline-flex items-center text-sm text-gray-600 hover:text-gray-900">
        <ArrowLeft className="w-4 h-4 mr-1" />
        Back to dashboard
      </Link>

      <div className="card p-6">
        <div className="flex items-start justify-between gap-4 flex-wrap">
          <div className="min-w-0">
            <a
              href={shortUrl(link.code)}
              target="_blank"
              rel="noreferrer"
              className="font-mono text-lg font-medium text-primary-700 hover:underline break-all"
            >
              {shortUrl(link.code)}
            </a>
            <div className="flex items-center gap-2 mt-2">
              <span className={link.privacy_mode === 'e2ee' ? 'badge-e2ee' : 'badge-quick'}>
                {link.privacy_mode === 'e2ee' ? 'E2EE' : 'Quick'}
              </span>
              <span className={link.status === 'active' ? 'badge-active' : 'badge-disabled'}>
                {link.status}
              </span>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => toggleMutation.mutate()}
              disabled={toggleMutation.isPending}
              className="btn-secondary text-sm"
            >
              {link.status === 'active' ? <EyeOff className="w-4 h-4 mr-2" /> : <Eye className="w-4 h-4 mr-2" />}
              {link.status === 'active' ? 'Disable' : 'Enable'}
            </button>
            <button
              onClick={() => {
                if (window.confirm('Delete this link?')) deleteMutation.mutate()
              }}
              disabled={deleteMutation.isPending}
              className="btn-danger text-sm"
            >
              <Trash2 className="w-4 h-4 mr-2" />
              Delete
            </button>
          </div>
        </div>

        <dl className="mt-6 grid grid-cols-2 gap-4 text-sm">
          <div>
            <dt className="text-gray-500">Total clicks</dt>
            <dd className="font-semibold text-gray-900">{link.use_count}</dd>
          </div>
          <div>
            <dt className="text-gray-500">Created</dt>
            <dd className="font-semibold text-gray-900">{new Date(link.created_at).toLocaleString()}</dd>
          </div>
          <div>
            <dt className="text-gray-500">Expires</dt>
            <dd className="font-semibold text-gray-900">
              {link.expires_at ? new Date(link.expires_at).toLocaleString() : 'Never'}
            </dd>
          </div>
          <div>
            <dt className="text-gray-500">Max uses</dt>
            <dd className="font-semibold text-gray-900">{link.max_uses ?? 'Unlimited'}</dd>
          </div>
        </dl>
      </div>

      <div className="card p-6">
        <h2 className="text-lg font-semibold text-gray-900 mb-4">Last 30 days</h2>
        {statsQuery.isLoading ? (
          <Loader2 className="w-6 h-6 animate-spin text-primary-600" />
        ) : statsQuery.data && statsQuery.data.daily_stats.length > 0 ? (
          <ul className="divide-y divide-gray-100 text-sm">
            {statsQuery.data.daily_stats.map((s) => (
              <li key={s.day} className="py-2 flex justify-between">
                <span className="text-gray-600">{s.day}</span>
                <span className="font-medium">{s.clicks} clicks</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-sm text-gray-500">No clicks recorded yet.</p>
        )}
      </div>
    </div>
  )
}
