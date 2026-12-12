// Las pantallas de tareas necesitan listar con filtros y paginación, consultar una tarea,
// crearla, reemplazarla, cambiar campos sueltos, borrarla y obtener los totales del tablero.
import { peticion } from './http'
import type {
  CambiosTarea,
  FiltrosTareas,
  NuevaTarea,
  Pagina,
  Resumen,
  Tarea,
  TareaCompleta,
} from './tipos'

export async function listarTareas(filtros?: FiltrosTareas): Promise<Pagina<Tarea>> {
  const respuesta = await peticion<Pagina<Tarea>>('GET', '/api/tareas', {
    consulta: {
      estado: filtros?.estado,
      q: filtros?.q,
      orden: filtros?.orden || '-creada',
      pagina: filtros?.pagina,
      limite: 10,
    },
  })
  return respuesta.datos
}

export async function obtenerTarea(id: number): Promise<Tarea> {
  const respuesta = await peticion<Tarea>('GET', `/api/tareas/${id}`)
  return respuesta.datos
}

export async function crearTarea(
  nueva: NuevaTarea,
): Promise<{ tarea: Tarea; ubicacion: string | null }> {
  const respuesta = await peticion<Tarea>('POST', '/api/tareas', { cuerpo: nueva })
  return {
    tarea: respuesta.datos,
    ubicacion: respuesta.cabeceras.get('Location'),
  }
}

export async function reemplazarTarea(id: number, tarea: TareaCompleta): Promise<Tarea> {
  const respuesta = await peticion<Tarea>('PUT', `/api/tareas/${id}`, { cuerpo: tarea })
  return respuesta.datos
}

export async function actualizarTarea(id: number, cambios: CambiosTarea): Promise<Tarea> {
  const respuesta = await peticion<Tarea>('PATCH', `/api/tareas/${id}`, { cuerpo: cambios })
  return respuesta.datos
}

export async function eliminarTarea(id: number): Promise<void> {
  await peticion<void>('DELETE', `/api/tareas/${id}`)
}

export async function obtenerResumen(): Promise<Resumen> {
  const respuesta = await peticion<Resumen>('GET', '/api/tareas/resumen')
  return respuesta.datos
}
