import { type ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useAuth } from '../contexts/AuthContext'

interface ProtectedRouteProps {
  children: ReactNode
  loginPath?: string
  loadingComponent?: ReactNode
}

export function ProtectedRoute({
  children,
  loginPath = '/login',
  loadingComponent,
}: ProtectedRouteProps) {
  const { user, isLoading } = useAuth()
  const { pathname, search } = useLocation()

  if (isLoading) {
    return loadingComponent ?? (
      <div className="flex items-center justify-center min-h-screen">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
      </div>
    )
  }

  // Login goes on to where the user was going.
  if (!user) {
    const next = pathname + search
    return <Navigate to={next === '/' ? loginPath : `${loginPath}?${new URLSearchParams({ next })}`} replace />
  }

  return <>{children}</>
}
