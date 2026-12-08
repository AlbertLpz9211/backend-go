package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
)

type authHandler struct {
	svc *service.AuthService
	// Limite de tasa del login: a partir de `maxIntentos` fallos por correo+IP dentro
	// de `ventana`, el siguiente intento recibe 429.
	limitador   service.LimitadorIntentos
	maxIntentos int
	ventana     time.Duration
	log         *slog.Logger
}

func nuevoAuthHandler(svc *service.AuthService, lim service.LimitadorIntentos, maxIntentos int, ventana time.Duration, log *slog.Logger) *authHandler {
	return &authHandler{svc: svc, limitador: lim, maxIntentos: maxIntentos, ventana: ventana, log: log}
}

// claveLimite arma la clave del contador: correo + IP.
//
// POR QUE LAS DOS COSAS: solo por correo, cualquiera podria bloquear a otra persona
// escribiendo su correo mal a proposito (denegacion de servicio); solo por IP, un
// atacante con muchas IPs probaria sin limite contra un mismo correo y varios
// alumnos tras la misma red de la universidad se bloquearian entre si. Con la
// pareja, el bloqueo afecta a quien insiste desde ese lugar contra esa cuenta.
//
// El correo se guarda como HASH: en Redis (y en cualquier volcado) no queda un
// listado de correos en claro.
func claveLimite(correo, ip string) string {
	huella := sha256.Sum256([]byte(correo))
	return hex.EncodeToString(huella[:16]) + "|" + ip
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

// login responde 200 con {token, expira_en, usuario}, 401 con un mensaje unico, o
// 429 con Retry-After si ya hubo demasiados intentos fallidos.
func (h *authHandler) login(w http.ResponseWriter, r *http.Request) {
	var entrada service.EntradaLogin
	if err := decodificarJSON(w, r, &entrada); err != nil {
		// Un JSON roto no es un intento de adivinar una contrasena: no suma al contador.
		responderError(w, http.StatusBadRequest, "json_invalido", "cuerpo JSON no válido", nil)
		return
	}

	ctx := r.Context()
	correo := domain.NormalizarCorreo(entrada.Correo) // asi "ANA@x" y "ana@x" cuentan igual
	ip := ipCliente(r)
	clave := claveLimite(correo, ip)

	// 1. ¿Ya esta bloqueado? Se pregunta ANTES de comprobar la contrasena: un
	// bloqueado no debe poder seguir probando (ni siquiera acertando) y, de paso, no
	// se gasta un bcrypt (caro) en quien ya esta pasado de intentos.
	fallos, restante, err := h.limitador.Fallos(ctx, clave)
	if err != nil {
		// FALLAR ABIERTO: si el contador no responde, se deja pasar el intento. Lo
		// contrario (cerrar el login a todos porque Redis fallo) convertiria una
		// averia secundaria en una caida total. ConRespaldo ya evita llegar aqui casi siempre.
		h.log.WarnContext(ctx, "limite de tasa del login no disponible; se permite el intento", "error", err)
	} else if fallos >= h.maxIntentos {
		segundos := int((restante + time.Second - 1) / time.Second) // hacia ARRIBA: nunca avisar de menos
		if segundos < 1 {
			segundos = 1
		}
		h.log.WarnContext(ctx, "login bloqueado por demasiados intentos fallidos",
			"correo", observabilidad.EnmascararCorreo(correo), "ip", ip, "reintentar_en_s", segundos)
		// Retry-After en SEGUNDOS enteros (RFC 9110 §10.2.3). El navegador solo deja que
		// JavaScript la lea si esta en Access-Control-Expose-Headers (ver router.go).
		w.Header().Set("Retry-After", strconv.Itoa(segundos))
		responderError(w, http.StatusTooManyRequests, "demasiados_intentos",
			"demasiados intentos fallidos: espera "+strconv.Itoa(segundos)+" segundos antes de volver a intentarlo", nil)
		return
	}

	sesion, err := h.svc.IniciarSesion(ctx, entrada)
	if errors.Is(err, domain.ErrCredencialesInvalidas) {
		// Solo cuentan los fallos de CREDENCIALES (correo inexistente incluido: si no,
		// el 429 delataria que cuentas existen). Un error de la base (500) no es culpa del usuario.
		if errReg := h.limitador.RegistrarFallo(ctx, clave, h.ventana); errReg != nil {
			h.log.WarnContext(ctx, "no se pudo registrar el intento fallido en el limite de tasa", "error", errReg)
		}
	}
	if err != nil {
		responderErrorServicio(w, err)
		return
	}

	// 2. Login exitoso: se borra el contador de ESTE correo+IP, para que unos cuantos
	// tropiezos de quien por fin acerto no se le acumulen contra el proximo dia.
	if errLim := h.limitador.Limpiar(ctx, clave); errLim != nil {
		h.log.WarnContext(ctx, "no se pudo limpiar el contador del limite de tasa", "error", errLim)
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
