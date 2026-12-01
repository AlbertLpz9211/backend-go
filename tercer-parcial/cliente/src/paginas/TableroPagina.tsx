// Tablero con los cuatro totales que entrega la API.
import { useEffect, useState } from 'react'
import { ErrorApi } from '../api/http'
import { obtenerResumen } from '../api/tareas'
import type { Resumen } from '../api/tipos'
import { AvisoError } from '../componentes/AvisoError'

const TARJETAS: { clave: keyof Resumen; nombre: string }[] = [
  { clave: 'total', nombre: 'Total' },
  { clave: 'pendientes', nombre: 'Pendientes' },
  { clave: 'completadas', nombre: 'Completadas' },
  { clave: 'vencidas', nombre: 'Vencidas' },
]

export function TableroPagina() {
  const [resumen, setResumen] = useState<Resumen | null>(null)
  const [error, setError] = useState<ErrorApi | null>(null)
  const [recarga, setRecarga] = useState(0)

  useEffect(() => {
    let vigente = true
    setError(null)
    void obtenerResumen()
      .then((datos) => {
        if (vigente) setResumen(datos)
      })
      .catch((fallo: unknown) => {
        if (vigente && fallo instanceof ErrorApi) setError(fallo)
      })
    return () => {
      vigente = false
    }
  }, [recarga])

  return (
    <section>
      <div className="d-flex align-items-center justify-content-between mb-3">
        <h1 className="h3 mb-0">Tablero</h1>
        <button
          type="button"
          className="btn btn-primary"
          onClick={() => setRecarga((valor) => valor + 1)}
        >
          Actualizar
        </button>
      </div>

      {error ? <AvisoError error={error} /> : null}

      {resumen ? (
        <div className="row g-3">
          {TARJETAS.map(({ clave, nombre }) => (
            <div className="col-sm-6 col-lg-3" key={clave}>
              <div className="card" data-tarjeta={nombre}>
                <div className="card-body">
                  <h5 className="card-title">{nombre}</h5>
                  <p className="card-text display-6 mb-0">{resumen[clave]}</p>
                </div>
              </div>
            </div>
          ))}
        </div>
      ) : error ? null : (
        <p>Cargando…</p>
      )}
    </section>
  )
}
