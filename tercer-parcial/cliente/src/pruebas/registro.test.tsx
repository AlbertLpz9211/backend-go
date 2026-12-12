// Pruebas de la pantalla de registro.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { BASE } from './manejadores'
import { servidor } from './servidor'
import { capturarPeticiones, esperarPeticion, renderizarApp, ubicacion } from './utilidades'

async function rellenarRegistro() {
  renderizarApp('/registro')
  const usuario = userEvent.setup()
  await usuario.type(await screen.findByLabelText('Nombre'), 'Ana')
  await usuario.type(screen.getByLabelText('Correo'), 'ana@ejemplo.com')
  await usuario.type(screen.getByLabelText('Contraseña'), 'secreta123')
  return usuario
}

describe('registro', () => {
  it('crea la cuenta, navega a /login y muestra Cuenta creada', async () => {
    const captura = capturarPeticiones()
    const usuario = await rellenarRegistro()

    await usuario.click(screen.getByRole('button', { name: 'Crear cuenta' }))

    const enviada = await esperarPeticion(
      captura.peticiones,
      (peticion) => peticion.metodo === 'POST',
    )
    expect(new URL(enviada.url).pathname).toBe('/api/auth/registro')
    expect(enviada.cuerpo).toEqual({
      nombre: 'Ana',
      correo: 'ana@ejemplo.com',
      contrasena: 'secreta123',
    })
    await waitFor(() => expect(ubicacion().pathname).toBe('/login'))
    expect(await screen.findByText('Cuenta creada')).toBeInTheDocument()
  })

  it('con 409 avisa que el correo ya está registrado', async () => {
    servidor.use(
      http.post(`${BASE}/api/auth/registro`, () =>
        HttpResponse.json(
          { error: { codigo: 'correo-duplicado', mensaje: 'Ese correo ya está registrado' } },
          { status: 409, headers: { 'X-Request-ID': 'req-409' } },
        ),
      ),
    )

    const usuario = await rellenarRegistro()
    await usuario.click(screen.getByRole('button', { name: 'Crear cuenta' }))

    expect(
      (await screen.findAllByText('Ese correo ya está registrado')).length,
    ).toBeGreaterThan(0)
  })
})
