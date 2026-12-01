// Controles de paginación construidos a partir del total que devuelve la API.
export interface PropsPaginacion {
  pagina: number
  limite: number
  total: number
  alCambiar: (pagina: number) => void
}

export function Paginacion({ pagina, limite, total, alCambiar }: PropsPaginacion) {
  const totalPaginas = Math.max(1, Math.ceil(total / limite))

  return (
    <nav className="d-flex align-items-center justify-content-between" aria-label="Paginación">
      <button
        type="button"
        className="btn btn-outline-secondary btn-sm"
        onClick={() => alCambiar(pagina - 1)}
        disabled={pagina <= 1}
      >
        Anterior
      </button>
      <span>
        Página {pagina} de {totalPaginas} · total {total}
      </span>
      <button
        type="button"
        className="btn btn-outline-secondary btn-sm"
        onClick={() => alCambiar(pagina + 1)}
        disabled={pagina >= totalPaginas}
      >
        Siguiente
      </button>
    </nav>
  )
}
