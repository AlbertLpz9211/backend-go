// Pruebas de la barra de navegación, la redirección inicial y la pantalla 404.
import { screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderizarApp, ubicacion } from './utilidades'

describe('barra de navegación', () => {
  it('muestra los cuatro accesos con sus rutas', async () => {
    renderizarApp('/tareas')

    const nueva = await screen.findByRole('link', { name: 'Nueva tarea' })
    expect(nueva).toHaveAttribute('href', '/tareas/nueva')
    expect(screen.getByRole('link', { name: 'Tablero' })).toHaveAttribute('href', '/tablero')
    expect(screen.getByRole('link', { name: 'Estado de la API' })).toHaveAttribute(
      'href',
      '/estado',
    )
    const enlacesTareas = screen.getAllByRole('link', { name: 'Tareas' })
    expect(enlacesTareas.some((enlace) => enlace.getAttribute('href') === '/tareas')).toBe(true)
  })
})

describe('rutas generales', () => {
  it('la raíz redirige a /tareas', async () => {
    renderizarApp('/')

    await waitFor(() => expect(ubicacion().pathname).toBe('/tareas'))
    expect(await screen.findByText('Comprar pan')).toBeInTheDocument()
  })

  it('una ruta desconocida muestra Página no encontrada', async () => {
    renderizarApp('/ruta-que-no-existe')

    expect(await screen.findByText('Página no encontrada')).toBeInTheDocument()
  })
})
