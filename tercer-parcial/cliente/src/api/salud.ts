// La barra de navegación y el panel de estado necesitan saber si la API está viva y si sus
// dependencias (base de datos y caché) responden bien.
import { peticion } from './http'
import type { Salud } from './tipos'

export async function obtenerSalud(): Promise<Salud> {
  const respuesta = await peticion<Salud>('GET', '/salud')
  return respuesta.datos
}
