// Panel de avance: comprueba qué capacidades de la API ya existen y cuáles no.
import { useCallback, useEffect, useState } from 'react'
import { ErrorApi, sondear } from '../api/http'
import {
  actualizarTarea,
  crearTarea,
  eliminarTarea,
  reemplazarTarea,
} from '../api/tareas'
import type { Pagina, Tarea } from '../api/tipos'

type Resultado = 'verde' | 'amarillo' | 'rojo' | 'gris'

interface Fila {
  capacidad: string
  resultado: Resultado
  estado: number | null
  nota: string | null
}

function esPaginaDeTareas(cuerpo: unknown): cuerpo is Pagina<Tarea> {
  if (typeof cuerpo !== 'object' || cuerpo === null) return false
  const posible = cuerpo as Partial<Pagina<Tarea>>
  return (
    Array.isArray(posible.datos) &&
    typeof posible.pagina === 'number' &&
    typeof posible.limite === 'number' &&
    typeof posible.total === 'number'
  )
}

function estadoDe(fallo: unknown): number {
  return fallo instanceof ErrorApi ? fallo.estado : 0
}

function mensajeDe(fallo: unknown): string {
  return fallo instanceof ErrorApi ? fallo.mensaje : 'No se pudo completar la operación'
}

const COLOR: Record<Resultado, string> = {
  verde: 'bg-success',
  amarillo: 'bg-warning text-dark',
  rojo: 'bg-danger',
  gris: 'bg-secondary',
}

export function EstadoApiPagina() {
  const [filas, setFilas] = useState<Fila[]>([])
  const [filasEscritura, setFilasEscritura] = useState<Fila[]>([])

  const ejecutarSondas = useCallback(async () => {
    // La comprobación sin token se lanza cuanto antes; su resultado se pinta al final.
    const promesaYo = sondear('GET', '/api/auth/yo', undefined, { sinToken: true })
    setFilas([])

    const salud = await sondear('GET', '/salud')
    setFilas((actuales) => [
      ...actuales,
      {
        capacidad: 'Salud',
        resultado: salud.estado === 200 ? 'verde' : 'rojo',
        estado: salud.estado,
        nota: salud.idSolicitud
          ? `X-Request-ID: ${salud.idSolicitud}`
          : 'X-Request-ID no legible',
      },
    ])

    const lista = await sondear('GET', '/api/tareas?pagina=1&limite=1')
    let primerId: number | null = null
    let filaLista: Fila
    if (lista.estado === 200 && esPaginaDeTareas(lista.cuerpo)) {
      primerId = lista.cuerpo.datos[0]?.id ?? null
      filaLista = {
        capacidad: 'Lista de tareas',
        resultado: 'verde',
        estado: lista.estado,
        nota: null,
      }
    } else if (lista.estado === 200) {
      filaLista = {
        capacidad: 'Lista de tareas',
        resultado: 'amarillo',
        estado: lista.estado,
        nota: 'Respuesta inesperada',
      }
    } else if (lista.estado === 401) {
      filaLista = {
        capacidad: 'Lista de tareas',
        resultado: 'verde',
        estado: lista.estado,
        nota: 'pide sesión',
      }
    } else {
      filaLista = {
        capacidad: 'Lista de tareas',
        resultado: 'rojo',
        estado: lista.estado,
        nota: null,
      }
    }
    setFilas((actuales) => [...actuales, filaLista])

    if (primerId === null) {
      setFilas((actuales) => [
        ...actuales,
        {
          capacidad: 'Detalle',
          resultado: 'gris',
          estado: null,
          nota: 'sin datos para probar',
        },
      ])
    } else {
      const detalle = await sondear('GET', `/api/tareas/${primerId}`)
      setFilas((actuales) => [
        ...actuales,
        {
          capacidad: 'Detalle',
          resultado: detalle.estado === 200 ? 'verde' : 'rojo',
          estado: detalle.estado,
          nota: null,
        },
      ])
    }

    const resumen = await sondear('GET', '/api/tareas/resumen')
    setFilas((actuales) => [
      ...actuales,
      {
        capacidad: 'Resumen',
        resultado: resumen.estado === 200 ? 'verde' : 'rojo',
        estado: resumen.estado,
        nota: null,
      },
    ])

    const registro = await sondear('POST', '/api/auth/registro', {})
    const registroExiste = ![0, 404, 405].includes(registro.estado)
    setFilas((actuales) => [
      ...actuales,
      {
        capacidad: 'Registro',
        resultado: registroExiste ? 'verde' : 'rojo',
        estado: registro.estado,
        nota: null,
      },
    ])

    const sesion = await sondear('POST', '/api/auth/login', {})
    const sesionExiste = ![0, 404, 405].includes(sesion.estado)
    setFilas((actuales) => [
      ...actuales,
      {
        capacidad: 'Inicio de sesión',
        resultado: sesionExiste ? 'verde' : 'rojo',
        estado: sesion.estado,
        nota: null,
      },
    ])

    const yo = await promesaYo
    let resultadoYo: Resultado = 'rojo'
    if (yo.estado === 401) resultadoYo = 'verde'
    else if (yo.estado === 200) resultadoYo = 'amarillo'
    setFilas((actuales) => [
      ...actuales,
      {
        capacidad: 'Usuario actual',
        resultado: resultadoYo,
        estado: yo.estado,
        nota: null,
      },
    ])
  }, [])

  useEffect(() => {
    void ejecutarSondas()
  }, [ejecutarSondas])

  async function probarEscritura(): Promise<void> {
    if (!window.confirm('¿Crear y borrar una tarea de prueba en la API?')) return
    setFilasEscritura([])

    let creada: Tarea | null = null
    try {
      const resultado = await crearTarea({
        titulo: '[prueba] Tarea de prueba',
        descripcion: 'Tarea creada por el panel de estado',
        prioridad: 'baja',
        vence: null,
      })
      creada = resultado.tarea
      setFilasEscritura((actuales) => [
        ...actuales,
        {
          capacidad: 'Crear',
          resultado: 'verde',
          estado: 201,
          nota: `Location: ${resultado.ubicacion ?? 'no legible'}`,
        },
      ])
    } catch (fallo) {
      setFilasEscritura((actuales) => [
        ...actuales,
        {
          capacidad: 'Crear',
          resultado: 'rojo',
          estado: estadoDe(fallo),
          nota: mensajeDe(fallo),
        },
      ])
      return
    }

    try {
      await reemplazarTarea(creada.id, {
        titulo: '[prueba] Tarea reemplazada',
        descripcion: 'Tarea reemplazada por el panel de estado',
        prioridad: 'media',
        vence: null,
        completada: false,
      })
      setFilasEscritura((actuales) => [
        ...actuales,
        { capacidad: 'Reemplazar', resultado: 'verde', estado: 200, nota: null },
      ])
    } catch (fallo) {
      setFilasEscritura((actuales) => [
        ...actuales,
        {
          capacidad: 'Reemplazar',
          resultado: 'rojo',
          estado: estadoDe(fallo),
          nota: mensajeDe(fallo),
        },
      ])
    }

    try {
      await actualizarTarea(creada.id, { completada: true })
      setFilasEscritura((actuales) => [
        ...actuales,
        { capacidad: 'Marcar', resultado: 'verde', estado: 200, nota: null },
      ])
    } catch (fallo) {
      setFilasEscritura((actuales) => [
        ...actuales,
        {
          capacidad: 'Marcar',
          resultado: 'rojo',
          estado: estadoDe(fallo),
          nota: mensajeDe(fallo),
        },
      ])
    }

    try {
      await eliminarTarea(creada.id)
      setFilasEscritura((actuales) => [
        ...actuales,
        { capacidad: 'Borrar', resultado: 'verde', estado: 204, nota: null },
      ])
    } catch (fallo) {
      setFilasEscritura((actuales) => [
        ...actuales,
        {
          capacidad: 'Borrar',
          resultado: 'rojo',
          estado: estadoDe(fallo),
          nota: mensajeDe(fallo),
        },
      ])
    }
  }

  return (
    <section>
      <div className="d-flex align-items-center justify-content-between mb-3">
        <h1 className="h3 mb-0">Estado de la API</h1>
        <div className="d-flex gap-2">
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => {
              void ejecutarSondas()
            }}
          >
            Volver a probar
          </button>
          <button
            type="button"
            className="btn btn-warning"
            onClick={() => {
              void probarEscritura()
            }}
          >
            Probar escritura
          </button>
        </div>
      </div>

      <TablaResultados filas={filas} />

      {filasEscritura.length > 0 ? (
        <>
          <h2 className="h5 mt-4">Prueba de escritura</h2>
          <TablaResultados filas={filasEscritura} />
        </>
      ) : null}
    </section>
  )
}

function TablaResultados({ filas }: { filas: Fila[] }) {
  return (
    <div className="table-responsive">
      <table className="table table-sm align-middle">
        <thead>
          <tr>
            <th scope="col">Capacidad</th>
            <th scope="col">Resultado</th>
            <th scope="col">HTTP</th>
            <th scope="col">Notas</th>
          </tr>
        </thead>
        <tbody>
          {filas.map((fila, indice) => (
            <tr
              key={`${fila.capacidad}-${indice}`}
              data-capacidad={fila.capacidad}
              data-resultado={fila.resultado}
            >
              <td>{fila.capacidad}</td>
              <td>
                <span className={`badge ${COLOR[fila.resultado]}`}>{fila.resultado}</span>
              </td>
              <td>{fila.estado ?? '—'}</td>
              <td>{fila.nota}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
