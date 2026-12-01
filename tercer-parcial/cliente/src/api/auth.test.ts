// Pruebas de registro, inicio de sesión y usuario actual.
import { http, HttpResponse } from 'msw'
import { describe, expect, it } from 'vitest'
import { ErrorApi } from './http'
import { iniciarSesion, obtenerUsuarioActual, registrar } from './auth'
import { CLAVE_TOKEN } from './token'
import type { Credenciales, DatosRegistro, RespuestaLogin } from './tipos'
import { BASE, usuarioEjemplo } from '../pruebas/manejadores'
import { servidor } from '../pruebas/servidor'
import {
  capturarErrorApi,
  capturarPeticiones,
  esperarPeticion,
  escucharSesionRequerida,
} from '../pruebas/utilidades'

const datosRegistro: DatosRegistro = {
  nombre: 'Ana',
  correo: 'ana@ejemplo.com',
  contrasena: 'secreta123',
}

const credenciales: Credenciales = {
  correo: 'ana@ejemplo.com',
  contrasena: 'secreta123',
}

describe('registrar', () => {
  it('manda POST con nombre, correo y contraseña, y devuelve el usuario', async () => {
    const captura = capturarPeticiones()

    const usuario = await registrar(datosRegistro)

    expect(usuario).toEqual(usuarioEjemplo)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'POST')
    expect(new URL(enviada.url).pathname).toBe('/api/auth/registro')
    expect(enviada.cuerpo).toEqual(datosRegistro)
  })
})

describe('iniciarSesion', () => {
  it('manda correo y contraseña y devuelve token, expiración y usuario', async () => {
    const captura = capturarPeticiones()

    const respuesta = await iniciarSesion(credenciales)

    const esperada: RespuestaLogin = {
      token: 'token-prueba',
      expira_en: 3600,
      usuario: usuarioEjemplo,
    }
    expect(respuesta).toEqual(esperada)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'POST')
    expect(new URL(enviada.url).pathname).toBe('/api/auth/login')
    expect(enviada.cuerpo).toEqual(credenciales)
    expect(enviada.cabeceras.get('Authorization')).toBeNull()
  })

  it('un 401 NO emite el evento de sesión ni borra el token previo', async () => {
    const { escucha, detener } = escucharSesionRequerida()
    localStorage.setItem(CLAVE_TOKEN, 'token-previo')
    servidor.use(
      http.post(`${BASE}/api/auth/login`, () =>
        HttpResponse.json(
          { error: { codigo: 'credenciales', mensaje: 'Correo o contraseña incorrectos' } },
          { status: 401, headers: { 'X-Request-ID': 'req-login' } },
        ),
      ),
    )

    try {
      const error = await capturarErrorApi(iniciarSesion(credenciales))

      expect(error).toBeInstanceOf(ErrorApi)
      expect(error.estado).toBe(401)
      expect(error.codigo).toBe('credenciales')
      expect(escucha).not.toHaveBeenCalled()
      expect(localStorage.getItem(CLAVE_TOKEN)).toBe('token-previo')
    } finally {
      detener()
    }
  })
})

describe('obtenerUsuarioActual', () => {
  it('manda GET con el token guardado y devuelve el usuario', async () => {
    localStorage.setItem(CLAVE_TOKEN, 'token-abc')
    const captura = capturarPeticiones()

    const usuario = await obtenerUsuarioActual()

    expect(usuario).toEqual(usuarioEjemplo)
    const enviada = await esperarPeticion(captura.peticiones, (p) => p.metodo === 'GET')
    expect(new URL(enviada.url).pathname).toBe('/api/auth/yo')
    expect(enviada.cabeceras.get('Authorization')).toBe('Bearer token-abc')
  })
})
