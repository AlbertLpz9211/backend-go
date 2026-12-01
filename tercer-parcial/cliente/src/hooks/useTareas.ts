// La lista de tareas vive en la URL: estado, búsqueda, orden y página. Así el usuario puede
// recargar o compartir el enlace y ver exactamente la misma lista.
import { useCallback, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ErrorApi } from '../api/http'
import { listarTareas } from '../api/tareas'
import type { EstadoFiltro, FiltrosTareas, Pagina, Tarea } from '../api/tipos'

const ESTADOS: EstadoFiltro[] = ['', 'pendiente', 'completada']
const ORDENES = ['-creada', 'creada', 'titulo', '-prioridad', 'vence']

function leerEstado(valor: string | null): EstadoFiltro {
  return ESTADOS.includes(valor as EstadoFiltro) ? (valor as EstadoFiltro) : ''
}

function leerPagina(valor: string | null): number {
  const numero = Number(valor)
  return Number.isInteger(numero) && numero > 0 ? numero : 1
}

function leerOrden(valor: string | null): string {
  return valor && ORDENES.includes(valor) ? valor : '-creada'
}

export function useTareas(): {
  pagina: Pagina<Tarea> | null
  cargando: boolean
  error: ErrorApi | null
  filtros: Required<FiltrosTareas>
  cambiarFiltros(cambios: Partial<FiltrosTareas>): void
  irAPagina(numero: number): void
  recargar(): void
} {
  const [parametros, setParametros] = useSearchParams()
  const [pagina, setPagina] = useState<Pagina<Tarea> | null>(null)
  const [cargando, setCargando] = useState(true)
  const [error, setError] = useState<ErrorApi | null>(null)
  const [recarga, setRecarga] = useState(0)

  const filtros: Required<FiltrosTareas> = {
    estado: leerEstado(parametros.get('estado')),
    q: parametros.get('q') ?? '',
    orden: leerOrden(parametros.get('orden')),
    pagina: leerPagina(parametros.get('pagina')),
  }

  const cambiarFiltros = useCallback(
    (cambios: Partial<FiltrosTareas>) => {
      const siguientes: Required<FiltrosTareas> = {
        estado: cambios.estado ?? filtros.estado,
        q: cambios.q ?? filtros.q,
        orden: cambios.orden ?? filtros.orden,
        pagina: cambios.pagina ?? 1,
      }
      const nuevos = new URLSearchParams()
      if (siguientes.estado !== '') nuevos.set('estado', siguientes.estado)
      if (siguientes.q !== '') nuevos.set('q', siguientes.q)
      if (siguientes.orden !== '-creada') nuevos.set('orden', siguientes.orden)
      nuevos.set('pagina', String(siguientes.pagina))
      setParametros(nuevos)
    },
    [filtros.estado, filtros.q, filtros.orden, setParametros],
  )

  const irAPagina = useCallback(
    (numero: number) => {
      cambiarFiltros({ pagina: numero })
    },
    [cambiarFiltros],
  )

  const recargar = useCallback(() => {
    setRecarga((valor) => valor + 1)
  }, [])

  useEffect(() => {
    let vigente = true
    setCargando(true)
    setError(null)

    void listarTareas({
      estado: filtros.estado,
      q: filtros.q,
      orden: filtros.orden,
      pagina: filtros.pagina,
    })
      .then((resultado) => {
        if (vigente) setPagina(resultado)
      })
      .catch((fallo: unknown) => {
        if (!vigente) return
        setError(
          fallo instanceof ErrorApi
            ? fallo
            : new ErrorApi({
                estado: 0,
                codigo: 'desconocido',
                mensaje: 'No se pudo cargar la lista',
              }),
        )
      })
      .finally(() => {
        if (vigente) setCargando(false)
      })

    return () => {
      vigente = false
    }
  }, [filtros.estado, filtros.q, filtros.orden, filtros.pagina, recarga])

  return { pagina, cargando, error, filtros, cambiarFiltros, irAPagina, recargar }
}
