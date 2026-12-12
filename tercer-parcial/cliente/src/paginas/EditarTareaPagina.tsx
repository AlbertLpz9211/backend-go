// Pantalla para editar una tarea existente con el formulario completo.
import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { ErrorApi } from '../api/http'
import { obtenerTarea, reemplazarTarea } from '../api/tareas'
import type { Tarea, TareaCompleta } from '../api/tipos'
import { AvisoError } from '../componentes/AvisoError'
import { FormularioTarea } from '../componentes/FormularioTarea'

export function EditarTareaPagina() {
  const { id } = useParams()
  const navegar = useNavigate()
  const numero = Number(id)
  const [tarea, setTarea] = useState<Tarea | null>(null)
  const [error, setError] = useState<ErrorApi | null>(null)
  const [campos, setCampos] = useState<Record<string, string> | null>(null)
  const [cargando, setCargando] = useState(true)
  const [enviando, setEnviando] = useState(false)

  useEffect(() => {
    let vigente = true
    if (!Number.isInteger(numero)) {
      setCargando(false)
      setError(
        new ErrorApi({
          estado: 404,
          codigo: 'no-encontrada',
          mensaje: 'La tarea no existe',
        }),
      )
      return
    }

    setCargando(true)
    setError(null)
    void obtenerTarea(numero)
      .then((encontrada) => {
        if (vigente) setTarea(encontrada)
      })
      .catch((fallo: unknown) => {
        if (vigente && fallo instanceof ErrorApi) setError(fallo)
      })
      .finally(() => {
        if (vigente) setCargando(false)
      })

    return () => {
      vigente = false
    }
  }, [numero])

  async function guardar(datos: TareaCompleta): Promise<void> {
    setEnviando(true)
    setError(null)
    setCampos(null)
    try {
      await reemplazarTarea(numero, datos)
      navegar(`/tareas/${numero}`)
    } catch (fallo) {
      if (fallo instanceof ErrorApi) {
        setError(fallo)
        setCampos(fallo.campos)
      }
    } finally {
      setEnviando(false)
    }
  }

  if (cargando) {
    return <p>Cargando…</p>
  }

  if (!tarea) {
    if (error?.estado === 404) {
      return <h1 className="h3">La tarea no existe</h1>
    }
    return error ? <AvisoError error={error} /> : <p>La tarea no existe</p>
  }

  return (
    <section>
      <h1 className="h3 mb-3">Editar tarea</h1>
      {error ? <AvisoError error={error} /> : null}
      <FormularioTarea
        inicial={tarea}
        modoEdicion
        alEnviar={guardar}
        errores={campos}
        enviando={enviando}
      />
    </section>
  )
}
