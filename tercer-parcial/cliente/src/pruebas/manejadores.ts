// Respuestas simuladas de la API para todas las pruebas. Cada prueba puede sustituir un
// manejador con `servidor.use(...)` para provocar errores concretos.
import { http, HttpResponse } from 'msw'
import type {
  DatosRegistro,
  NuevaTarea,
  Pagina,
  Resumen,
  Salud,
  Tarea,
  TareaCompleta,
  Usuario,
} from '../api/tipos'

export const BASE = 'http://api.prueba'

const ID_SOLICITUD = 'req-defecto'

export const tareaEjemplo: Tarea = {
  id: 1,
  titulo: 'Comprar pan',
  descripcion: 'Ir a la panadería del barrio',
  prioridad: 'media',
  completada: false,
  vence: '2030-01-15',
  creada: '2025-01-01T10:00:00.000Z',
  actualizada: '2025-01-02T11:30:00.000Z',
}

export const tareaAlta: Tarea = {
  id: 2,
  titulo: 'Pagar la luz',
  descripcion: 'Antes de que corten el servicio',
  prioridad: 'alta',
  completada: true,
  vence: '2029-12-31',
  creada: '2025-02-01T09:00:00.000Z',
  actualizada: '2025-02-02T09:15:00.000Z',
}

export const tareaBaja: Tarea = {
  id: 3,
  titulo: 'Regar las plantas',
  descripcion: 'Solo las de la sala',
  prioridad: 'baja',
  completada: false,
  vence: null,
  creada: '2025-03-01T08:00:00.000Z',
  actualizada: '2025-03-01T08:00:00.000Z',
}

export const paginaEjemplo: Pagina<Tarea> = {
  datos: [tareaEjemplo, tareaAlta, tareaBaja],
  pagina: 1,
  limite: 10,
  total: 23,
}

export const usuarioEjemplo: Usuario = {
  id: 7,
  nombre: 'Ana',
  correo: 'ana@ejemplo.com',
}

export const resumenEjemplo: Resumen = {
  total: 10,
  pendientes: 6,
  completadas: 3,
  vencidas: 1,
}

function responder(cuerpo: object, estado = 200, cabeceras: Record<string, string> = {}) {
  return HttpResponse.json(cuerpo as Record<string, unknown>, {
    status: estado,
    headers: { 'X-Request-ID': ID_SOLICITUD, ...cabeceras },
  })
}

function error(codigo: string, mensaje: string, campos?: Record<string, string>) {
  return { error: { codigo, mensaje, ...(campos ? { campos } : {}) } }
}

export const manejadores = [
  http.get(`${BASE}/salud`, () => {
    const salud: Salud = { estado: 'ok', bd: 'ok', cache: 'ok' }
    return responder(salud)
  }),

  http.get(`${BASE}/api/tareas/resumen`, () => responder(resumenEjemplo)),

  http.get(`${BASE}/api/tareas`, () => responder(paginaEjemplo)),

  http.get(`${BASE}/api/tareas/:id`, ({ params }) => {
    const tarea: Tarea = { ...tareaEjemplo, id: Number(params.id) }
    return responder(tarea)
  }),

  http.post(`${BASE}/api/tareas`, async ({ request }) => {
    const nueva = (await request.json()) as NuevaTarea
    const tarea: Tarea = {
      ...tareaEjemplo,
      ...nueva,
      id: 42,
      completada: false,
      creada: '2025-05-01T00:00:00.000Z',
      actualizada: '2025-05-01T00:00:00.000Z',
    }
    return responder(tarea, 201, { Location: '/api/tareas/42' })
  }),

  http.put(`${BASE}/api/tareas/:id`, async ({ request, params }) => {
    const completa = (await request.json()) as TareaCompleta
    const tarea: Tarea = {
      ...tareaEjemplo,
      ...completa,
      id: Number(params.id),
      creada: tareaEjemplo.creada,
      actualizada: '2025-05-02T00:00:00.000Z',
    }
    return responder(tarea)
  }),

  http.patch(`${BASE}/api/tareas/:id`, async ({ request, params }) => {
    const cambios = (await request.json()) as Partial<TareaCompleta>
    const tarea: Tarea = {
      ...tareaEjemplo,
      ...cambios,
      id: Number(params.id),
      creada: tareaEjemplo.creada,
      actualizada: '2025-05-03T00:00:00.000Z',
    }
    return responder(tarea)
  }),

  http.delete(`${BASE}/api/tareas/:id`, () => {
    return new HttpResponse(null, {
      status: 204,
      headers: { 'X-Request-ID': ID_SOLICITUD },
    })
  }),

  http.post(`${BASE}/api/auth/registro`, async ({ request }) => {
    const datos = (await request.json()) as DatosRegistro
    const usuario: Usuario = {
      id: usuarioEjemplo.id,
      nombre: datos.nombre ?? usuarioEjemplo.nombre,
      correo: datos.correo ?? usuarioEjemplo.correo,
    }
    return responder(usuario, 201)
  }),

  http.post(`${BASE}/api/auth/login`, () =>
    responder({ token: 'token-prueba', expira_en: 3600, usuario: usuarioEjemplo }),
  ),

  http.get(`${BASE}/api/auth/yo`, ({ request }) => {
    if (!request.headers.get('Authorization')) {
      return responder(error('no-autenticado', 'Falta el token de sesión'), 401)
    }
    return responder(usuarioEjemplo)
  }),
]
