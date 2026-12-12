package httpapi

import (
	"net/http"

	"biblioteca/internal/service"
)

// PrestamosHandler traduce HTTP ↔ PrestamoService.
type PrestamosHandler struct {
	svc *service.PrestamoService
}

func NuevoPrestamosHandler(svc *service.PrestamoService) *PrestamosHandler {
	return &PrestamosHandler{svc: svc}
}

// POST /prestamos → 201 | 404 (libro) | 409 (sin stock / ya prestado) | 422
func (h *PrestamosHandler) Prestar(w http.ResponseWriter, r *http.Request) {
	var in PrestamoEntrada
	if !leerJSON(w, r, &in) {
		return
	}
	p, err := h.svc.Prestar(r.Context(), in.LibroID, in.UsuarioID, in.Dias)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	// Sin cabecera Location: no existe GET /prestamos/{id} y Location debe
	// apuntar a algo que se pueda consultar. (Agregar esa ruta es un buen ejercicio.)
	escribirJSON(w, http.StatusCreated, prestamoDeDominio(p))
}

// POST /prestamos/{id}/devolucion → 200 | 404 | 409 (ya devuelto)
//
// ¿Por qué POST a una sub-ruta y no PATCH {"devuelto_en": ...}? Porque
// "devolver" es una ACCIÓN del negocio con efectos (sube disponibles), no la
// edición de un campo. Modelarla como sub-recurso deja el contrato claro.
func (h *PrestamosHandler) Devolver(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	p, err := h.svc.Devolver(r.Context(), id)
	if err != nil {
		escribirError(w, r, err)
		return
	}
	escribirJSON(w, http.StatusOK, prestamoDeDominio(p))
}

// GET /prestamos?activos=true → 200
func (h *PrestamosHandler) Listar(w http.ResponseWriter, r *http.Request) {
	ps, err := h.svc.Listar(r.Context(), r.URL.Query().Get("activos") == "true")
	if err != nil {
		escribirError(w, r, err)
		return
	}
	salida := make([]PrestamoSalida, 0, len(ps))
	for _, p := range ps {
		salida = append(salida, prestamoDeDominio(p))
	}
	escribirJSON(w, http.StatusOK, salida)
}
