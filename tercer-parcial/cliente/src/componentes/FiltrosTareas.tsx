// Controles para filtrar la lista: estado, búsqueda y orden. Cada cambio se refleja en la URL.
import { useEffect, useState } from 'react'
import type { EstadoFiltro, FiltrosTareas } from '../api/tipos'

export interface PropsFiltrosTareas {
  filtros: Required<FiltrosTareas>
  alCambiar: (cambios: Partial<FiltrosTareas>) => void
}

export function FiltrosTareas({ filtros, alCambiar }: PropsFiltrosTareas) {
  const [texto, setTexto] = useState(filtros.q)

  useEffect(() => {
    setTexto(filtros.q)
  }, [filtros.q])

  return (
    <form
      className="row g-3 align-items-end mb-3"
      onSubmit={(evento) => {
        evento.preventDefault()
        alCambiar({ q: texto })
      }}
    >
      <div className="col-sm-6 col-md-3">
        <label htmlFor="filtro-estado" className="form-label">
          Estado
        </label>
        <select
          id="filtro-estado"
          className="form-select"
          value={filtros.estado}
          onChange={(evento) => alCambiar({ estado: evento.target.value as EstadoFiltro })}
        >
          <option value="">Todas</option>
          <option value="pendiente">Pendientes</option>
          <option value="completada">Completadas</option>
        </select>
      </div>
      <div className="col-sm-6 col-md-3">
        <label htmlFor="filtro-busqueda" className="form-label">
          Buscar
        </label>
        <input
          id="filtro-busqueda"
          className="form-control"
          type="text"
          value={texto}
          onChange={(evento) => setTexto(evento.target.value)}
        />
      </div>
      <div className="col-sm-6 col-md-3">
        <button type="submit" className="btn btn-primary">
          Buscar
        </button>
      </div>
      <div className="col-sm-6 col-md-3">
        <label htmlFor="filtro-orden" className="form-label">
          Orden
        </label>
        <select
          id="filtro-orden"
          className="form-select"
          value={filtros.orden}
          onChange={(evento) => alCambiar({ orden: evento.target.value })}
        >
          <option value="-creada">Más recientes</option>
          <option value="creada">Más antiguas</option>
          <option value="titulo">Título</option>
          <option value="-prioridad">Prioridad</option>
          <option value="vence">Vencimiento</option>
        </select>
      </div>
    </form>
  )
}
