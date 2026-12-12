// Pruebas de la puerta única hacia la API: URL, consulta, cabeceras, cuerpo, errores y
// reacción a un 401. Toda la red se simula con MSW.
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import {
  MENSAJE_RED,
  peticion,
  sondear,
  ultimoIdSolicitud,
} from './http'
import { CLAVE_TOKEN } from './token'
import type { Salud } from './tipos'
import { BASE } from '../pruebas/manejadores'
import { servidor } from '../pruebas/servidor'
import {
  capturarErrorApi,
  capturarPeticiones,
  escucharSesionRequerida,
  esperarPeticion,
} from '../pruebas/utilidades'

const cuerpoError = {
  error: {
    codigo: 'validacion',
    mensaje: 'Datos inválidos',
    campos: { titulo: 'El título es obligatorio' },
  },
}

describe('peticion', () => {
  it('hace GET a la URL base, devuelve los datos y guarda el X-Request-ID', async () => {
    const respuesta = await peticion<Salud>('GET', '/salud')

    expect(respuesta.estado).toBe(200)
    expect(respuesta.datos).toEqual({ estado: 'ok', bd: 'ok', cache: 'ok' })
    expect(respuesta.cabeceras.get('X-Request-ID')).toBe('req-defecto')
    expect(ultimoIdSolicitud).toBe('req-defecto')
  })

  it('manda solo los parámetros de consulta con valor y sin token si no hay sesión', async () => {
    const captura = capturarPeticiones()

    await peticion('GET', '/api/tareas', {
      consulta: {
        estado: '',
        q: 'pan de molde',
        orden: 'titulo',
        pagina: 2,
        limite: 10,
        vacio: undefined,
        nulo: null,
      },
    })

    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'GET')
    const url = new URL(enviada.url)
    expect(url.origin + url.pathname).toBe(`${BASE}/api/tareas`)
    expect(url.searchParams.get('q')).toBe('pan de molde')
    expect(url.searchParams.get('orden')).toBe('titulo')
    expect(url.searchParams.get('pagina')).toBe('2')
    expect(url.searchParams.get('limite')).toBe('10')
    expect(url.searchParams.has('estado')).toBe(false)
    expect(url.searchParams.has('vacio')).toBe(false)
    expect(url.searchParams.has('nulo')).toBe(false)
    expect(enviada.cabeceras.get('Authorization')).toBeNull()
  })

  it('manda JSON y el token Bearer cuando hay sesión', async () => {
    localStorage.setItem(CLAVE_TOKEN, 'token-abc')
    const captura = capturarPeticiones()

    const respuesta = await peticion('POST', '/api/tareas', {
      cuerpo: {
        titulo: 'Tarea nueva',
        descripcion: 'Con cuerpo JSON',
        prioridad: 'alta',
        vence: null,
      },
    })

    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'POST')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas')
    expect(enviada.cabeceras.get('Authorization')).toBe('Bearer token-abc')
    expect(enviada.cabeceras.get('Content-Type')).toContain('application/json')
    expect(enviada.cuerpo).toEqual({
      titulo: 'Tarea nueva',
      descripcion: 'Con cuerpo JSON',
      prioridad: 'alta',
      vence: null,
    })
    expect(respuesta.estado).toBe(201)
  })

  it('convierte un 422 con campos en ErrorApi', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas/1`, () =>
        HttpResponse.json(cuerpoError, {
          status: 422,
          headers: { 'X-Request-ID': 'req-error' },
        }),
      ),
    )

    const error = await capturarErrorApi(peticion('GET', '/api/tareas/1'))

    expect(error.estado).toBe(422)
    expect(error.codigo).toBe('validacion')
    expect(error.mensaje).toBe('Datos inválidos')
    expect(error.campos).toEqual({ titulo: 'El título es obligatorio' })
    expect(error.idSolicitud).toBe('req-error')
    expect(error.reintentarEn).toBeNull()
  })

  it('usa desconocido y HTTP <estado> cuando el cuerpo no es JSON', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas/1`, () =>
        new HttpResponse('esto no es JSON', {
          status: 500,
          headers: { 'Content-Type': 'text/plain' },
        }),
      ),
    )

    const error = await capturarErrorApi(peticion('GET', '/api/tareas/1'))

    expect(error.estado).toBe(500)
    expect(error.codigo).toBe('desconocido')
    expect(error.mensaje).toBe('HTTP 500')
    expect(error.campos).toBeNull()
  })

  it('usa desconocido cuando el JSON no tiene la forma de error esperada', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas/1`, () =>
        HttpResponse.json({ mensaje: 'otra forma' }, { status: 404 }),
      ),
    )

    const error = await capturarErrorApi(peticion('GET', '/api/tareas/1'))

    expect(error.estado).toBe(404)
    expect(error.codigo).toBe('desconocido')
    expect(error.mensaje).toBe('HTTP 404')
  })

  it('traduce un fallo de red a ErrorApi con estado 0', async () => {
    servidor.use(http.get(`${BASE}/salud`, () => HttpResponse.error()))

    const error = await capturarErrorApi(peticion('GET', '/salud'))

    expect(error.estado).toBe(0)
    expect(error.codigo).toBe('red')
    expect(error.mensaje).toBe(MENSAJE_RED)
    expect(error.idSolicitud).toBeNull()
  })

  it('lee Retry-After en un 429 y devuelve los segundos', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas/1`, () =>
        HttpResponse.json(cuerpoError, {
          status: 429,
          headers: { 'Retry-After': '7', 'X-Request-ID': 'req-429' },
        }),
      ),
    )

    const error = await capturarErrorApi(peticion('GET', '/api/tareas/1'))

    expect(error.estado).toBe(429)
    expect(error.reintentarEn).toBe(7)
    expect(error.idSolicitud).toBe('req-429')
  })

  it('deja reintentarEn en null si Retry-After no es un número legible', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas/1`, () =>
        HttpResponse.json(cuerpoError, {
          status: 429,
          headers: { 'Retry-After': 'en un rato' },
        }),
      ),
    )

    const error = await capturarErrorApi(peticion('GET', '/api/tareas/1'))

    expect(error.estado).toBe(429)
    expect(error.reintentarEn).toBeNull()
  })

  it('ante un 401 borra el token y emite el evento de sesión requerida', async () => {
    const { escucha, detener } = escucharSesionRequerida()
    localStorage.setItem(CLAVE_TOKEN, 'token-viejo')
    servidor.use(
      http.get(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Sin sesión' } },
          { status: 401, headers: { 'X-Request-ID': 'req-401' } },
        ),
      ),
    )

    try {
      const error = await capturarErrorApi(peticion('GET', '/api/tareas'))

      expect(error.estado).toBe(401)
      expect(error.codigo).toBe('no-autenticado')
      expect(escucha).toHaveBeenCalledTimes(1)
      expect(localStorage.getItem(CLAVE_TOKEN)).toBeNull()
    } finally {
      detener()
    }
  })

  it('con sin401 no emite el evento ni borra el token', async () => {
    const { escucha, detener } = escucharSesionRequerida()
    localStorage.setItem(CLAVE_TOKEN, 'token-vivo')
    servidor.use(
      http.get(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Sin sesión' } },
          { status: 401 },
        ),
      ),
    )

    try {
      const error = await capturarErrorApi(
        peticion('GET', '/api/tareas', { sin401: true }),
      )

      expect(error.estado).toBe(401)
      expect(escucha).not.toHaveBeenCalled()
      expect(localStorage.getItem(CLAVE_TOKEN)).toBe('token-vivo')
    } finally {
      detener()
    }
  })
})

describe('sondear', () => {
  it('devuelve estado, idSolicitud y cuerpo sin lanzar', async () => {
    const resultado = await sondear('GET', '/salud')

    expect(resultado.estado).toBe(200)
    expect(resultado.idSolicitud).toBe('req-defecto')
    expect(resultado.cuerpo).toEqual({ estado: 'ok', bd: 'ok', cache: 'ok' })
  })

  it('devuelve el 401 sin emitir el evento de sesión', async () => {
    const { escucha, detener } = escucharSesionRequerida()
    servidor.use(
      http.get(`${BASE}/api/auth/yo`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Falta el token' } },
          { status: 401, headers: { 'X-Request-ID': 'req-yo' } },
        ),
      ),
    )

    try {
      const resultado = await sondear('GET', '/api/auth/yo')

      expect(resultado.estado).toBe(401)
      expect(resultado.idSolicitud).toBe('req-yo')
      expect(resultado.cuerpo).toEqual({
        error: { codigo: 'no-autenticado', mensaje: 'Falta el token' },
      })
      expect(escucha).not.toHaveBeenCalled()
    } finally {
      detener()
    }
  })

  it('devuelve estado 0 cuando la red falla, sin lanzar', async () => {
    servidor.use(http.get(`${BASE}/salud`, () => HttpResponse.error()))

    const resultado = await sondear('GET', '/salud')

    expect(resultado.estado).toBe(0)
    expect(resultado.idSolicitud).toBeNull()
  })

  it('con sinToken no manda la cabecera Authorization', async () => {
    localStorage.setItem(CLAVE_TOKEN, 'token-abc')
    const captura = capturarPeticiones()

    const resultado = await sondear('GET', '/api/auth/yo', undefined, { sinToken: true })

    expect(resultado.estado).toBe(401)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'GET')
    expect(enviada.cabeceras.get('Authorization')).toBeNull()
  })
})
