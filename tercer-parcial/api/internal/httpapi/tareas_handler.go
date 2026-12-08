package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"github.com/go-chi/chi/v5"
)

type tareasHandler struct {
	svc *service.TareaService
}

func nuevoTareasHandler(svc *service.TareaService) *tareasHandler {
	return &tareasHandler{svc: svc}
}

// resumen devuelve los contadores del tablero del usuario (con cache en Redis).
func (h *tareasHandler) resumen(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	res, err := h.svc.Resumen(r.Context(), usuarioID)
	if err != nil {
		responderErrorServicio(w, err)
		return
	}
	responderJSON(w, http.StatusOK, res)
}

func (h *tareasHandler) listar(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	filtro, err := parsearFiltro(r)
	if err != nil {
		responderError(w, http.StatusBadRequest, "parametro_invalido", err.Error(), nil)
		return
	}

	pagina, err := h.svc.Listar(r.Context(), usuarioID, filtro)
	if err != nil {
		responderErrorServicio(w, err)
		return
	}
	if pagina.Datos == nil {
		pagina.Datos = make([]domain.Tarea, 0)
	}

	responderJSON(w, http.StatusOK, pagina)
}

func (h *tareasHandler) crear(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	var entrada service.EntradaCrearTarea
	if err := decodificarJSON(w, r, &entrada); err != nil {
		responderError(w, http.StatusBadRequest, "json_invalido", "cuerpo JSON no válido", nil)
		return
	}

	creada, err := h.svc.Crear(r.Context(), usuarioID, entrada)
	if err != nil {
		responderErrorServicio(w, err)
		return
	}

	w.Header().Set("Location", fmt.Sprintf("/api/tareas/%d", creada.ID))
	responderJSON(w, http.StatusCreated, creada)
}

func (h *tareasHandler) obtener(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	id, err := extraerID(r)
	if err != nil {
		responderError(w, http.StatusBadRequest, "parametro_invalido", err.Error(), nil)
		return
	}

	tarea, err := h.svc.Obtener(r.Context(), usuarioID, id)
	if err != nil {
		responderErrorServicio(w, err)
		return
	}

	responderJSON(w, http.StatusOK, tarea)
}

func (h *tareasHandler) actualizar(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	id, err := extraerID(r)
	if err != nil {
		responderError(w, http.StatusBadRequest, "parametro_invalido", err.Error(), nil)
		return
	}

	var entrada service.EntradaActualizarTarea
	if err := decodificarJSON(w, r, &entrada); err != nil {
		responderError(w, http.StatusBadRequest, "json_invalido", "cuerpo JSON no válido", nil)
		return
	}

	actualizada, err := h.svc.Actualizar(r.Context(), usuarioID, id, entrada)
	if err != nil {
		responderErrorServicio(w, err)
		return
	}

	responderJSON(w, http.StatusOK, actualizada)
}

func (h *tareasHandler) actualizarParcial(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	id, err := extraerID(r)
	if err != nil {
		responderError(w, http.StatusBadRequest, "parametro_invalido", err.Error(), nil)
		return
	}

	var entrada service.EntradaParcialTarea
	if err := decodificarJSON(w, r, &entrada); err != nil {
		responderError(w, http.StatusBadRequest, "json_invalido", "cuerpo JSON no válido", nil)
		return
	}

	actualizada, err := h.svc.ActualizarParcial(r.Context(), usuarioID, id, entrada)
	if err != nil {
		responderErrorServicio(w, err)
		return
	}

	responderJSON(w, http.StatusOK, actualizada)
}

func (h *tareasHandler) eliminar(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	id, err := extraerID(r)
	if err != nil {
		responderError(w, http.StatusBadRequest, "parametro_invalido", err.Error(), nil)
		return
	}

	if err := h.svc.Eliminar(r.Context(), usuarioID, id); err != nil {
		responderErrorServicio(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func extraerID(r *http.Request) (int64, error) {
	crudo := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(crudo, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("el identificador debe ser un entero positivo")
	}
	return id, nil
}

func parsearFiltro(r *http.Request) (domain.FiltroTareas, error) {
	q := r.URL.Query()
	filtro := domain.FiltroTareas{
		Texto:  strings.TrimSpace(q.Get("q")),
		Orden:  domain.OrdenCreadaDesc,
		Pagina: 1,
		Limite: 10,
	}

	if rawEstado := strings.TrimSpace(q.Get("estado")); rawEstado != "" {
		estado := domain.EstadoFiltro(rawEstado)
		switch estado {
		case domain.EstadoPendiente, domain.EstadoCompletada:
			filtro.Estado = &estado
		default:
			return domain.FiltroTareas{}, errors.New("parámetro estado no válido")
		}
	}

	if rawOrden := strings.TrimSpace(q.Get("orden")); rawOrden != "" {
		orden := domain.OrdenTareas(rawOrden)
		switch orden {
		case domain.OrdenCreadaDesc, domain.OrdenCreadaAsc, domain.OrdenTituloAsc, domain.OrdenPrioridadDesc, domain.OrdenVenceAsc:
			filtro.Orden = orden
		default:
			return domain.FiltroTareas{}, errors.New("parámetro orden no válido")
		}
	}

	if rawPagina := strings.TrimSpace(q.Get("pagina")); rawPagina != "" {
		pagina, err := strconv.Atoi(rawPagina)
		if err != nil || pagina < 1 {
			return domain.FiltroTareas{}, errors.New("parámetro pagina debe ser un entero mayor o igual a 1")
		}
		filtro.Pagina = pagina
	}

	if rawLimite := strings.TrimSpace(q.Get("limite")); rawLimite != "" {
		limite, err := strconv.Atoi(rawLimite)
		if err != nil || limite < 1 || limite > 100 {
			return domain.FiltroTareas{}, errors.New("parámetro limite debe estar entre 1 y 100")
		}
		filtro.Limite = limite
	}

	return filtro, nil
}
