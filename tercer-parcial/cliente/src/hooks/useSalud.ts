// La barra de navegación necesita refrescar cada pocos segundos el estado de la API para
// avisar al alumno si el servidor que está construyendo sigue en pie.
import { useEffect, useState } from 'react'
import { ErrorApi } from '../api/http'
import { obtenerSalud } from '../api/salud'

export type EstadoSalud = 'cargando' | 'en-linea' | 'degradada' | 'fuera-de-linea'

export function useSalud(intervaloMs = 10000): { estado: EstadoSalud } {
  const [estado, setEstado] = useState<EstadoSalud>('cargando')

  useEffect(() => {
    let vigente = true

    async function consultar(): Promise<void> {
      try {
        const salud = await obtenerSalud()
        if (!vigente) return
        const componenteConError = salud.bd === 'error' || salud.cache === 'error'
        if (salud.estado === 'ok' && !componenteConError) {
          setEstado('en-linea')
        } else {
          setEstado('degradada')
        }
      } catch (fallo) {
        if (!vigente) return
        if (fallo instanceof ErrorApi && fallo.estado === 503) {
          setEstado('degradada')
        } else {
          setEstado('fuera-de-linea')
        }
      }
    }

    void consultar()
    const temporizador = setInterval(() => {
      void consultar()
    }, intervaloMs)

    return () => {
      vigente = false
      clearInterval(temporizador)
    }
  }, [intervaloMs])

  return { estado }
}
