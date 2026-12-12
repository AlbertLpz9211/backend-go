// Pruebas del almacenamiento del token de sesión.
import { describe, expect, it } from 'vitest'
import { CLAVE_TOKEN, borrarToken, guardarToken, leerToken } from './token'

describe('token', () => {
  it('guarda, lee y borra el token con la clave tareas.token', () => {
    expect(CLAVE_TOKEN).toBe('tareas.token')

    guardarToken('token-guardado')
    expect(localStorage.getItem('tareas.token')).toBe('token-guardado')
    expect(leerToken()).toBe('token-guardado')

    borrarToken()
    expect(leerToken()).toBeNull()
    expect(localStorage.getItem('tareas.token')).toBeNull()
  })
})
