// Barra superior con los accesos principales, el estado de la API y la zona de sesión.
import { Link } from 'react-router-dom'
import { useSesion } from '../sesion/SesionContexto'
import { IndicadorSalud } from './IndicadorSalud'

export function BarraNavegacion() {
  const { usuario, requiereLogin, cerrar } = useSesion()

  return (
    <nav className="navbar navbar-expand-lg navbar-dark bg-dark">
      <div className="container-fluid">
        <Link className="navbar-brand" to="/tareas">
          Tareas
        </Link>
        <button
          className="navbar-toggler"
          type="button"
          data-bs-toggle="collapse"
          data-bs-target="#menuPrincipal"
          aria-controls="menuPrincipal"
          aria-expanded="false"
          aria-label="Abrir menú"
        >
          <span className="navbar-toggler-icon" />
        </button>
        <div className="collapse navbar-collapse" id="menuPrincipal">
          <ul className="navbar-nav me-auto mb-2 mb-lg-0">
            <li className="nav-item">
              <Link className="nav-link" to="/tareas">
                Tareas
              </Link>
            </li>
            <li className="nav-item">
              <Link className="nav-link" to="/tareas/nueva">
                Nueva tarea
              </Link>
            </li>
            <li className="nav-item">
              <Link className="nav-link" to="/tablero">
                Tablero
              </Link>
            </li>
            <li className="nav-item">
              <Link className="nav-link" to="/estado">
                Estado de la API
              </Link>
            </li>
          </ul>
          <div className="d-flex align-items-center gap-3">
            <IndicadorSalud />
            {usuario ? (
              <div className="d-flex align-items-center gap-2">
                <span className="navbar-text text-white">Hola, {usuario.nombre}</span>
                <button className="btn btn-outline-light btn-sm" type="button" onClick={cerrar}>
                  Cerrar sesión
                </button>
              </div>
            ) : requiereLogin ? (
              <div className="d-flex align-items-center gap-2">
                <Link className="btn btn-outline-light btn-sm" to="/login">
                  Iniciar sesión
                </Link>
                <Link className="btn btn-light btn-sm" to="/registro">
                  Registrarse
                </Link>
              </div>
            ) : (
              <span className="badge bg-secondary">Sin autenticación</span>
            )}
          </div>
        </div>
      </div>
    </nav>
  )
}
