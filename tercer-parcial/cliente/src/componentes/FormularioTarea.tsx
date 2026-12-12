// Formulario compartido por crear y editar. No valida en el cliente: la validación es
// responsabilidad del servidor y sus errores por campo se pintan al recibir un 422.
import { useEffect, useState } from 'react'
import type { Prioridad, TareaCompleta } from '../api/tipos'

const VACIA: TareaCompleta = {
  titulo: '',
  descripcion: '',
  prioridad: 'media',
  vence: null,
  completada: false,
}

function normalizar(tarea: TareaCompleta): TareaCompleta {
  return {
    titulo: tarea.titulo,
    descripcion: tarea.descripcion,
    prioridad: tarea.prioridad,
    vence: tarea.vence,
    completada: tarea.completada,
  }
}

export function FormularioTarea({
  inicial,
  modoEdicion,
  alEnviar,
  errores,
  enviando,
}: {
  inicial?: TareaCompleta
  modoEdicion?: boolean
  alEnviar: (tarea: TareaCompleta) => Promise<void>
  errores?: Record<string, string> | null
  enviando?: boolean
}) {
  const [valores, setValores] = useState<TareaCompleta>(() =>
    inicial ? normalizar(inicial) : VACIA,
  )

  useEffect(() => {
    if (inicial) setValores(normalizar(inicial))
  }, [inicial])

  function cambiar<K extends keyof TareaCompleta>(campo: K, valor: TareaCompleta[K]): void {
    setValores((actuales) => ({ ...actuales, [campo]: valor }))
  }

  function clase(campo: string): string {
    return `form-control${errores?.[campo] ? ' is-invalid' : ''}`
  }

  return (
    // Sin validación en el cliente: la validación es responsabilidad del servidor.
    <form
      noValidate
      onSubmit={(evento) => {
        evento.preventDefault()
        void alEnviar(valores)
      }}
    >
      <div className="mb-3">
        <label htmlFor="titulo" className="form-label">
          Título
        </label>
        <input
          id="titulo"
          name="titulo"
          type="text"
          className={clase('titulo')}
          value={valores.titulo}
          onChange={(evento) => cambiar('titulo', evento.target.value)}
        />
        {errores?.titulo ? <div className="invalid-feedback">{errores.titulo}</div> : null}
      </div>

      <div className="mb-3">
        <label htmlFor="descripcion" className="form-label">
          Descripción
        </label>
        <textarea
          id="descripcion"
          name="descripcion"
          className={clase('descripcion')}
          rows={3}
          value={valores.descripcion}
          onChange={(evento) => cambiar('descripcion', evento.target.value)}
        />
        {errores?.descripcion ? (
          <div className="invalid-feedback">{errores.descripcion}</div>
        ) : null}
      </div>

      <div className="mb-3">
        <label htmlFor="prioridad" className="form-label">
          Prioridad
        </label>
        <select
          id="prioridad"
          name="prioridad"
          className={clase('prioridad')}
          value={valores.prioridad}
          onChange={(evento) => cambiar('prioridad', evento.target.value as Prioridad)}
        >
          <option value="baja">Baja</option>
          <option value="media">Media</option>
          <option value="alta">Alta</option>
        </select>
        {errores?.prioridad ? (
          <div className="invalid-feedback">{errores.prioridad}</div>
        ) : null}
      </div>

      <div className="mb-3">
        <label htmlFor="vence" className="form-label">
          Vence
        </label>
        <input
          id="vence"
          name="vence"
          type="date"
          className={clase('vence')}
          value={valores.vence ?? ''}
          onChange={(evento) => cambiar('vence', evento.target.value === '' ? null : evento.target.value)}
        />
        {errores?.vence ? <div className="invalid-feedback">{errores.vence}</div> : null}
      </div>

      {modoEdicion ? (
        <div className="mb-3 form-check">
          <input
            id="completada"
            name="completada"
            type="checkbox"
            className={`form-check-input${errores?.completada ? ' is-invalid' : ''}`}
            checked={valores.completada}
            onChange={(evento) => cambiar('completada', evento.target.checked)}
          />
          <label htmlFor="completada" className="form-check-label">
            Completada
          </label>
          {errores?.completada ? (
            <div className="invalid-feedback">{errores.completada}</div>
          ) : null}
        </div>
      ) : null}

      <button type="submit" className="btn btn-primary" disabled={enviando}>
        Guardar
      </button>
    </form>
  )
}
