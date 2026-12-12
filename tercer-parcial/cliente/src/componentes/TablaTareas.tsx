// Tabla de tareas con la casilla de completada, las insignias de prioridad y las acciones.
import { Link } from 'react-router-dom'
import type { Prioridad, Tarea } from '../api/tipos'

export interface PropsTablaTareas {
  tareas: Tarea[]
  alAlternarCompletada: (tarea: Tarea, completada: boolean) => void
  alEditar: (tarea: Tarea) => void
  alBorrar: (tarea: Tarea) => void
}

const COLOR_PRIORIDAD: Record<Prioridad, string> = {
  baja: 'bg-secondary',
  media: 'bg-warning',
  alta: 'bg-danger',
}

export function TablaTareas({
  tareas,
  alAlternarCompletada,
  alEditar,
  alBorrar,
}: PropsTablaTareas) {
  return (
    <div className="table-responsive">
      <table className="table table-striped align-middle">
        <thead>
          <tr>
            <th scope="col">Completada</th>
            <th scope="col">Título</th>
            <th scope="col">Prioridad</th>
            <th scope="col">Vence</th>
            <th scope="col">Acciones</th>
          </tr>
        </thead>
        <tbody>
          {tareas.map((tarea) => (
            <tr key={tarea.id}>
              <td>
                <input
                  type="checkbox"
                  className="form-check-input"
                  aria-label={`Completada: ${tarea.titulo}`}
                  checked={tarea.completada}
                  onChange={(evento) =>
                    alAlternarCompletada(tarea, evento.target.checked)
                  }
                />
              </td>
              <td>
                <Link to={`/tareas/${tarea.id}`}>{tarea.titulo}</Link>
              </td>
              <td>
                <span className={`badge ${COLOR_PRIORIDAD[tarea.prioridad]}`}>
                  {tarea.prioridad}
                </span>
              </td>
              <td>{tarea.vence ?? '—'}</td>
              <td>
                <button
                  type="button"
                  className="btn btn-outline-primary btn-sm me-2"
                  onClick={() => alEditar(tarea)}
                >
                  Editar
                </button>
                <button
                  type="button"
                  className="btn btn-outline-danger btn-sm"
                  onClick={() => alBorrar(tarea)}
                >
                  Borrar
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
