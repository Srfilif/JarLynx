const API_BASE = import.meta.env.VITE_API_BASE_URL || '/api/v1'

interface RequestOptions extends RequestInit {
  params?: Record<string, string>
}

class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public code: string,
    public requestId?: string
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

function getCsrfToken(): string | null {
  const match = document.cookie.match(/(?:^|; )csrf_token=([^;]*)/)
  return match ? decodeURIComponent(match[1]) : null
}

async function request<T>(endpoint: string, options: RequestOptions = {}): Promise<T> {
  const { params, headers, ...fetchOptions } = options

  const url = new URL(`${API_BASE}${endpoint}`, window.location.origin)
  if (params) {
    Object.entries(params).forEach(([key, value]) => {
      url.searchParams.append(key, value)
    })
  }

  const method = (fetchOptions.method || 'GET').toUpperCase()
  const csrfHeaders: Record<string, string> = {}
  if (method !== 'GET' && method !== 'HEAD' && method !== 'OPTIONS') {
    const token = getCsrfToken()
    if (token) {
      csrfHeaders['X-CSRF-Token'] = token
    }
  }

  const response = await fetch(url.toString(), {
    ...fetchOptions,
    headers: {
      'Content-Type': 'application/json',
      ...csrfHeaders,
      ...headers,
    },
    credentials: 'include', // Include cookies
  })

  const requestId = response.headers.get('X-Request-ID') || undefined

  if (!response.ok) {
    let errorData: { error?: string; message?: string } = {}
    try {
      errorData = await response.json()
    } catch {
      // Ignore parse errors
    }
    throw new ApiError(
      errorData.message || `HTTP ${response.status}`,
      response.status,
      errorData.error || 'unknown_error',
      requestId
    )
  }

  if (response.status === 204) {
    return undefined as T
  }

  return response.json()
}

export const api = {
  get: <T>(endpoint: string, params?: Record<string, string>) =>
    request<T>(endpoint, { method: 'GET', params }),
  
  post: <T>(endpoint: string, body?: unknown) =>
    request<T>(endpoint, { method: 'POST', body: JSON.stringify(body) }),
  
  patch: <T>(endpoint: string, body?: unknown) =>
    request<T>(endpoint, { method: 'PATCH', body: JSON.stringify(body) }),
  
  delete: <T>(endpoint: string) =>
    request<T>(endpoint, { method: 'DELETE' }),
}

export { ApiError }
export type { RequestOptions }

// Short URL for a link code, pointing at the API origin that serves /r/{code}.
export function shortUrl(code: string): string {
  if (/^https?:\/\//.test(API_BASE)) {
    return `${new URL(API_BASE).origin}/r/${code}`
  }
  return `${window.location.origin}/r/${code}`
}