// Pantalla de inicio de sesión; admite volver a la ruta que originó el 401.
import { useEffect, useState } from 'react'
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { iniciarSesion } from '../api/auth'
import { ErrorApi } from '../api/http'
import { AvisoError } from '../componentes/AvisoError'
import { useSesion } from '../sesion/SesionContexto'

export function LoginPagina() {
  const navegar = useNavigate()
  const ubicacion = useLocation()
  const [parametros] = useSearchParams()
  const { iniciar } = useSesion()
  const [correo, setCorreo] = useState('')
  const [contrasena, setContrasena] = useState('')
  const [error, setError] = useState<ErrorApi | null>(null)
  const [mensaje, setMensaje] = useState<string | null>(null)
  const [segundos, setSegundos] = useState<number | null>(null)
  const [enviando, setEnviando] = useState(false)

  const aviso = (ubicacion.state as { aviso?: string } | null)?.aviso
  const volver = parametros.get('volver') ?? '/tareas'

  useEffect(() => {
    if (segundos === null) return
    if (segundos <= 0) {
      setSegundos(null)
      return
    }
    const temporizador = setTimeout(() => {
      setSegundos((actuales) => (actuales === null ? null : actuales - 1))
    }, 1000)
    return () => clearTimeout(temporizador)
  }, [segundos])

  async function enviar(evento: React.FormEvent<HTMLFormElement>): Promise<void> {
    evento.preventDefault()
    setEnviando(true)
    setError(null)
    setMensaje(null)
    try {
      const respuesta = await iniciarSesion({ correo, contrasena })
      iniciar(respuesta.token, respuesta.usuario)
      navegar(volver, { replace: true })
    } catch (fallo) {
      if (fallo instanceof ErrorApi) {
        setError(fallo)
        if (fallo.estado === 401) {
          setMensaje('Correo o contraseña incorrectos')
        } else if (fallo.estado === 429) {
          setSegundos(fallo.reintentarEn ?? 0)
        }
      }
    } finally {
      setEnviando(false)
    }
  }

  return (
    <section className="row justify-content-center">
      <div className="col-md-6">
        <h1 className="h3 mb-3">Iniciar sesión</h1>

        {aviso ? <div className="alert alert-success">{aviso}</div> : null}
        {mensaje ? <div className="alert alert-danger">{mensaje}</div> : null}
        {error ? <AvisoError error={error} /> : null}
        {segundos !== null ? (
          <div className="alert alert-warning">
            Demasiados intentos. Intenta de nuevo en {segundos} s
          </div>
        ) : null}

        <form
          onSubmit={(evento) => {
            void enviar(evento)
          }}
        >
          <div className="mb-3">
            <label htmlFor="correo" className="form-label">
              Correo
            </label>
            <input
              id="correo"
              type="email"
              className="form-control"
              value={correo}
              onChange={(evento) => setCorreo(evento.target.value)}
            />
          </div>
          <div className="mb-3">
            <label htmlFor="contrasena" className="form-label">
              Contraseña
            </label>
            <input
              id="contrasena"
              type="password"
              className="form-control"
              value={contrasena}
              onChange={(evento) => setContrasena(evento.target.value)}
            />
          </div>
          <button
            type="submit"
            className="btn btn-primary"
            disabled={enviando || (segundos !== null && segundos > 0)}
          >
            Entrar
          </button>
        </form>

        <p className="mt-3 mb-0">
          <Link to="/registro">¿No tienes cuenta? Crea una</Link>
        </p>
      </div>
    </section>
  )
}
