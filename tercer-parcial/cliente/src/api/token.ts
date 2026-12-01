// El cliente necesita recordar el token entre recargas para no pedir la contraseña otra vez.
// localStorage puede no estar disponible (modo privado, políticas del navegador), así que
// todas las operaciones deben tolerar errores sin romper la aplicación.

export const CLAVE_TOKEN = 'tareas.token'

export function guardarToken(token: string): void {
  try {
    localStorage.setItem(CLAVE_TOKEN, token)
  } catch {
    // Sin almacenamiento: la sesión durará lo que dure la pestaña.
  }
}

export function leerToken(): string | null {
  try {
    return localStorage.getItem(CLAVE_TOKEN)
  } catch {
    return null
  }
}

export function borrarToken(): void {
  try {
    localStorage.removeItem(CLAVE_TOKEN)
  } catch {
    // Sin almacenamiento no hay nada que borrar.
  }
}
