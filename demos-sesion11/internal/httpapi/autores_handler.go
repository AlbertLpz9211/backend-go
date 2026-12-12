package httpapi

import (
	"net/http"

	"biblioteca/internal/service"
)

// AutoresHandler traduce HTTP ↔ AutorService. Cada método sigue la misma
// receta de 4 pasos: LEER la petición → LLAMAR al servicio → si hay error,
// escribirError → si no, escribirJSON con el código correcto.
type AutoresHandler struct {
	svc *service.AutorService
}

func NuevoAutoresHandler(svc *service.AutorService) *AutoresHandler {
	return &AutoresHandler{svc: svc}
}

// POST /autores → 201 Created
func (h *AutoresHandler) Crear(w http.ResponseWriter, r *http.Request) {
	var in AutorEntrada
	if !leerJSON(w, r, &in) {
		return
	}
	a, err := h.svc.Crear(r.Context(), in.aDominio())
	if err != nil {
		escribirError(w, r, err)
		return
	}
	// Location dice DÓNDE vive el recurso recién creado (convención REST).
	w.Header().Set("Location", "/autores/"+itoa(a.ID))
	escribirJSON(w, http.StatusCreated, autorDeDominio(a))
}

// GET /autores?q=&pagina=&tam= → 200
func (h *AutoresHandler) Listar(w http.ResponseWriter, r *http.Request) {
	pagina, tam, ok := leerPaginacion(w, r)
	if !ok {
		return
	}
	p, err := h.svc.Listar(r.Context(), r.URL.Query().Get("q"), pagina, tam)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, paginaDeDominio(p, autorDeDominio))
}

// GET /autores/{id} → 200 | 404
func (h *AutoresHandler) Obtener(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	a, err := h.svc.Obtener(r.Context(), id)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, autorDeDominio(a))
}

// PUT /autores/{id} → 200 | 404 | 422
func (h *AutoresHandler) Actualizar(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	var in AutorEntrada
	if !leerJSON(w, r, &in) {
		return
	}
	a := in.aDominio()
	a.ID = id // el id SIEMPRE sale de la URL, nunca del cuerpo
	a, err := h.svc.Actualizar(r.Context(), a)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, autorDeDominio(a))
}

// DELETE /autores/{id} → 204 | 404 | 409
func (h *AutoresHandler) Eliminar(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Eliminar(r.Context(), id); err != nil {
		escribirError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent) // 204: éxito, sin cuerpo
}
