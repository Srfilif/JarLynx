import { createContext, useContext, useEffect, useState, ReactNode } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from '@/lib/api'

export interface User {
  id: string
  email: string
  role: string
  email_verified: boolean
  created_at: string
}

interface AuthContextType {
  user: User | null
  loading: boolean
  login: (email: string, password: string) => Promise<void>
  register: (email: string, password: string) => Promise<void>
  logout: () => Promise<void>
  logoutAll: () => Promise<void>
  refreshUser: () => Promise<void>
}

const AuthContext = createContext<AuthContextType | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)

  const { data: fetchedUser, error } = useQuery({
    queryKey: ['user'],
    queryFn: async () => (await api.get<{ user: User }>('/auth/me')).user,
    retry: false,
    staleTime: 1000 * 60 * 5,
  })

  useEffect(() => {
    if (fetchedUser) {
      setUser(fetchedUser)
    } else if (error && error instanceof ApiError && error.status === 401) {
      setUser(null)
    }
    setLoading(false)
  }, [fetchedUser, error])

  const loginMutation = useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) =>
      api.post<{ user: User }>('/auth/login', { email, password }),
    onSuccess: (data) => {
      setUser(data.user)
      queryClient.invalidateQueries({ queryKey: ['user'] })
    },
  })

  const registerMutation = useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) =>
      api.post<{ user: User }>('/auth/register', { email, password }),
    onSuccess: (data) => {
      setUser(data.user)
      queryClient.invalidateQueries({ queryKey: ['user'] })
    },
  })

  const logoutMutation = useMutation({
    mutationFn: () => api.post<void>('/auth/logout'),
    onSuccess: () => {
      setUser(null)
      queryClient.clear()
    },
  })

  const logoutAllMutation = useMutation({
    mutationFn: () => api.post<void>('/auth/logout-all'),
    onSuccess: () => {
      setUser(null)
      queryClient.clear()
    },
  })

  const login = async (email: string, password: string) => {
    await loginMutation.mutateAsync({ email, password })
  }

  const register = async (email: string, password: string) => {
    await registerMutation.mutateAsync({ email, password })
  }

  const logout = async () => {
    await logoutMutation.mutateAsync()
  }

  const logoutAll = async () => {
    await logoutAllMutation.mutateAsync()
  }

  const refreshUser = async () => {
    await queryClient.invalidateQueries({ queryKey: ['user'] })
  }

  return (
    <AuthContext.Provider value={{ user, loading, login, register, logout, logoutAll, refreshUser }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const context = useContext(AuthContext)
  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider')
  }
  return context
}