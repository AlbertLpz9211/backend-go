// Tipos que viajan por la red. Describen la forma exacta del JSON que devuelve la API
// y la que el cliente envía; no contienen lógica.

export type Prioridad = 'baja' | 'media' | 'alta'

export interface Tarea {
  id: number
  titulo: string
  descripcion: string
  prioridad: Prioridad
  completada: boolean
  vence: string | null
  creada: string
  actualizada: string
}

export interface NuevaTarea {
  titulo: string
  descripcion: string
  prioridad: Prioridad
  vence: string | null
}

export type TareaCompleta = NuevaTarea & { completada: boolean }

export type CambiosTarea = Partial<TareaCompleta>

export interface Pagina<T> {
  datos: T[]
  pagina: number
  limite: number
  total: number
}

export interface Salud {
  estado: string
  bd?: 'ok' | 'error'
  cache?: 'ok' | 'error'
}

export interface Resumen {
  total: number
  pendientes: number
  completadas: number
  vencidas: number
}

export interface Usuario {
  id: number
  nombre: string
  correo: string
}

export interface DatosRegistro {
  nombre: string
  correo: string
  contrasena: string
}

export interface Credenciales {
  correo: string
  contrasena: string
}

export interface RespuestaLogin {
  token: string
  expira_en: number
  usuario: Usuario
}

export type EstadoFiltro = '' | 'pendiente' | 'completada'

export interface FiltrosTareas {
  estado?: EstadoFiltro
  q?: string
  orden?: string
  pagina?: number
}

export interface ResultadoSonda {
  estado: number
  idSolicitud: string | null
  cuerpo: unknown
}
