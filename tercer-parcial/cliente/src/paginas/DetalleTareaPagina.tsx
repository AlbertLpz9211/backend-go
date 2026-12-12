// Pantalla de detalle de una tarea con todos sus campos y acciones.
import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { ErrorApi } from '../api/http'
import { eliminarTarea, obtenerTarea } from '../api/tareas'
import type { Tarea } from '../api/tipos'
import { AvisoError } from '../componentes/AvisoError'
import { ConfirmarBorrado } from '../componentes/ConfirmarBorrado'

export function DetalleTareaPagina() {
  const { id } = useParams()
  const navegar = useNavigate()
  const numero = Number(id)
  const [tarea, setTarea] = useState<Tarea | null>(null)
  const [error, setError] = useState<ErrorApi | null>(null)
  const [cargando, setCargando] = useState(true)
  const [porBorrar, setPorBorrar] = useState(false)

  useEffect(() => {
    let vigente = true
    if (!Number.isInteger(numero)) {
      setCargando(false)
      setError(
        new ErrorApi({
          estado: 404,
          codigo: 'no-encontrada',
          mensaje: 'La tarea no existe',
        }),
      )
      return
    }

    setCargando(true)
    setError(null)
    void obtenerTarea(numero)
      .then((encontrada) => {
        if (vigente) setTarea(encontrada)
      })
      .catch((fallo: unknown) => {
        if (vigente && fallo instanceof ErrorApi) setError(fallo)
      })
      .finally(() => {
        if (vigente) setCargando(false)
      })

    return () => {
      vigente = false
    }
  }, [numero])

  async function borrar(): Promise<void> {
    setPorBorrar(false)
    try {
      await eliminarTarea(numero)
      navegar('/tareas')
    } catch (fallo) {
      if (fallo instanceof ErrorApi) setError(fallo)
    }
  }

  if (cargando) {
    return <p>Cargando…</p>
  }

  if (!tarea) {
    if (error?.estado === 404) {
      return <h1 className="h3">La tarea no existe</h1>
    }
    return error ? <AvisoError error={error} /> : <p>La tarea no existe</p>
  }

  return (
    <section>
      <h1 className="h3 mb-3">{tarea.titulo}</h1>
      {error ? <AvisoError error={error} /> : null}

      <dl className="row">
        <dt className="col-sm-3">Descripción</dt>
        <dd className="col-sm-9">{tarea.descripcion}</dd>

        <dt className="col-sm-3">Prioridad</dt>
        <dd className="col-sm-9">
          <span
            className={`badge ${
              tarea.prioridad === 'alta'
                ? 'bg-danger'
                : tarea.prioridad === 'media'
                  ? 'bg-warning text-dark'
                  : 'bg-secondary'
            }`}
          >
            {tarea.prioridad}
          </span>
        </dd>

        <dt className="col-sm-3">Vence</dt>
        <dd className="col-sm-9">{tarea.vence ?? '—'}</dd>

        <dt className="col-sm-3">Completada</dt>
        <dd className="col-sm-9">{tarea.completada ? 'Sí' : 'No'}</dd>

        <dt className="col-sm-3">Creada</dt>
        <dd className="col-sm-9">{tarea.creada}</dd>

        <dt className="col-sm-3">Actualizada</dt>
        <dd className="col-sm-9">{tarea.actualizada}</dd>
      </dl>

      <div className="d-flex gap-2">
        <button
          type="button"
          className="btn btn-primary"
          onClick={() => navegar(`/tareas/${tarea.id}/editar`)}
        >
          Editar
        </button>
        <button type="button" className="btn btn-danger" onClick={() => setPorBorrar(true)}>
          Borrar
        </button>
        <button type="button" className="btn btn-secondary" onClick={() => navegar('/tareas')}>
          Volver
        </button>
      </div>

      <ConfirmarBorrado
        abierto={porBorrar}
        titulo={tarea.titulo}
        alConfirmar={() => {
          void borrar()
        }}
        alCancelar={() => setPorBorrar(false)}
      />
    </section>
  )
}
