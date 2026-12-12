package httpapi

import (
	"net/http"
	"strconv"

	"biblioteca/internal/domain"
	"biblioteca/internal/service"
)

// LibrosHandler traduce HTTP ↔ LibroService.
type LibrosHandler struct {
	svc *service.LibroService
}

func NuevoLibrosHandler(svc *service.LibroService) *LibrosHandler {
	return &LibrosHandler{svc: svc}
}

// POST /libros → 201 | 409 (ISBN repetido) | 422 (dato inválido o autor inexistente)
func (h *LibrosHandler) Crear(w http.ResponseWriter, r *http.Request) {
	var in LibroEntrada
	if !leerJSON(w, r, &in) {
		return
	}
	l, err := h.svc.Crear(r.Context(), in.aDominio())
	if err != nil {
		escribirError(w, r, err)
		return
	}
	w.Header().Set("Location", "/libros/"+itoa(l.ID))
	escribirJSON(w, http.StatusCreated, libroDeDominio(l))
}

// GET /libros?pagina=&tam=&autor_id=&anio_desde=&anio_hasta=&q=&con_stock=&orden=
func (h *LibrosHandler) Listar(w http.ResponseWriter, r *http.Request) {
	pagina, tam, ok := leerPaginacion(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := domain.FiltroLibros{
		Pagina:       pagina,
		Tam:          tam,
		Texto:        q.Get("q"),
		SoloConStock: q.Get("con_stock") == "true",
		Orden:        q.Get("orden"),
	}

	// Cada filtro numérico es opcional: si viene, debe ser número; si no, nil.
	if v := q.Get("autor_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			errPeticion(w, "autor_id debe ser un entero")
			return
		}
		f.AutorID = &n
	}
	if v := q.Get("anio_desde"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errPeticion(w, "anio_desde debe ser un entero")
			return
		}
		f.AnioDesde = &n
	}
	if v := q.Get("anio_hasta"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errPeticion(w, "anio_hasta debe ser un entero")
			return
		}
		f.AnioHasta = &n
	}
	// Orden inventado (o malicioso, como "titulo; DROP TABLE libros") → 400.
	if f.Orden != "" && !domain.OrdenLibroValido(f.Orden) {
		errPeticion(w, "orden inválido; usa uno de: titulo, -titulo, anio, -anio, id, -id")
		return
	}

	p, err := h.svc.Listar(r.Context(), f)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, paginaDeDominio(p, libroDeDominio))
}

// GET /libros/{id} → 200 | 404
func (h *LibrosHandler) Obtener(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	l, err := h.svc.Obtener(r.Context(), id)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, libroDeDominio(l))
}

// PUT /libros/{id} → 200. Reemplazo COMPLETO: lo que no mandes queda en cero
// (y la validación lo rechazará si es obligatorio).
func (h *LibrosHandler) Reemplazar(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	var in LibroEntrada
	if !leerJSON(w, r, &in) {
		return
	}
	l := in.aDominio()
	l.ID = id
	l, err := h.svc.Reemplazar(r.Context(), l)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, libroDeDominio(l))
}

// PATCH /libros/{id} → 200. Cambio PARCIAL: solo lo que mandes.
func (h *LibrosHandler) Modificar(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	var in LibroParcial
	if !leerJSON(w, r, &in) {
		return
	}
	l, err := h.svc.Modificar(r.Context(), id, service.CambiosLibro{
		Titulo: in.Titulo, AutorID: in.AutorID, ISBN: in.ISBN, Anio: in.Anio, Copias: in.Copias,
	})
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, libroDeDominio(l))
}

// DELETE /libros/{id} → 204 | 404 | 409 (tiene préstamos)
func (h *LibrosHandler) Eliminar(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Eliminar(r.Context(), id); err != nil {
		escribirError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
