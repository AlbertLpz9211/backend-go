// Pruebas de la pantalla de edición: carga la tarea y guarda con PUT completo.
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { tareaEjemplo } from './manejadores'
import { capturarPeticiones, esperarPeticion, renderizarApp, ubicacion } from './utilidades'

describe('editar tarea', () => {
  it('manda PUT con todos los campos, incluida completada, y vuelve al detalle', async () => {
    const usuario = userEvent.setup()
    const captura = capturarPeticiones()
    renderizarApp('/tareas/1/editar')

    const titulo = await screen.findByLabelText('Título')
    expect(titulo).toHaveValue(tareaEjemplo.titulo)
    expect(screen.getByLabelText('Descripción')).toHaveValue(tareaEjemplo.descripcion)
    expect(screen.getByLabelText('Prioridad')).toHaveValue(tareaEjemplo.prioridad)
    expect(screen.getByLabelText('Vence')).toHaveValue(tareaEjemplo.vence)

    const completada = screen.getByLabelText('Completada')
    expect(completada).not.toBeChecked()

    await usuario.clear(titulo)
    await usuario.type(titulo, 'Comprar pan integral')
    await usuario.click(completada)
    await usuario.click(screen.getByRole('button', { name: 'Guardar' }))

    const enviada = await esperarPeticion(
      captura.peticiones,
      (peticion) => peticion.metodo === 'PUT',
    )
    expect(new URL(enviada.url).pathname).toBe('/api/tareas/1')
    expect(enviada.cuerpo).toEqual({
      titulo: 'Comprar pan integral',
      descripcion: tareaEjemplo.descripcion,
      prioridad: tareaEjemplo.prioridad,
      vence: tareaEjemplo.vence,
      completada: true,
    })

    await waitFor(() => expect(ubicacion().pathname).toBe('/tareas/1'))
  })
})
