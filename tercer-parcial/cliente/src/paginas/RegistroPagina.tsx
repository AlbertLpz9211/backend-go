// Pantalla de registro de una cuenta nueva.
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { registrar } from '../api/auth'
import { ErrorApi } from '../api/http'
import { AvisoError } from '../componentes/AvisoError'

export function RegistroPagina() {
  const navegar = useNavigate()
  const [nombre, setNombre] = useState('')
  const [correo, setCorreo] = useState('')
  const [contrasena, setContrasena] = useState('')
  const [error, setError] = useState<ErrorApi | null>(null)
  const [mensaje, setMensaje] = useState<string | null>(null)
  const [enviando, setEnviando] = useState(false)

  async function enviar(evento: React.FormEvent<HTMLFormElement>): Promise<void> {
    evento.preventDefault()
    setEnviando(true)
    setError(null)
    setMensaje(null)
    try {
      await registrar({ nombre, correo, contrasena })
      navegar('/login', { state: { aviso: 'Cuenta creada' } })
    } catch (fallo) {
      if (fallo instanceof ErrorApi) {
        setError(fallo)
        if (fallo.estado === 409) {
          setMensaje('Ese correo ya está registrado')
        }
      }
    } finally {
      setEnviando(false)
    }
  }

  return (
    <section className="row justify-content-center">
      <div className="col-md-6">
        <h1 className="h3 mb-3">Registro</h1>

        {mensaje ? <div className="alert alert-danger">{mensaje}</div> : null}
        {error ? <AvisoError error={error} /> : null}

        <form
          onSubmit={(evento) => {
            void enviar(evento)
          }}
        >
          <div className="mb-3">
            <label htmlFor="nombre" className="form-label">
              Nombre
            </label>
            <input
              id="nombre"
              type="text"
              className="form-control"
              value={nombre}
              onChange={(evento) => setNombre(evento.target.value)}
            />
          </div>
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
          <button type="submit" className="btn btn-primary" disabled={enviando}>
            Crear cuenta
          </button>
        </form>

        <p className="mt-3 mb-0">
          <Link to="/login">¿Ya tienes cuenta? Entra</Link>
        </p>
      </div>
    </section>
  )
}
