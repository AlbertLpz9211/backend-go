// Diálogo modal controlado por React para confirmar el borrado de una tarea.
export function ConfirmarBorrado({
  abierto,
  titulo,
  alConfirmar,
  alCancelar,
}: {
  abierto: boolean
  titulo: string
  alConfirmar(): void
  alCancelar(): void
}) {
  if (!abierto) return null

  return (
    <>
      <div className="modal show d-block" role="dialog" aria-modal="true">
        <div className="modal-dialog">
          <div className="modal-content">
            <div className="modal-header">
              <h5 className="modal-title">Borrar tarea</h5>
              <button
                type="button"
                className="btn-close"
                aria-label="Cerrar"
                onClick={alCancelar}
              />
            </div>
            <div className="modal-body">
              ¿Seguro que quieres borrar la tarea «{titulo}»?
            </div>
            <div className="modal-footer">
              <button type="button" className="btn btn-secondary" onClick={alCancelar}>
                Cancelar
              </button>
              <button type="button" className="btn btn-danger" onClick={alConfirmar}>
                Borrar
              </button>
            </div>
          </div>
        </div>
      </div>
      <div className="modal-backdrop show" />
    </>
  )
}
