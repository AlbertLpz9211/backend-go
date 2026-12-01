// Insignia que resume el sondeo de /salud: en línea, degradada o fuera de línea.
import { useSalud } from '../hooks/useSalud'

export function IndicadorSalud({ intervaloMs }: { intervaloMs?: number }) {
  const { estado } = useSalud(intervaloMs)

  if (estado === 'en-linea') {
    return <span className="badge bg-success">API en línea</span>
  }
  if (estado === 'degradada') {
    return <span className="badge bg-warning text-dark">API degradada</span>
  }
  if (estado === 'fuera-de-linea') {
    return <span className="badge bg-danger">API fuera de línea</span>
  }
  return <span className="badge bg-secondary">Comprobando API…</span>
}
