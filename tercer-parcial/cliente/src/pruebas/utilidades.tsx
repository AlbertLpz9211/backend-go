// Utilidades compartidas por las pruebas de pantallas: montan la aplicación con un enrutador
// en memoria, exponen la ruta actual y permiten inspeccionar las peticiones que recibe MSW.
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { expect, vi } from 'vitest'
import { App } from '../App'
import { ErrorApi, EVENTO_SESION_REQUERIDA } from '../api/http'
import { SesionProveedor } from '../sesion/SesionContexto'
import { servidor } from './servidor'

function UbicacionActual() {
  const ubicacion = useLocation()
  return <div data-testid="ubicacion">{ubicacion.pathname + ubicacion.search}</div>
}

export function renderizarApp(ruta: string) {
  return render(
    <MemoryRouter initialEntries={[ruta]}>
      <SesionProveedor>
        <App />
        <UbicacionActual />
      </SesionProveedor>
    </MemoryRouter>,
  )
}

export function ubicacion(): URL {
  const texto = screen.getByTestId('ubicacion').textContent ?? ''
  return new URL(texto, 'http://localhost')
}

export interface PeticionCapturada {
  metodo: string
  url: string
  cabeceras: Headers
  cuerpo: unknown
  // true cuando ya se leyó el cuerpo (la lectura es asíncrona)
  listo: boolean
}

// Registra cada petición que MSW empieza a manejar. El cuerpo se lee de una copia para no
// consumir el que necesita el manejador.
export function capturarPeticiones() {
  const peticiones: PeticionCapturada[] = []
  servidor.events.removeAllListeners('request:start')
  const escucha = ({ request }: { request: Request }) => {
    const capturada: PeticionCapturada = {
      metodo: request.method,
      url: request.url,
      cabeceras: new Headers(request.headers),
      cuerpo: null,
      listo: false,
    }
    peticiones.push(capturada)
    void request
      .clone()
      .text()
      .then((texto) => {
        if (texto !== '') {
          try {
            capturada.cuerpo = JSON.parse(texto)
          } catch {
            capturada.cuerpo = texto
          }
        }
        capturada.listo = true
      })
  }
  servidor.events.on('request:start', escucha)
  return {
    peticiones,
    detener: () => servidor.events.removeListener('request:start', escucha),
  }
}

export async function esperarPeticion(
  peticiones: PeticionCapturada[],
  condicion: (peticion: PeticionCapturada) => boolean,
  timeout = 3000,
): Promise<PeticionCapturada> {
  let encontrada = undefined as PeticionCapturada | undefined
  await waitFor(
    () => {
      encontrada = peticiones.find((p) => p.listo && condicion(p))
      expect(encontrada).toBeDefined()
    },
    { timeout },
  )
  return encontrada as PeticionCapturada
}

// Ejecuta una promesa que debe rechazar y devuelve el ErrorApi para inspeccionarlo.
export async function capturarErrorApi(promesa: Promise<unknown>): Promise<ErrorApi> {
  try {
    await promesa
  } catch (fallo) {
    expect(fallo).toBeInstanceOf(ErrorApi)
    return fallo as ErrorApi
  }
  throw new Error('La petición debía rechazar y resolvió correctamente')
}

export function escucharSesionRequerida() {
  const escucha = vi.fn()
  window.addEventListener(EVENTO_SESION_REQUERIDA, escucha)
  return {
    escucha,
    detener: () => window.removeEventListener(EVENTO_SESION_REQUERIDA, escucha),
  }
}
