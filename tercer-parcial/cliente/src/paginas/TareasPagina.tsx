// Pantalla principal: lista de tareas con filtros, tabla y paginación.
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ErrorApi } from '../api/http'
import { actualizarTarea, eliminarTarea } from '../api/tareas'
import type { Tarea } from '../api/tipos'
import { AvisoError } from '../componentes/AvisoError'
import { ConfirmarBorrado } from '../componentes/ConfirmarBorrado'
import { FiltrosTareas } from '../componentes/FiltrosTareas'
import { Paginacion } from '../componentes/Paginacion'
import { TablaTareas } from '../componentes/TablaTareas'
import { useTareas } from '../hooks/useTareas'

export function TareasPagina() {
  const navegar = useNavigate()
  const { pagina, cargando, error, filtros, cambiarFiltros, irAPagina, recargar } = useTareas()
  const [optimistas, setOptimistas] = useState<Record<number, boolean>>({})
  const [errorAccion, setErrorAccion] = useState<ErrorApi | null>(null)
  const [porBorrar, setPorBorrar] = useState<Tarea | null>(null)

  const tareas =
    pagina?.datos.map((tarea) => {
      const completada = optimistas[tarea.id]
      return completada === undefined ? tarea : { ...tarea, completada }
    }) ?? []

  async function alternarCompletada(tarea: Tarea, completada: boolean): Promise<void> {
    setOptimistas((actuales) => ({ ...actuales, [tarea.id]: completada }))
    setErrorAccion(null)
    try {
      const guardada = await actualizarTarea(tarea.id, { completada })
      setOptimistas((actuales) => ({ ...actuales, [tarea.id]: guardada.completada }))
      recargar()
    } catch (fallo) {
      setOptimistas((actuales) => {
        const copia = { ...actuales }
        delete copia[tarea.id]
        return copia
      })
      if (fallo instanceof ErrorApi) setErrorAccion(fallo)
    }
  }

  async function borrar(): Promise<void> {
    if (!porBorrar) return
    const tarea = porBorrar
    setPorBorrar(null)
    setErrorAccion(null)
    try {
      await eliminarTarea(tarea.id)
      recargar()
    } catch (fallo) {
      if (fallo instanceof ErrorApi) setErrorAccion(fallo)
    }
  }

  return (
    <section>
      <h1 className="h3 mb-3">Tareas</h1>

      <FiltrosTareas filtros={filtros} alCambiar={cambiarFiltros} />

      {error ? <AvisoError error={error} /> : null}
      {errorAccion ? <AvisoError error={errorAccion} /> : null}

      {cargando && !pagina ? (
        <p>Cargando…</p>
      ) : pagina ? (
        tareas.length === 0 ? (
          <p>No hay tareas</p>
        ) : (
          <>
            <TablaTareas
              tareas={tareas}
              alAlternarCompletada={(tarea, completada) => {
                void alternarCompletada(tarea, completada)
              }}
              alEditar={(tarea) => navegar(`/tareas/${tarea.id}/editar`)}
              alBorrar={(tarea) => setPorBorrar(tarea)}
            />
            <Paginacion
              pagina={pagina.pagina}
              limite={pagina.limite}
              total={pagina.total}
              alCambiar={irAPagina}
            />
          </>
        )
      ) : null}

      <ConfirmarBorrado
        abierto={porBorrar !== null}
        titulo={porBorrar?.titulo ?? ''}
        alConfirmar={() => {
          void borrar()
        }}
        alCancelar={() => setPorBorrar(null)}
      />
    </section>
  )
}
