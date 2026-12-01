// Pruebas de la pantalla de detalle de una tarea.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { BASE, tareaEjemplo } from './manejadores'
import { servidor } from './servidor'
import { renderizarApp, ubicacion } from './utilidades'

function patron(texto: string): RegExp {
  return new RegExp(texto.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
}

describe('detalle de tarea', () => {
  it('muestra todos los campos, incluidas creada y actualizada, y los botones', async () => {
    const usuario = userEvent.setup()
    renderizarApp('/tareas/1')

    expect(await screen.findByText(tareaEjemplo.titulo)).toBeInTheDocument()
    expect(screen.getByText(tareaEjemplo.descripcion)).toBeInTheDocument()
    expect(screen.getByText('media')).toBeInTheDocument()
    expect(screen.getByText('2030-01-15')).toBeInTheDocument()
    expect(screen.getByText(patron(tareaEjemplo.creada))).toBeInTheDocument()
    expect(screen.getByText(patron(tareaEjemplo.actualizada))).toBeInTheDocument()

    expect(screen.getByText('Borrar')).toBeInTheDocument()
    expect(screen.getByText('Volver')).toBeInTheDocument()

    await usuario.click(screen.getByText('Editar'))
    await waitFor(() => expect(ubicacion().pathname).toBe('/tareas/1/editar'))
  })

  it('muestra La tarea no existe cuando la API responde 404', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas/99`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-encontrada', mensaje: 'No existe' } },
          { status: 404, headers: { 'X-Request-ID': 'req-404' } },
        ),
      ),
    )
    renderizarApp('/tareas/99')

    expect(await screen.findByText('La tarea no existe')).toBeInTheDocument()
  })
})
