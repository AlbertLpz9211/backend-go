// Pruebas de la pantalla de lista: filas, insignias, paginación, filtros en la URL,
// actualización optimista, borrado con confirmación y reacción al 401.
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { delay, http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { BASE } from './manejadores'
import { servidor } from './servidor'
import { capturarPeticiones, esperarPeticion, renderizarApp, ubicacion } from './utilidades'

describe('lista de tareas', () => {
  it('pinta las filas, las insignias de prioridad y la paginación', async () => {
    renderizarApp('/tareas')

    expect(await screen.findByText('Comprar pan')).toBeInTheDocument()
    expect(screen.getByText('Pagar la luz')).toBeInTheDocument()
    expect(screen.getByText('Regar las plantas')).toBeInTheDocument()
    expect(screen.getByText('Página 1 de 3 · total 23')).toBeInTheDocument()

    const filaMedia = screen.getByText('Comprar pan').closest('tr') as HTMLElement
    const filaAlta = screen.getByText('Pagar la luz').closest('tr') as HTMLElement
    const filaBaja = screen.getByText('Regar las plantas').closest('tr') as HTMLElement

    expect(within(filaMedia).getByText('media')).toHaveClass('badge', 'bg-warning')
    expect(within(filaAlta).getByText('alta')).toHaveClass('badge', 'bg-danger')
    expect(within(filaBaja).getByText('baja')).toHaveClass('badge', 'bg-secondary')

    expect(within(filaMedia).getByRole('link', { name: /Comprar pan/ })).toHaveAttribute(
      'href',
      '/tareas/1',
    )
    expect(within(filaMedia).getByText('Editar')).toBeInTheDocument()
    expect(within(filaMedia).getByText('Borrar')).toBeInTheDocument()
  })

  it('manda a la API los filtros que vienen en la URL', async () => {
    const captura = capturarPeticiones()
    renderizarApp('/tareas?estado=pendiente&q=pan&orden=titulo&pagina=2')

    await screen.findByText('Comprar pan')

    const enviada = await esperarPeticion(captura.peticiones, (peticion) => {
      if (peticion.metodo !== 'GET') return false
      const url = new URL(peticion.url)
      return url.pathname === '/api/tareas' && url.searchParams.get('pagina') === '2'
    })
    const url = new URL(enviada.url)
    expect(url.searchParams.get('estado')).toBe('pendiente')
    expect(url.searchParams.get('q')).toBe('pan')
    expect(url.searchParams.get('orden')).toBe('titulo')
    expect(url.searchParams.get('pagina')).toBe('2')
    expect(url.searchParams.get('limite')).toBe('10')
  })

  it('al cambiar un filtro vuelve a la página 1 y lo refleja en la URL', async () => {
    const usuario = userEvent.setup()
    const captura = capturarPeticiones()
    renderizarApp('/tareas?pagina=2')

    await screen.findByText('Comprar pan')
    await usuario.selectOptions(screen.getByLabelText('Estado'), 'completada')

    await waitFor(() => {
      expect(ubicacion().searchParams.get('estado')).toBe('completada')
      expect(ubicacion().searchParams.get('pagina')).toBe('1')
    })
    await esperarPeticion(captura.peticiones, (peticion) => {
      if (peticion.metodo !== 'GET') return false
      const url = new URL(peticion.url)
      return (
        url.pathname === '/api/tareas' &&
        url.searchParams.get('estado') === 'completada' &&
        url.searchParams.get('pagina') === '1'
      )
    })
  })

  it('muestra No hay tareas cuando la página viene vacía', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas`, () =>
        HttpResponse.json({ datos: [], pagina: 1, limite: 10, total: 0 }),
      ),
    )
    renderizarApp('/tareas')

    expect(await screen.findByText('No hay tareas')).toBeInTheDocument()
  })

  it('la casilla manda PATCH {completada:true} y revierte si la API falla', async () => {
    const usuario = userEvent.setup()
    const captura = capturarPeticiones()
    servidor.use(
      http.patch(`${BASE}/api/tareas/1`, async () => {
        await delay(150)
        return HttpResponse.json(
          { error: { codigo: 'servidor', mensaje: 'No se pudo guardar' } },
          { status: 500, headers: { 'X-Request-ID': 'req-patch' } },
        )
      }),
    )
    renderizarApp('/tareas')

    const casilla = await screen.findByLabelText('Completada: Comprar pan')
    await usuario.click(casilla)
    expect(casilla).toBeChecked()

    const enviada = await esperarPeticion(captura.peticiones, (peticion) => peticion.metodo === 'PATCH')
    expect(new URL(enviada.url).pathname).toBe('/api/tareas/1')
    expect(enviada.cuerpo).toEqual({ completada: true })

    await waitFor(() => {
      expect(screen.getByLabelText('Completada: Comprar pan')).not.toBeChecked()
    })
  }, 6000)

  it('borrar pide confirmación, manda DELETE y recarga la lista', async () => {
    const usuario = userEvent.setup()
    const captura = capturarPeticiones()
    renderizarApp('/tareas')

    const fila = (await screen.findByText('Comprar pan')).closest('tr') as HTMLElement
    await usuario.click(within(fila).getByRole('button', { name: 'Borrar' }))

    const dialogo = await screen.findByRole('dialog')
    expect(within(dialogo).getByRole('button', { name: 'Cancelar' })).toBeInTheDocument()
    await usuario.click(within(dialogo).getByRole('button', { name: 'Borrar' }))

    const borrado = await esperarPeticion(
      captura.peticiones,
      (peticion) => peticion.metodo === 'DELETE',
    )
    expect(new URL(borrado.url).pathname).toBe('/api/tareas/1')

    await waitFor(() => {
      const consultas = captura.peticiones.filter(
        (peticion) =>
          peticion.metodo === 'GET' && new URL(peticion.url).pathname === '/api/tareas',
      )
      expect(consultas.length).toBeGreaterThanOrEqual(2)
    })
  })

  it('un 401 en la lista lleva a /login con la ruta de vuelta', async () => {
    servidor.use(
      http.get(`${BASE}/api/tareas`, () =>
        HttpResponse.json(
          { error: { codigo: 'no-autenticado', mensaje: 'Sin sesión' } },
          { status: 401, headers: { 'X-Request-ID': 'req-401' } },
        ),
      ),
    )
    renderizarApp('/tareas')

    await waitFor(() => expect(ubicacion().pathname).toBe('/login'))
    expect(ubicacion().searchParams.get('volver')).toBe('/tareas')
    expect(await screen.findByLabelText('Correo')).toBeInTheDocument()
  })
})
