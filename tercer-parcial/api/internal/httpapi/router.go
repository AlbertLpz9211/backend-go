// Package httpapi expone los endpoints HTTP REST y middlewares de la API.
package httpapi

import (
	"context"
	"net/http"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// Dependencias agrupa todo lo que el enrutador necesita. Se arma en main.go.
type Dependencias struct {
	Tareas       *service.TareaService
	Auth         *service.AuthService
	CORSOrigenes []string
	// Sondas son comprobaciones de salud por componente ("bd", "cache") que /salud
	// ejecuta en cada llamada. Puede ser nil: /salud responde solo {"estado":"ok"}.
	Sondas map[string]func(context.Context) error
}

// NuevoEnrutador construye el enrutador HTTP principal de la API.
func NuevoEnrutador(d Dependencias) chi.Router {
	r := chi.NewRouter()

	r.Use(middlewareRequestID)
	// CORS va ANTES de la autenticacion: el navegador manda las peticiones
	// "preflight" (OPTIONS) sin Authorization, y deben contestarse sin pedir token.
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: d.CORSOrigenes,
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

	r.Get("/salud", manejadorSalud(d.Sondas))

	autenticar := middlewareAutenticacion(d.Auth)

	// --- Autenticacion: registro y login son publicos; /yo exige token ---
	ah := nuevoAuthHandler(d.Auth)
	r.Route("/api/auth", func(r chi.Router) {
		r.Post("/registro", ah.registro)
		r.Post("/login", ah.login)
		r.With(autenticar).Get("/yo", ah.yo)
	})

	// --- Tareas: TODAS protegidas. Sin token valido ni siquiera se llega al handler ---
	h := nuevoTareasHandler(d.Tareas)
	r.Route("/api/tareas", func(r chi.Router) {
		r.Use(autenticar)

		r.Get("/", h.listar)
		r.Post("/", h.crear)

		// OJO con el orden: "/resumen" se registra ANTES de "/{id}".
		// Si "resumen" cayera en la ruta con parametro, el handler intentaria leerlo
		// como un entero y responderia 400 ("el identificador debe ser un entero").
		// Con chi v5 las rutas estaticas ganan a las de parametro aunque se
		// registren despues (se comprobo en este proyecto), pero NO se debe depender
		// de ese detalle: con otros enrutadores (ServeMux antiguo, gorilla/mux) el
		// orden SI decide, y asi el codigo se lee de arriba abajo como se ejecuta.
		// La prueba TestResumenNoSeConfundeConLaRutaConId fija este comportamiento.
		r.Get("/resumen", h.resumen)

		r.Get("/{id}", h.obtener)
		r.Put("/{id}", h.actualizar)
		r.Patch("/{id}", h.actualizarParcial)
		r.Delete("/{id}", h.eliminar)
	})

	return r
}
