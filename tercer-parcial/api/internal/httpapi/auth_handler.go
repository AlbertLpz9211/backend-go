package httpapi

import (
	"errors"
	"net/http"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
)

type authHandler struct {
	svc *service.AuthService
}

func nuevoAuthHandler(svc *service.AuthService) *authHandler {
	return &authHandler{svc: svc}
}

// registro responde 201 con {id, nombre, correo}; 409 si el correo ya existe; 422 si hay datos invalidos.
func (h *authHandler) registro(w http.ResponseWriter, r *http.Request) {
	var entrada domain.Registro
	if err := decodificarJSON(w, r, &entrada); err != nil {
		responderError(w, http.StatusBadRequest, "json_invalido", "cuerpo JSON no válido", nil)
		return
	}

	usuario, err := h.svc.Registrar(r.Context(), entrada)
	if errors.Is(err, domain.ErrDuplicado) {
		// Revelar que el correo ya existe permite enumerar cuentas; aqui es una
		// decision consciente porque el cliente necesita mostrar
		// "Ese correo ya esta registrado" (409). El login, en cambio, NO lo revela.
		responderError(w, http.StatusConflict, "conflicto", "ese correo ya está registrado", nil)
		return
	}
	if err != nil {
		responderErrorServicio(w, err)
		return
	}

	responderJSON(w, http.StatusCreated, usuario)
}

// login responde 200 con {token, expira_en, usuario} o 401 con un mensaje unico.
func (h *authHandler) login(w http.ResponseWriter, r *http.Request) {
	var entrada service.EntradaLogin
	if err := decodificarJSON(w, r, &entrada); err != nil {
		responderError(w, http.StatusBadRequest, "json_invalido", "cuerpo JSON no válido", nil)
		return
	}

	sesion, err := h.svc.IniciarSesion(r.Context(), entrada)
	if err != nil {
		responderErrorServicio(w, err)
		return
	}
	responderJSON(w, http.StatusOK, sesion)
}

// yo devuelve los datos del usuario dueño del token (ruta protegida por el middleware).
func (h *authHandler) yo(w http.ResponseWriter, r *http.Request) {
	usuarioID, ok := usuarioAutenticado(w, r)
	if !ok {
		return
	}

	usuario, err := h.svc.UsuarioActual(r.Context(), usuarioID)
	if errors.Is(err, domain.ErrNoEncontrado) {
		// Token firmado y vigente, pero la cuenta ya no existe: para el cliente
		// equivale a "no estas autenticado".
		responderNoAutenticado(w)
		return
	}
	if err != nil {
		responderErrorServicio(w, err)
		return
	}
	responderJSON(w, http.StatusOK, usuario)
}
