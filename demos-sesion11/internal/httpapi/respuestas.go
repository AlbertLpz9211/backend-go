// Package httpapi es la capa de TRANSPORTE: traduce HTTP ↔ casos de uso.
// Conoce net/http y JSON; no conoce SQL.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"biblioteca/internal/domain"
)

// escribirJSON pone la cabecera, el código y el cuerpo, en ESE orden:
// después de WriteHeader ya no se pueden cambiar cabeceras.
func escribirJSON(w http.ResponseWriter, codigo int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(codigo)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("escribir respuesta", "err", err)
	}
}

// ErrorRespuesta es la forma ÚNICA de todos los errores de la API.
// Un contrato estable: el frontend siempre sabe dónde buscar el mensaje.
type ErrorRespuesta struct {
	Error string `json:"error"`
	Campo string `json:"campo,omitempty"`
}

// escribirError es el ÚNICO lugar que decide qué código HTTP corresponde a cada
// error del dominio. Agregar un error nuevo = agregar un caso aquí.
func escribirError(w http.ResponseWriter, r *http.Request, err error) {
	var ev *domain.ErrValidacion
	switch {
	case errors.As(err, &ev):
		escribirJSON(w, http.StatusUnprocessableEntity, ErrorRespuesta{Error: ev.Regla, Campo: ev.Campo}) // 422
	case errors.Is(err, domain.ErrNoEncontrado):
		escribirJSON(w, http.StatusNotFound, ErrorRespuesta{Error: err.Error()}) // 404
	case errors.Is(err, domain.ErrDuplicado), errors.Is(err, domain.ErrConflicto):
		escribirJSON(w, http.StatusConflict, ErrorRespuesta{Error: err.Error()}) // 409
	default:
		// Error inesperado: el detalle va al LOG (para ti), no al cliente
		// (que podría ser un atacante buscando pistas de tu base de datos).
		slog.Error("error interno", "metodo", r.Method, "ruta", r.URL.Path, "err", err)
		escribirJSON(w, http.StatusInternalServerError, ErrorRespuesta{Error: "error interno"}) // 500
	}
}

// errPeticion es para errores de FORMA de la petición (JSON roto, id que no es
// número): culpa del cliente antes de llegar al negocio → 400.
func errPeticion(w http.ResponseWriter, msg string) {
	escribirJSON(w, http.StatusBadRequest, ErrorRespuesta{Error: msg})
}

// leerJSON decodifica el cuerpo con tres protecciones:
//  1. MaxBytesReader: nadie nos manda un cuerpo de 2 GB.
//  2. DisallowUnknownFields: {"titlo": ...} (con error de dedo) es 400, no se ignora.
//  3. Un solo objeto JSON: "{...}{...}" se rechaza.
func leerJSON(w http.ResponseWriter, r *http.Request, destino any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(destino); err != nil {
		errPeticion(w, "JSON inválido: "+err.Error())
		return false
	}
	if dec.More() {
		errPeticion(w, "el cuerpo debe tener un solo objeto JSON")
		return false
	}
	return true
}

// leerID saca el {id} de la ruta y lo convierte a número.
func leerID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		errPeticion(w, "el id debe ser un entero positivo")
		return 0, false
	}
	return id, true
}

// leerPaginacion lee ?pagina=&tam= con valores por omisión y topes.
// El tope de tam evita que alguien pida ?tam=1000000 y tumbe la base.
func leerPaginacion(w http.ResponseWriter, r *http.Request) (pagina, tam int, ok bool) {
	pagina, tam = 1, 10
	q := r.URL.Query()
	if v := q.Get("pagina"); v != "" {
		n, err := strconv.Atoi(v)
		// Tope superior: con ?pagina=9223372036854775807 la cuenta (pagina-1)*tam
		// se desborda, da un OFFSET negativo y PostgreSQL respondería con error (500).
		if err != nil || n < 1 || n > 1_000_000 {
			errPeticion(w, "pagina debe ser un entero entre 1 y 1000000")
			return 0, 0, false
		}
		pagina = n
	}
	if v := q.Get("tam"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			errPeticion(w, "tam debe estar entre 1 y 100")
			return 0, 0, false
		}
		tam = n
	}
	return pagina, tam, true
}

// itoa convierte un id a texto, para armar la cabecera Location.
func itoa(n int64) string { return strconv.FormatInt(n, 10) }
