// Pruebas de la pantalla de creación: cuerpo enviado, Location, aviso sin Location y 422.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { BASE, tareaEjemplo } from './manejadores'
import { servidor } from './servidor'
import { capturarPeticiones, esperarPeticion, renderizarApp, ubicacion } from './utilidades'

describe('crear tarea', () => {
  it('manda vence null y prioridad media por defecto, y navega al id de Location', async () => {
    const usuario = userEvent.setup()
    const captura = capturarPeticiones()
    renderizarApp('/tareas/nueva')

    const titulo = await screen.findByLabelText('Título')
    expect(screen.getByLabelText('Prioridad')).toHaveValue('media')
    expect(screen.getByLabelText('Vence')).toHaveValue('')

    await usuario.type(titulo, 'Tarea desde el formulario')
    await usuario.type(screen.getByLabelText('Descripción'), 'Descripción de prueba')
    await usuario.click(screen.getByRole('button', { name: 'Guardar' }))

    const enviada = await esperarPeticion(
      captura.peticiones,
      (peticion) => peticion.metodo === 'POST',
    )
    expect(new URL(enviada.url).pathname).toBe('/api/tareas')
    expect(enviada.cuerpo).toEqual({
      titulo: 'Tarea desde el formulario',
      descripcion: 'Descripción de prueba',
      prioridad: 'media',
      vence: null,
    })

    await waitFor(() => expect(ubicacion().pathname).toBe('/tareas/42'))
  })

  it('sin Location muestra el aviso amarillo y vuelve a /tareas a los 3 s', async () => {
    const usuario = userEvent.setup()
    servidor.use(
      http.post(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          { ...tareaEjemplo, id: 43, titulo: 'Tarea creada' },
          { status: 201, headers: { 'X-Request-ID': 'req-sin-location' } },
        ),
      ),
    )
    renderizarApp('/tareas/nueva')

    await usuario.type(await screen.findByLabelText('Título'), 'Tarea creada')
    await usuario.click(screen.getByRole('button', { name: 'Guardar' }))

    expect(
      await screen.findByText(
        'Tarea creada, pero la respuesta no trae una cabecera Location legible',
      ),
    ).toBeInTheDocument()

    await waitFor(() => expect(ubicacion().pathname).toBe('/tareas'), { timeout: 4500 })
  }, 8000)

  it('un 422 pinta el error de Título con is-invalid e invalid-feedback', async () => {
    const usuario = userEvent.setup()
    servidor.use(
      http.post(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          {
            error: {
              codigo: 'validacion',
              mensaje: 'Datos inválidos',
              campos: { titulo: 'El título es obligatorio' },
            },
          },
          { status: 422, headers: { 'X-Request-ID': 'req-422' } },
        ),
      ),
    )
    renderizarApp('/tareas/nueva')

    const titulo = await screen.findByLabelText('Título')
    await usuario.click(screen.getByRole('button', { name: 'Guardar' }))

    const mensaje = await screen.findByText('El título es obligatorio')
    expect(mensaje).toHaveClass('invalid-feedback')
    expect(titulo).toHaveClass('is-invalid')
  })
})
