// Protege las pantallas que necesitan sesión cuando la API ya la exige, sin impedir que la
// aplicación se use mientras la API todavía no tiene autenticación.
import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useSesion } from './SesionContexto'

export function RutaProtegida({ children }: { children: ReactNode }) {
  const { requiereLogin, token } = useSesion()
  const ubicacion = useLocation()

  if (requiereLogin && !token) {
    const volver = encodeURIComponent(ubicacion.pathname + ubicacion.search)
    return <Navigate to={`/login?volver=${volver}`} replace />
  }

  return <>{children}</>
}
