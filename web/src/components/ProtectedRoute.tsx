import type { ReactNode } from 'react'
import { Navigate } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'

export function ProtectedRoute({ children }: { children: ReactNode }) {
  const { usuario, carregando } = useAuth()

  if (carregando) {
    return (
      <div className="flex justify-center py-16 text-neutral-500">Carregando…</div>
    )
  }
  if (!usuario) {
    return <Navigate to="/login" replace />
  }
  return <>{children}</>
}
