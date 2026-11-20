import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BarChart3, Eye, EyeOff, Loader2, Plus, Trash2 } from 'lucide-react'
import { api, shortUrl } from '@/lib/api'
import type { LinksResponse } from '../types'

export function DashboardPage() {
  const queryClient = useQueryClient()
  const { data, isLoading, error } = useQuery({
    queryKey: ['links'],
    queryFn: () => api.get<LinksResponse>('/links', { per_page: '50' }),
  })

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['links'] })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.delete<void>(`/links/${id}`),
    onSuccess: invalidate,
  })

  const toggleMutation = useMutation({
    mutationFn: (link: { id: string; status: string }) =>
      api.post<void>(`/links/${link.id}/${link.status === 'active' ? 'disable' : 'enable'}`),
    onSuccess: invalidate,
  })

  if (isLoading) {
    return (
      <div className="flex items-center justify-center py-20">
        <Loader2 className="w-8 h-8 animate-spin text-primary-600" />
      </div>
    )
  }

  if (error) {
    return (
      <div className="card p-6 text-center text-red-700">
        Failed to load links: {error instanceof Error ? error.message : 'unknown error'}
      </div>
    )
  }

  const links = data?.links ?? []

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-3xl font-bold text-gray-900">Dashboard</h1>
          <p className="text-gray-600">{data?.total ?? 0} links total</p>
        </div>
        <Link to="/" className="btn-primary">
          <Plus className="w-4 h-4 mr-2" />
          New Link
        </Link>
      </div>

      {links.length === 0 ? (
        <div className="card p-12 text-center">
          <BarChart3 className="w-12 h-12 mx-auto text-gray-300 mb-4" />
          <h2 className="text-xl font-semibold text-gray-900">No links yet</h2>
          <p className="text-gray-600 mt-1">Create your first short link to see it here.</p>
          <Link to="/" className="btn-primary mt-6">
            <Plus className="w-4 h-4 mr-2" />
            Create a link
          </Link>
        </div>
      ) : (
        <div className="card overflow-hidden">
          <ul className="divide-y divide-gray-200">
            {links.map((link) => (
              <li key={link.id} className="p-4 flex items-center gap-4">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <a
                      href={shortUrl(link.code)}
                      target="_blank"
                      rel="noreferrer"
                      className="font-mono text-sm font-medium text-primary-700 hover:underline truncate"
                    >
                      {shortUrl(link.code)}
                    </a>
                    <span className={link.privacy_mode === 'e2ee' ? 'badge-e2ee' : 'badge-quick'}>
                      {link.privacy_mode === 'e2ee' ? 'E2EE' : 'Quick'}
                    </span>
                    <span className={link.status === 'active' ? 'badge-active' : 'badge-disabled'}>
                      {link.status}
                    </span>
                  </div>
                  <p className="text-sm text-gray-500 mt-1">
                    {link.use_count} clicks · created {new Date(link.created_at).toLocaleDateString()}
                  </p>
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <Link to={`/links/${link.id}`} className="btn-secondary px-3 py-2 text-sm">
                    <Eye className="w-4 h-4" />
                  </Link>
                  <button
                    onClick={() => toggleMutation.mutate(link)}
                    disabled={toggleMutation.isPending}
                    className="btn-secondary px-3 py-2 text-sm"
                    title={link.status === 'active' ? 'Disable' : 'Enable'}
                  >
                    {link.status === 'active' ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                  </button>
                  <button
                    onClick={() => {
                      if (window.confirm('Delete this link?')) deleteMutation.mutate(link.id)
                    }}
                    disabled={deleteMutation.isPending}
                    className="btn-danger px-3 py-2 text-sm"
                    title="Delete"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}
