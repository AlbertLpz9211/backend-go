// Pruebas de la pantalla de inicio de sesión: éxito, credenciales incorrectas y límite 429.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { CLAVE_TOKEN } from '../api/token'
import { BASE } from './manejadores'
import { servidor } from './servidor'
import {
  capturarPeticiones,
  escucharSesionRequerida,
  esperarPeticion,
  renderizarApp,
  ubicacion,
} from './utilidades'

async function rellenarCredenciales() {
  renderizarApp('/login?volver=/tareas')
  const usuario = userEvent.setup()
  await usuario.type(await screen.findByLabelText('Correo'), 'ana@ejemplo.com')
  await usuario.type(screen.getByLabelText('Contraseña'), 'secreta123')
  return usuario
}

describe('inicio de sesión', () => {
  it('guarda el token y navega a la ruta de vuelta', async () => {
    const captura = capturarPeticiones()
    const usuario = await rellenarCredenciales()

    await usuario.click(screen.getByRole('button', { name: 'Entrar' }))

    const enviada = await esperarPeticion(
      captura.peticiones,
      (peticion) => peticion.metodo === 'POST',
    )
    expect(new URL(enviada.url).pathname).toBe('/api/auth/login')
    expect(enviada.cuerpo).toEqual({
      correo: 'ana@ejemplo.com',
      contrasena: 'secreta123',
    })
    expect(localStorage.getItem(CLAVE_TOKEN)).toBe('token-prueba')
    await waitFor(() => expect(ubicacion().pathname).toBe('/tareas'))
    expect(await screen.findByText('Hola, Ana')).toBeInTheDocument()
  })

  it('con 401 muestra el mensaje y NO emite el evento de sesión', async () => {
    const { escucha, detener } = escucharSesionRequerida()
    servidor.use(
      http.post(`${BASE}/api/auth/login`, () =>
        HttpResponse.json(
          { error: { codigo: 'credenciales', mensaje: 'Correo o contraseña incorrectos' } },
          { status: 401, headers: { 'X-Request-ID': 'req-login' } },
        ),
      ),
    )
    const captura = capturarPeticiones()

    try {
      const usuario = await rellenarCredenciales()
      await usuario.click(screen.getByRole('button', { name: 'Entrar' }))

      expect(
        (await screen.findAllByText('Correo o contraseña incorrectos')).length,
      ).toBeGreaterThan(0)
      const enviada = await esperarPeticion(
        captura.peticiones,
        (peticion) => peticion.metodo === 'POST',
      )
      expect(new URL(enviada.url).pathname).toBe('/api/auth/login')
      expect(escucha).not.toHaveBeenCalled()
      expect(localStorage.getItem(CLAVE_TOKEN)).toBeNull()
    } finally {
      detener()
    }
  })

  it('con 429 muestra la cuenta regresiva y deshabilita Entrar', async () => {
    servidor.use(
      http.post(`${BASE}/api/auth/login`, () =>
        HttpResponse.json(
          { error: { codigo: 'demasiados-intentos', mensaje: 'Demasiados intentos' } },
          { status: 429, headers: { 'Retry-After': '3', 'X-Request-ID': 'req-429' } },
        ),
      ),
    )

    const usuario = await rellenarCredenciales()
    await usuario.click(screen.getByRole('button', { name: 'Entrar' }))

    expect(
      await screen.findByText('Demasiados intentos. Intenta de nuevo en 3 s'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Entrar' })).toBeDisabled()

    await waitFor(
      () => {
        expect(
          screen.getByText('Demasiados intentos. Intenta de nuevo en 2 s'),
        ).toBeInTheDocument()
      },
      { timeout: 2500 },
    )
  }, 6000)
})
