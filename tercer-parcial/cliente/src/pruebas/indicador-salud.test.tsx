// Pruebas del indicador de salud de la barra: verde, amarilla y roja.
import { render, screen } from '@testing-library/react'
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { IndicadorSalud } from '../componentes/IndicadorSalud'
import { BASE } from './manejadores'
import { servidor } from './servidor'

describe('IndicadorSalud', () => {
  it('pinta API en línea en verde cuando todo responde ok', async () => {
    render(<IndicadorSalud intervaloMs={1000000} />)

    const insignia = await screen.findByText('API en línea')
    expect(insignia).toHaveClass('badge', 'bg-success')
  })

  it('pinta API degradada en amarillo si una dependencia reporta error', async () => {
    servidor.use(
      http.get(`${BASE}/salud`, () =>
        HttpResponse.json({ estado: 'ok', bd: 'error', cache: 'ok' }),
      ),
    )
    render(<IndicadorSalud intervaloMs={1000000} />)

    const insignia = await screen.findByText('API degradada')
    expect(insignia).toHaveClass('badge', 'bg-warning')
  })

  it('pinta API degradada en amarillo si /salud responde 503', async () => {
    servidor.use(
      http.get(`${BASE}/salud`, () =>
        HttpResponse.json({ estado: 'error' }, { status: 503 }),
      ),
    )
    render(<IndicadorSalud intervaloMs={1000000} />)

    const insignia = await screen.findByText('API degradada')
    expect(insignia).toHaveClass('badge', 'bg-warning')
  })

  it('pinta API fuera de línea en rojo si hay error de red', async () => {
    servidor.use(http.get(`${BASE}/salud`, () => HttpResponse.error()))
    render(<IndicadorSalud intervaloMs={1000000} />)

    const insignia = await screen.findByText('API fuera de línea')
    expect(insignia).toHaveClass('badge', 'bg-danger')
  })
})
