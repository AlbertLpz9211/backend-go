// Pruebas directas del formulario compartido: accesibilidad de las etiquetas, ausencia de
// validación en el cliente y envío del objeto completo.
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { FormularioTarea } from '../componentes/FormularioTarea'
import type { TareaCompleta } from '../api/tipos'

const inicial: TareaCompleta = {
  titulo: 'Pagar la luz',
  descripcion: 'Antes del corte',
  prioridad: 'alta',
  vence: '2029-12-31',
  completada: true,
}

describe('FormularioTarea', () => {
  it('en modo crear no valida en el cliente y no muestra la casilla Completada', async () => {
    const { container } = render(<FormularioTarea alEnviar={async () => undefined} />)

    const formulario = container.querySelector('form')
    expect(formulario).not.toBeNull()
    expect(formulario).toHaveAttribute('novalidate')

    for (const etiqueta of ['Título', 'Descripción', 'Prioridad', 'Vence']) {
      const campo = screen.getByLabelText(etiqueta)
      expect(campo).not.toHaveAttribute('required')
      expect(campo).not.toHaveAttribute('maxlength')
    }
    expect(screen.queryByLabelText('Completada')).toBeNull()
  })

  it('en modo edición carga los valores y muestra Completada', () => {
    render(
      <FormularioTarea inicial={inicial} modoEdicion alEnviar={async () => undefined} />,
    )

    expect(screen.getByLabelText('Título')).toHaveValue(inicial.titulo)
    expect(screen.getByLabelText('Descripción')).toHaveValue(inicial.descripcion)
    expect(screen.getByLabelText('Prioridad')).toHaveValue(inicial.prioridad)
    expect(screen.getByLabelText('Vence')).toHaveValue(inicial.vence)
    expect(screen.getByLabelText('Completada')).toBeChecked()
  })

  it('envía el objeto completo con prioridad media y vence null por defecto', async () => {
    const usuario = userEvent.setup()
    const alEnviar = vi.fn().mockResolvedValue(undefined)
    render(<FormularioTarea alEnviar={alEnviar} />)

    await usuario.type(screen.getByLabelText('Título'), 'Tarea X')
    await usuario.type(screen.getByLabelText('Descripción'), 'Detalle')
    await usuario.click(screen.getByRole('button', { name: 'Guardar' }))

    expect(alEnviar).toHaveBeenCalledWith({
      titulo: 'Tarea X',
      descripcion: 'Detalle',
      prioridad: 'media',
      vence: null,
      completada: false,
    })
  })
})
