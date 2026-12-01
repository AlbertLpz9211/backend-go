// Pruebas del aviso de error uniforme.
import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { AvisoError } from '../componentes/AvisoError'
import { ErrorApi } from '../api/http'

describe('AvisoError', () => {
  it('pinta el mensaje, el estado con el código y el id de solicitud', () => {
    const error = new ErrorApi({
      estado: 422,
      codigo: 'validacion',
      mensaje: 'Datos inválidos',
      campos: { titulo: 'El título es obligatorio' },
      idSolicitud: 'req-123',
    })
    render(<AvisoError error={error} />)

    const aviso = screen.getByRole('alert')
    expect(aviso).toHaveClass('alert', 'alert-danger')
    expect(within(aviso).getByText('Datos inválidos')).toBeInTheDocument()
    expect(within(aviso).getByText(/HTTP 422 · validacion/)).toBeInTheDocument()
    expect(within(aviso).getByText(/ID de solicitud: req-123/)).toBeInTheDocument()
  })

  it('avisa cuando la respuesta no trae X-Request-ID legible', () => {
    const error = new ErrorApi({
      estado: 500,
      codigo: 'desconocido',
      mensaje: 'HTTP 500',
      idSolicitud: null,
    })
    render(<AvisoError error={error} />)

    expect(
      screen.getByText('(la respuesta no trae X-Request-ID legible)'),
    ).toBeInTheDocument()
  })
})
