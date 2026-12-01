// Registro, inicio de sesión y recuperación del usuario dueño del token. El cliente necesita
// saber a quién saludar en la barra y, cuando la API ya exige sesión, poder autenticarse.
import { peticion } from './http'
import type { Credenciales, DatosRegistro, RespuestaLogin, Usuario } from './tipos'

export async function registrar(datos: DatosRegistro): Promise<Usuario> {
  const respuesta = await peticion<Usuario>('POST', '/api/auth/registro', { cuerpo: datos })
  return respuesta.datos
}

export async function iniciarSesion(credenciales: Credenciales): Promise<RespuestaLogin> {
  const respuesta = await peticion<RespuestaLogin>('POST', '/api/auth/login', {
    cuerpo: credenciales,
    // Un 401 aquí significa credenciales incorrectas, no una sesión caducada.
    sin401: true,
  })
  return respuesta.datos
}

export async function obtenerUsuarioActual(): Promise<Usuario> {
  const respuesta = await peticion<Usuario>('GET', '/api/auth/yo')
  return respuesta.datos
}
