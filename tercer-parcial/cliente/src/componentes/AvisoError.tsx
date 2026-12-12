// Aviso uniforme de errores de la API con el código HTTP, el código interno y el identificador
// de solicitud para poder correlacionar con los registros del servidor.
import type { ErrorApi } from '../api/http'

export function AvisoError({ error }: { error: ErrorApi }) {
  return (
    <div className="alert alert-danger" role="alert">
      <p className="mb-0">{error.mensaje}</p>
      <p className="mb-0 small">
        HTTP {error.estado} · {error.codigo}
      </p>
      <p className="mb-0 small">
        {error.idSolicitud
          ? `ID de solicitud: ${error.idSolicitud}`
          : '(la respuesta no trae X-Request-ID legible)'}
      </p>
    </div>
  )
}
