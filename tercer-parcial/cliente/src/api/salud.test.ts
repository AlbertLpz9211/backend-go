// Prueba de la consulta de salud de la API.
import { describe, expect, it } from 'vitest'
import { obtenerSalud } from './salud'
import { capturarPeticiones, esperarPeticion } from '../pruebas/utilidades'

describe('obtenerSalud', () => {
  it('pide /salud y devuelve el estado de la API y sus dependencias', async () => {
    const captura = capturarPeticiones()

    const salud = await obtenerSalud()

    expect(salud).toEqual({ estado: 'ok', bd: 'ok', cache: 'ok' })
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'GET')
    expect(new URL(enviada.url).pathname).toBe('/salud')
  })
})
