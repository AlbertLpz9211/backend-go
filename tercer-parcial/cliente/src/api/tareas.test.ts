// Pruebas de las operaciones de tareas: rutas, filtros, cuerpos y lectura de Location.
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import {
  actualizarTarea,
  crearTarea,
  eliminarTarea,
  listarTareas,
  obtenerResumen,
  obtenerTarea,
  reemplazarTarea,
} from './tareas'
import type { NuevaTarea, TareaCompleta } from './tipos'
import { BASE, paginaEjemplo, resumenEjemplo, tareaEjemplo } from '../pruebas/manejadores'
import { servidor } from '../pruebas/servidor'
import { capturarPeticiones, esperarPeticion } from '../pruebas/utilidades'

const nueva: NuevaTarea = {
  titulo: 'Tarea creada',
  descripcion: 'Descripción de la tarea',
  prioridad: 'alta',
  vence: '2031-06-30',
}

const completa: TareaCompleta = {
  titulo: 'Tarea reemplazada',
  descripcion: 'Todos los campos',
  prioridad: 'baja',
  vence: null,
  completada: true,
}

function esTarea(peticion: { metodo: string; url: string }): boolean {
  return peticion.metodo === 'GET' && new URL(peticion.url).pathname === '/api/tareas'
}

describe('listarTareas', () => {
  it('sin filtros pide orden -creada y límite 10, omitiendo los vacíos', async () => {
    const captura = capturarPeticiones()

    const pagina = await listarTareas()

    expect(pagina).toEqual(paginaEjemplo)
    const enviada = await esperarPeticion(captura.peticiones, esTarea)
    const url = new URL(enviada.url)
    expect(url.searchParams.get('orden')).toBe('-creada')
    expect(url.searchParams.get('limite')).toBe('10')
    expect(url.searchParams.has('estado')).toBe(false)
    expect(url.searchParams.has('q')).toBe(false)
    expect(url.searchParams.has('pagina')).toBe(false)
  })

  it('manda estado, búsqueda, orden y página cuando vienen informados', async () => {
    const captura = capturarPeticiones()

    await listarTareas({ estado: 'pendiente', q: 'pan', orden: 'titulo', pagina: 2 })

    const enviada = await esperarPeticion(captura.peticiones, esTarea)
    const url = new URL(enviada.url)
    expect(url.searchParams.get('estado')).toBe('pendiente')
    expect(url.searchParams.get('q')).toBe('pan')
    expect(url.searchParams.get('orden')).toBe('titulo')
    expect(url.searchParams.get('pagina')).toBe('2')
    expect(url.searchParams.get('limite')).toBe('10')
  })
})

describe('obtenerTarea', () => {
  it('pide la tarea por su id y devuelve el JSON', async () => {
    const captura = capturarPeticiones()

    const tarea = await obtenerTarea(5)

    expect(tarea.id).toBe(5)
    expect(tarea.titulo).toBe(tareaEjemplo.titulo)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'GET')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas/5')
  })
})

describe('crearTarea', () => {
  it('manda POST con NuevaTarea y devuelve la tarea y la cabecera Location', async () => {
    const captura = capturarPeticiones()

    const resultado = await crearTarea(nueva)

    expect(resultado.tarea.id).toBe(42)
    expect(resultado.tarea.titulo).toBe(nueva.titulo)
    expect(resultado.ubicacion).toBe('/api/tareas/42')
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'POST')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas')
    expect(enviada.cuerpo).toEqual(nueva)
  })

  it('devuelve ubicacion null cuando la respuesta no trae Location', async () => {
    servidor.use(
      http.post(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          { ...tareaEjemplo, id: 43 },
          { status: 201, headers: { 'X-Request-ID': 'req-sin-location' } },
        ),
      ),
    )

    const resultado = await crearTarea(nueva)

    expect(resultado.tarea.id).toBe(43)
    expect(resultado.ubicacion).toBeNull()
  })
})

describe('reemplazarTarea', () => {
  it('manda PUT con el objeto completo, incluida completada', async () => {
    const captura = capturarPeticiones()

    const tarea = await reemplazarTarea(9, completa)

    expect(tarea.id).toBe(9)
    expect(tarea.completada).toBe(true)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'PUT')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas/9')
    expect(enviada.cuerpo).toEqual(completa)
  })
})

describe('actualizarTarea', () => {
  it('manda PATCH con el cambio parcial exacto', async () => {
    const captura = capturarPeticiones()

    const tarea = await actualizarTarea(3, { completada: true })

    expect(tarea.id).toBe(3)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'PATCH')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas/3')
    expect(enviada.cuerpo).toEqual({ completada: true })
  })
})

describe('eliminarTarea', () => {
  it('manda DELETE y acepta un 204 sin cuerpo', async () => {
    const captura = capturarPeticiones()

    await expect(eliminarTarea(8)).resolves.toBeUndefined()

    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'DELETE')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas/8')
  })
})

describe('obtenerResumen', () => {
  it('pide el resumen y devuelve los cuatro totales', async () => {
    const captura = capturarPeticiones()

    const resumen = await obtenerResumen()

    expect(resumen).toEqual(resumenEjemplo)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'GET')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas/resumen')
  })
})
