// Pruebas del comportamiento adaptativo de la sesión: sin login, con token guardado,
// cierre de sesión y reacción al evento de 401.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { CLAVE_TOKEN } from '../api/token'
import { BASE } from './manejadores'
import { servidor } from './servidor'
import { capturarPeticiones, esperarPeticion, renderizarApp, ubicacion } from './utilidades'

describe('sesión', () => {
  it('arranca sin login, muestra Sin autenticación y no pide el usuario actual', async () => {
    const captura = capturarPeticiones()
    renderizarApp('/tareas')

    expect(await screen.findByText('Sin autenticación')).toBeInTheDocument()
    expect(await screen.findByText('Comprar pan')).toBeInTheDocument()

    const consultasUsuario = captura.peticiones.filter(
      (peticion) => new URL(peticion.url).pathname === '/api/auth/yo',
    )
    expect(consultasUsuario).toHaveLength(0)
  })

  it('con token guardado llama a /api/auth/yo y saluda con el nombre', async () => {
    localStorage.setItem(CLAVE_TOKEN, 'token-guardado')
    const captura = capturarPeticiones()
    renderizarApp('/tareas')

    expect(await screen.findByText('Hola, Ana')).toBeInTheDocument()
    const consulta = await esperarPeticion(
      captura.peticiones,
      (peticion) => new URL(peticion.url).pathname === '/api/auth/yo',
    )
    expect(consulta.metodo).toBe('GET')
    expect(consulta.cabeceras.get('Authorization')).toBe('Bearer token-guardado')
  })

  it('cerrar sesión borra el token y navega a /login', async () => {
    const usuario = userEvent.setup()
    localStorage.setItem(CLAVE_TOKEN, 'token-guardado')
    renderizarApp('/tareas')

    await usuario.click(await screen.findByRole('button', { name: 'Cerrar sesión' }))

    await waitFor(() => expect(ubicacion().pathname).toBe('/login'))
    expect(localStorage.getItem(CLAVE_TOKEN)).toBeNull()
  })

  it('si el token guardado ya no sirve, va a /login, conserva la vuelta y borra el token', async () => {
    localStorage.setItem(CLAVE_TOKEN, 'token-caducado')
    servidor.use(
      http.get(`${BASE}/api/auth/yo`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Token caducado' } },
          { status: 401, headers: { 'X-Request-ID': 'req-yo' } },
        ),
      ),
    )
    renderizarApp('/tareas')

    await waitFor(() => expect(ubicacion().pathname).toBe('/login'))
    expect(ubicacion().searchParams.get('volver')).toBe('/tareas')
    expect(localStorage.getItem(CLAVE_TOKEN)).toBeNull()
  })

  it('tras un 401 en la lista muestra Iniciar sesión y Registrarse y conserva la vuelta', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Sin sesión' } },
          { status: 401, headers: { 'X-Request-ID': 'req-401' } },
        ),
      ),
    )
    renderizarApp('/tareas')

    await waitFor(() => expect(ubicacion().pathname).toBe('/login'))
    expect(ubicacion().searchParams.get('volver')).toBe('/tareas')
    expect(await screen.findByRole('link', { name: 'Iniciar sesión' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Registrarse' })).toBeInTheDocument()
  })
})
