// Pruebas del tablero de totales.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { capturarPeticiones, renderizarApp } from './utilidades'

async function tarjeta(nombre: string): Promise<HTMLElement> {
  let elemento: Element | null = null
  await waitFor(() => {
    elemento = document.querySelector(`[data-tarjeta="${nombre}"]`)
    expect(elemento).not.toBeNull()
  })
  return elemento as unknown as HTMLElement
}

function esResumen(peticion: { metodo: string; url: string }): boolean {
  return (
    peticion.metodo === 'GET' && new URL(peticion.url).pathname === '/api/tareas/resumen'
  )
}

describe('tablero', () => {
  it('muestra los cuatro números en sus tarjetas', async () => {
    renderizarApp('/tablero')

    expect(within(await tarjeta('Total')).getByText('10')).toBeInTheDocument()
    expect(within(await tarjeta('Pendientes')).getByText('6')).toBeInTheDocument()
    expect(within(await tarjeta('Completadas')).getByText('3')).toBeInTheDocument()
    expect(within(await tarjeta('Vencidas')).getByText('1')).toBeInTheDocument()
  })

  it('Actualizar vuelve a pedir el resumen', async () => {
    const usuario = userEvent.setup()
    const captura = capturarPeticiones()
    renderizarApp('/tablero')

    await tarjeta('Total')
    const antes = captura.peticiones.filter(esResumen).length
    await usuario.click(screen.getByRole('button', { name: 'Actualizar' }))

    await waitFor(() => {
      expect(captura.peticiones.filter(esResumen).length).toBeGreaterThan(antes)
    })
  })
})
