// La aplicación puede funcionar sin autenticación (las primeras versiones de la API no la
// exigen), pero debe reaccionar cuando la API responde 401: pedir sesión y conservar la ruta
// en la que estaba el usuario para volver después del login.
import { createContext, useContext, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { EVENTO_SESION_REQUERIDA } from '../api/http'
import { obtenerUsuarioActual } from '../api/auth'
import { borrarToken, guardarToken, leerToken } from '../api/token'
import type { Usuario } from '../api/tipos'

export interface ContextoSesion {
  usuario: Usuario | null
  token: string | null
  requiereLogin: boolean
  iniciar(token: string, usuario: Usuario): void
  cerrar(): void
}

const Contexto = createContext<ContextoSesion | null>(null)

export function SesionProveedor({ children }: { children: ReactNode }) {
  const [token, setToken] = useState<string | null>(() => leerToken())
  const [usuario, setUsuario] = useState<Usuario | null>(null)
  const [requiereLogin, setRequiereLogin] = useState(false)
  const navegar = useNavigate()
  const ubicacion = useLocation()
  const rutaActual = useRef(ubicacion.pathname + ubicacion.search)
  rutaActual.current = ubicacion.pathname + ubicacion.search

  useEffect(() => {
    const manejarSesionRequerida = () => {
      setRequiereLogin(true)
      setToken(null)
      setUsuario(null)
      const destino = `/login?volver=${encodeURIComponent(rutaActual.current)}`
      navegar(destino, { replace: true })
    }
    window.addEventListener(EVENTO_SESION_REQUERIDA, manejarSesionRequerida)
    return () => window.removeEventListener(EVENTO_SESION_REQUERIDA, manejarSesionRequerida)
  }, [navegar])

  useEffect(() => {
    if (!token) return
    let vigente = true
    void obtenerUsuarioActual()
      .then((encontrado) => {
        if (vigente) setUsuario(encontrado)
      })
      .catch(() => {
        if (vigente) {
          setUsuario(null)
          setToken(null)
        }
      })
    return () => {
      vigente = false
    }
  }, [token])

  function iniciar(nuevoToken: string, nuevoUsuario: Usuario): void {
    guardarToken(nuevoToken)
    setToken(nuevoToken)
    setUsuario(nuevoUsuario)
  }

  function cerrar(): void {
    borrarToken()
    setToken(null)
    setUsuario(null)
    navegar('/login')
  }

  return (
    <Contexto.Provider value={{ usuario, token, requiereLogin, iniciar, cerrar }}>
      {children}
    </Contexto.Provider>
  )
}

export function useSesion(): ContextoSesion {
  const contexto = useContext(Contexto)
  if (!contexto) {
    throw new Error('useSesion debe usarse dentro de SesionProveedor')
  }
  return contexto
}
