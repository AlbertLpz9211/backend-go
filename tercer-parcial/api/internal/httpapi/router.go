// Package httpapi expone los endpoints HTTP REST y middlewares de la API.
package httpapi

import (
	"net/http"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// NuevoEnrutador construye el enrutador HTTP principal de la API.
func NuevoEnrutador(svc *service.TareaService, origenesCORS []string) chi.Router {
	r := chi.NewRouter()

	r.Use(middlewareRequestID)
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

	h := nuevoTareasHandler(svc)
	r.Route("/api/tareas", func(r chi.Router) {
		r.Get("/", h.listar)
		r.Post("/", h.crear)
		r.Get("/{id}", h.obtener)
		r.Put("/{id}", h.actualizar)
		r.Patch("/{id}", h.actualizarParcial)
		r.Delete("/{id}", h.eliminar)
	})

	return r
}

