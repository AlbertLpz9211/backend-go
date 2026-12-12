// Pantalla para crear una tarea desde un formulario vacío.
import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ErrorApi } from '../api/http'
import { crearTarea } from '../api/tareas'
import type { TareaCompleta } from '../api/tipos'
import { AvisoError } from '../componentes/AvisoError'
import { FormularioTarea } from '../componentes/FormularioTarea'

export function NuevaTareaPagina() {
  const navegar = useNavigate()
  const [error, setError] = useState<ErrorApi | null>(null)
  const [campos, setCampos] = useState<Record<string, string> | null>(null)
  const [enviando, setEnviando] = useState(false)
  const [sinUbicacion, setSinUbicacion] = useState(false)
  const temporizador = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    return () => {
      if (temporizador.current !== null) clearTimeout(temporizador.current)
    }
  }, [])

  async function enviar(tarea: TareaCompleta): Promise<void> {
    setEnviando(true)
    setError(null)
    setCampos(null)
    try {
      const { ubicacion } = await crearTarea({
        titulo: tarea.titulo,
        descripcion: tarea.descripcion,
        prioridad: tarea.prioridad,
        vence: tarea.vence,
      })

      const coincidencia = ubicacion?.match(/(\d+)\/?$/)
      const id = coincidencia?.[1]
      if (id) {
        navegar(`/tareas/${id}`)
        return
      }

      setSinUbicacion(true)
      temporizador.current = setTimeout(() => {
        navegar('/tareas')
      }, 3000)
    } catch (fallo) {
      if (fallo instanceof ErrorApi) {
        setError(fallo)
        setCampos(fallo.campos)
      }
    } finally {
      setEnviando(false)
    }
  }

  return (
    <section>
      <h1 className="h3 mb-3">Nueva tarea</h1>

      {sinUbicacion ? (
        <div className="alert alert-warning" role="alert">
          Tarea creada, pero la respuesta no trae una cabecera Location legible
        </div>
      ) : null}
      {error ? <AvisoError error={error} /> : null}

      <FormularioTarea
        alEnviar={enviar}
        errores={campos}
        enviando={enviando}
      />
    </section>
  )
}
