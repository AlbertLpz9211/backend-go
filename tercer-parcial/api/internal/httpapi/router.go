// Package httpapi expone los endpoints HTTP REST y middlewares de la API.
package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// NuevoEnrutador construye el enrutador HTTP principal de la API.
//
// Paso 1: solo GET /salud. Lo demas lo va a pedir el cliente en el paso 2.
func NuevoEnrutador(origenesCORS []string) chi.Router {
	r := chi.NewRouter()

	r.Use(middlewareRequestID)
	// Sin esto el navegador bloquea TODAS las peticiones del cliente, aunque
	// con curl funcionen. Location, X-Request-ID y Retry-After van en
	// ExposedHeaders porque si no, JavaScript no las puede leer aunque lleguen.
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: origenesCORS,
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders: []string{"Location", "X-Request-ID", "Retry-After"},
		MaxAge:         300,
	}))
	r.Use(middleware.Recoverer)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		responderError(w, http.StatusNotFound, "no_encontrado", "ruta no encontrada", nil)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		responderError(w, http.StatusMethodNotAllowed, "metodo_no_permitido", "método no permitido", nil)
	})

	r.Get("/salud", func(w http.ResponseWriter, r *http.Request) {
		responderJSON(w, http.StatusOK, map[string]string{"estado": "ok"})
	})

	return r
}
