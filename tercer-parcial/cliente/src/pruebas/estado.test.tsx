// Pruebas del panel /estado: clasificación de sondas, notas especiales y prueba de escritura.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { BASE } from './manejadores'
import { servidor } from './servidor'
import { capturarPeticiones, esperarPeticion, renderizarApp } from './utilidades'

async function esperarFila(capacidad: string): Promise<HTMLElement> {
  let fila: Element | null = null
  await waitFor(
    () => {
      fila = document.querySelector(`tr[data-capacidad="${capacidad}"]`)
      expect(fila).not.toBeNull()
    },
    { timeout: 3000 },
  )
  return fila as unknown as HTMLElement
}

async function comprobar(
  capacidad: string,
  resultado: string,
  codigo: string,
): Promise<HTMLElement> {
  const fila = await esperarFila(capacidad)
  expect(fila).toHaveAttribute('data-resultado', resultado)
  expect(within(fila).getByText(codigo)).toBeInTheDocument()
  return fila
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('panel Estado de la API', () => {
  it('marca en verde las capacidades que existen y muestra sus códigos', async () => {
    const captura = capturarPeticiones()
    renderizarApp('/estado')

    await comprobar('Salud', 'verde', '200')
    await comprobar('Lista de tareas', 'verde', '200')
    await comprobar('Detalle', 'verde', '200')
    await comprobar('Resumen', 'verde', '200')
    await comprobar('Registro', 'verde', '201')
    await comprobar('Inicio de sesión', 'verde', '200')
    await comprobar('Usuario actual', 'verde', '401')

    expect(screen.getByRole('button', { name: 'Volver a probar' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Probar escritura' })).toBeInTheDocument()

    const mutaciones = captura.peticiones.filter((peticion) => {
      const ruta = new URL(peticion.url).pathname
      return (
        ['PUT', 'PATCH', 'DELETE'].includes(peticion.metodo) ||
        (peticion.metodo === 'POST' && ruta.startsWith('/api/tareas'))
      )
    })
    expect(mutaciones).toHaveLength(0)
  })

  it('marca Salud en rojo cuando /salud falla', async () => {
    servidor.use(
      http.get(`${BASE}/salud`, () =>
        HttpResponse.json({ estado: 'error' }, { status: 500 }),
      ),
    )
    renderizarApp('/estado')

    await comprobar('Salud', 'rojo', '500')
  })

  it('trata un 401 en Lista como verde con la nota pide sesión y deja Detalle en gris', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Sin sesión' } },
          { status: 401, headers: { 'X-Request-ID': 'req-401' } },
        ),
      ),
    )
    renderizarApp('/estado')

    const lista = await comprobar('Lista de tareas', 'verde', '401')
    expect(within(lista).getByText(/pide sesión/i)).toBeInTheDocument()

    const detalle = await esperarFila('Detalle')
    expect(detalle).toHaveAttribute('data-resultado', 'gris')
    expect(within(detalle).getByText(/sin datos para probar/i)).toBeInTheDocument()
  })

  it('marca Detalle en gris cuando no hay tareas para probar', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas`, () =>
        HttpResponse.json({ datos: [], pagina: 1, limite: 1, total: 0 }),
      ),
    )
    renderizarApp('/estado')

    const detalle = await esperarFila('Detalle')
    expect(detalle).toHaveAttribute('data-resultado', 'gris')
    expect(within(detalle).getByText(/sin datos para probar/i)).toBeInTheDocument()
  })

  it('marca Registro en rojo con 404 y en verde con 400', async () => {
    servidor.use(
      http.post(`${BASE}/api/auth/registro`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-encontrada', mensaje: 'No existe' } },
          { status: 404 },
        ),
      ),
    )
    renderizarApp('/estado')

    await comprobar('Registro', 'rojo', '404')
  })

  it('marca Registro en verde si responde 400 porque la ruta existe', async () => {
    servidor.use(
      http.post(`${BASE}/api/auth/registro`, () =>
        HttpResponse.json(
          { error: { codigo: 'validacion', mensaje: 'Datos inválidos' } },
          { status: 400 },
        ),
      ),
    )
    renderizarApp('/estado')

    await comprobar('Registro', 'verde', '400')
  })

  it('marca Usuario actual en verde con 401 y en rojo con 404', async () => {
    servidor.use(
      http.get(`${BASE}/api/auth/yo`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Falta el token' } },
          { status: 401 },
        ),
      ),
    )
    renderizarApp('/estado')

    await comprobar('Usuario actual', 'verde', '401')
  })

  it('marca Usuario actual en rojo cuando responde 404', async () => {
    servidor.use(
      http.get(`${BASE}/api/auth/yo`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-encontrada', mensaje: 'No existe' } },
          { status: 404 },
        ),
      ),
    )
    renderizarApp('/estado')

    await comprobar('Usuario actual', 'rojo', '404')
  })

  it('Probar escritura pide confirmación y ejecuta POST, PUT, PATCH y DELETE', async () => {
    const usuario = userEvent.setup()
    const confirmar = vi.spyOn(window, 'confirm').mockReturnValue(true)
    const captura = capturarPeticiones()
    renderizarApp('/estado')

    await esperarFila('Salud')
    await usuario.click(screen.getByRole('button', { name: 'Probar escritura' }))
    expect(confirmar).toHaveBeenCalled()

    const crear = await comprobar('Crear', 'verde', '201')
    await comprobar('Reemplazar', 'verde', '200')
    await comprobar('Marcar', 'verde', '200')
    await comprobar('Borrar', 'verde', '204')
    expect(within(crear).getByText(/Location/i)).toBeInTheDocument()

    await esperarPeticion(captura.peticiones, (peticion) => peticion.metodo === 'DELETE')

    const escrituras = captura.peticiones.filter((peticion) => {
      const ruta = new URL(peticion.url).pathname
      return (
        ['POST', 'PUT', 'PATCH', 'DELETE'].includes(peticion.metodo) &&
        (ruta === '/api/tareas' || ruta.startsWith('/api/tareas/'))
      )
    })
    expect(escrituras.map((peticion) => peticion.metodo)).toEqual([
      'POST',
      'PUT',
      'PATCH',
      'DELETE',
    ])
    expect(escrituras.slice(1).map((peticion) => new URL(peticion.url).pathname)).toEqual([
      '/api/tareas/42',
      '/api/tareas/42',
      '/api/tareas/42',
    ])
  })

  it('marca Lista en amarillo si responde 200 sin la forma de Pagina', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas`, () => HttpResponse.json({ tareas: [] }, { status: 200 })),
    )
    renderizarApp('/estado')

    await comprobar('Lista de tareas', 'amarillo', '200')
  })

  it('marca Inicio de sesión en rojo con 405 y Registro en rojo si la red falla', async () => {
    servidor.use(
      http.post(`${BASE}/api/auth/login`, () => new HttpResponse(null, { status: 405 })),
      http.post(`${BASE}/api/auth/registro`, () => HttpResponse.error()),
    )
    renderizarApp('/estado')

    await comprobar('Inicio de sesión', 'rojo', '405')
    const registro = await esperarFila('Registro')
    expect(registro).toHaveAttribute('data-resultado', 'rojo')
  })

  it('las sondas de registro e inicio de sesión mandan {} y yo va sin token', async () => {
    localStorage.setItem('tareas.token', 'token-abc')
    const captura = capturarPeticiones()
    renderizarApp('/estado')

    const registro = await esperarPeticion(
      captura.peticiones,
      (p) => p.metodo === 'POST' && new URL(p.url).pathname === '/api/auth/registro',
    )
    expect(registro.cuerpo).toEqual({})
    const login = await esperarPeticion(
      captura.peticiones,
      (p) => p.metodo === 'POST' && new URL(p.url).pathname === '/api/auth/login',
    )
    expect(login.cuerpo).toEqual({})
    const lista = await esperarPeticion(
      captura.peticiones,
      (p) => p.metodo === 'GET' && new URL(p.url).pathname === '/api/tareas',
    )
    expect(new URL(lista.url).searchParams.get('pagina')).toBe('1')
    expect(new URL(lista.url).searchParams.get('limite')).toBe('1')
    const yo = await esperarPeticion(
      captura.peticiones,
      (p) =>
        p.metodo === 'GET' &&
        new URL(p.url).pathname === '/api/auth/yo' &&
        p.cabeceras.get('Authorization') === null,
    )
    expect(yo.cabeceras.get('Authorization')).toBeNull()
    await comprobar('Usuario actual', 'verde', '401')
  })

  it('la fila Salud muestra el X-Request-ID recibido', async () => {
    renderizarApp('/estado')

    const salud = await comprobar('Salud', 'verde', '200')
    expect(within(salud).getByText(/req-defecto/)).toBeInTheDocument()
  })

  it('Volver a probar repite las sondas', async () => {
    const usuario = userEvent.setup()
    const captura = capturarPeticiones()
    renderizarApp('/estado')

    await comprobar('Salud', 'verde', '200')
    await usuario.click(screen.getByRole('button', { name: 'Volver a probar' }))

    await waitFor(() => {
      const sondasSalud = captura.peticiones.filter(
        (p) => p.metodo === 'GET' && new URL(p.url).pathname === '/salud',
      )
      expect(sondasSalud.length).toBeGreaterThanOrEqual(2)
    })
  })

  it('Probar escritura crea una tarea [prueba] y no escribe nada si se cancela', async () => {
    const usuario = userEvent.setup()
    const confirmar = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
    const captura = capturarPeticiones()
    renderizarApp('/estado')

    await comprobar('Salud', 'verde', '200')
    await usuario.click(screen.getByRole('button', { name: 'Probar escritura' }))
    expect(confirmar).toHaveBeenCalledTimes(1)
    expect(captura.peticiones.filter((p) => p.metodo === 'POST' && new URL(p.url).pathname === '/api/tareas')).toHaveLength(0)

    await usuario.click(screen.getByRole('button', { name: 'Probar escritura' }))
    const creada = await esperarPeticion(
      captura.peticiones,
      (p) => p.metodo === 'POST' && new URL(p.url).pathname === '/api/tareas',
    )
    expect(String((creada.cuerpo as { titulo: string }).titulo).startsWith('[prueba]')).toBe(true)
    await comprobar('Borrar', 'verde', '204')
  })
})
