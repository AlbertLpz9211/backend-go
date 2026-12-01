// El cliente necesita una única puerta de entrada a la API: arma la URL base, adjunta el
// token si existe, manda y recibe JSON, y convierte cualquier fallo en un ErrorApi que las
// pantallas puedan mostrar. También necesita saber si la sesión caducó (401) y cuánto
// esperar cuando la API responde 429.
import { URL_API } from '../config'
import { borrarToken, leerToken } from './token'
import type { ResultadoSonda } from './tipos'

export const EVENTO_SESION_REQUERIDA = 'tareas:sesion-requerida'
export const MENSAJE_RED =
  'No se pudo contactar la API. ¿Está encendida? ¿Permite CORS desde este origen?'

export class ErrorApi extends Error {
  estado: number
  codigo: string
  mensaje: string
  campos: Record<string, string> | null
  idSolicitud: string | null
  reintentarEn: number | null

  constructor(datos: {
    estado: number
    codigo: string
    mensaje: string
    campos?: Record<string, string> | null
    idSolicitud?: string | null
    reintentarEn?: number | null
  }) {
    super(datos.mensaje)
    this.name = 'ErrorApi'
    this.estado = datos.estado
    this.codigo = datos.codigo
    this.mensaje = datos.mensaje
    this.campos = datos.campos ?? null
    this.idSolicitud = datos.idSolicitud ?? null
    this.reintentarEn = datos.reintentarEn ?? null
  }
}

export let ultimoIdSolicitud: string | null = null

export interface OpcionesPeticion {
  cuerpo?: unknown
  consulta?: Record<string, string | number | undefined | null>
  sin401?: boolean
}

export interface RespuestaApi<T> {
  datos: T
  estado: number
  cabeceras: Headers
}

function construirUrl(
  ruta: string,
  consulta?: Record<string, string | number | undefined | null>,
): URL {
  const base = URL_API.replace(/\/+$/, '')
  const camino = ruta.startsWith('/') ? ruta : `/${ruta}`
  const url = new URL(`${base}${camino}`)
  if (consulta) {
    for (const [clave, valor] of Object.entries(consulta)) {
      if (valor === undefined || valor === null) continue
      const texto = String(valor)
      if (texto === '') continue
      url.searchParams.set(clave, texto)
    }
  }
  return url
}

function cabecerasBase(conCuerpo: boolean, sinToken: boolean): Headers {
  const cabeceras = new Headers()
  cabeceras.set('Accept', 'application/json')
  if (conCuerpo) {
    cabeceras.set('Content-Type', 'application/json')
  }
  if (!sinToken) {
    const token = leerToken()
    if (token) {
      cabeceras.set('Authorization', `Bearer ${token}`)
    }
  }
  return cabeceras
}

function leerRetryAfter(cabeceras: Headers): number | null {
  const valor = cabeceras.get('Retry-After')
  if (valor === null) return null
  const segundos = Number(valor)
  return Number.isFinite(segundos) ? segundos : null
}

function interpretarCuerpo(texto: string): unknown {
  if (texto === '') return null
  try {
    return JSON.parse(texto) as unknown
  } catch {
    return texto
  }
}

function esObjeto(valor: unknown): valor is Record<string, unknown> {
  return typeof valor === 'object' && valor !== null
}

export async function peticion<T>(
  metodo: string,
  ruta: string,
  opciones?: OpcionesPeticion,
): Promise<RespuestaApi<T>> {
  const conCuerpo = opciones?.cuerpo !== undefined
  const url = construirUrl(ruta, opciones?.consulta)
  const cabeceras = cabecerasBase(conCuerpo, false)

  let respuesta: Response
  try {
    respuesta = await fetch(url, {
      method: metodo,
      headers: cabeceras,
      body: conCuerpo ? JSON.stringify(opciones?.cuerpo) : undefined,
    })
  } catch {
    throw new ErrorApi({
      estado: 0,
      codigo: 'red',
      mensaje: MENSAJE_RED,
    })
  }

  const idSolicitud = respuesta.headers.get('X-Request-ID')
  ultimoIdSolicitud = idSolicitud

  const texto = await respuesta.text()
  const cuerpo = interpretarCuerpo(texto)

  if (!respuesta.ok) {
    let codigo = 'desconocido'
    let mensaje = `HTTP ${respuesta.status}`
    let campos: Record<string, string> | null = null

    if (esObjeto(cuerpo) && esObjeto(cuerpo.error)) {
      const detalle = cuerpo.error
      if (typeof detalle.codigo === 'string' && typeof detalle.mensaje === 'string') {
        codigo = detalle.codigo
        mensaje = detalle.mensaje
        if (esObjeto(detalle.campos)) {
          campos = detalle.campos as Record<string, string>
        }
      }
    }

    if (respuesta.status === 401 && !opciones?.sin401) {
      borrarToken()
      window.dispatchEvent(new Event(EVENTO_SESION_REQUERIDA))
    }

    throw new ErrorApi({
      estado: respuesta.status,
      codigo,
      mensaje,
      campos,
      idSolicitud,
      reintentarEn: respuesta.status === 429 ? leerRetryAfter(respuesta.headers) : null,
    })
  }

  return {
    datos: cuerpo as T,
    estado: respuesta.status,
    cabeceras: respuesta.headers,
  }
}

export async function sondear(
  metodo: string,
  ruta: string,
  cuerpo?: unknown,
  opciones?: { sinToken?: boolean },
): Promise<ResultadoSonda> {
  const conCuerpo = cuerpo !== undefined
  const url = construirUrl(ruta)
  const cabeceras = cabecerasBase(conCuerpo, opciones?.sinToken ?? false)

  try {
    const respuesta = await fetch(url, {
      method: metodo,
      headers: cabeceras,
      body: conCuerpo ? JSON.stringify(cuerpo) : undefined,
    })
    const texto = await respuesta.text()
    return {
      estado: respuesta.status,
      idSolicitud: respuesta.headers.get('X-Request-ID'),
      cuerpo: interpretarCuerpo(texto),
    }
  } catch {
    return { estado: 0, idSolicitud: null, cuerpo: null }
  }
}
