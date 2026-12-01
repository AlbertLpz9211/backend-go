// Pantalla para cualquier ruta desconocida.
import { Link } from 'react-router-dom'

export function NoEncontradaPagina() {
  return (
    <section>
      <h1 className="h3">Página no encontrada</h1>
      <Link to="/tareas">Volver a las tareas</Link>
    </section>
  )
}
