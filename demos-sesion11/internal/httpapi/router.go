package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Pinger es lo mínimo que necesita el health check: algo que responda Ping.
// *pgxpool.Pool lo cumple, y así este paquete no importa pgx.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Handlers agrupa todo lo que el router necesita, para no pasar 4 argumentos sueltos.
type Handlers struct {
	Autores   *AutoresHandler
	Libros    *LibrosHandler
	Prestamos *PrestamosHandler
	DB        Pinger
}

// NuevoRouter arma la tabla "verbo + ruta → función" y la cadena de middleware.
func NuevoRouter(h Handlers) http.Handler {
	r := chi.NewRouter()

	// MIDDLEWARE: funciones que envuelven a TODAS las rutas, como capas de cebolla.
	// La petición entra por la de arriba y la respuesta sale por la misma.
	r.Use(middleware.RequestID)                 // le pone un id único a cada petición
	r.Use(middleware.RealIP)                    // confía en X-Forwarded-For: úsalo SOLO detrás de un proxy de confianza
	r.Use(middleware.Logger)                    // una línea de log por petición
	r.Use(middleware.Recoverer)                 // un panic → 500, no tumba el servidor
	r.Use(middleware.Timeout(10 * time.Second)) // cancela r.Context() a los 10 s

	r.Get("/salud", func(w http.ResponseWriter, r *http.Request) {
		if err := h.DB.Ping(r.Context()); err != nil {
			escribirJSON(w, http.StatusServiceUnavailable, map[string]string{"estado": "sin base de datos"})
			return
		}
		escribirJSON(w, http.StatusOK, map[string]string{"estado": "ok"})
	})

	// r.Route agrupa las rutas que comparten prefijo.
	r.Route("/autores", func(r chi.Router) {
		r.Post("/", h.Autores.Crear)
		r.Get("/", h.Autores.Listar)
		r.Get("/{id}", h.Autores.Obtener)
		r.Put("/{id}", h.Autores.Actualizar)
		r.Delete("/{id}", h.Autores.Eliminar)
	})

	r.Route("/libros", func(r chi.Router) {
		r.Post("/", h.Libros.Crear)
		r.Get("/", h.Libros.Listar)
		r.Get("/{id}", h.Libros.Obtener)
		r.Put("/{id}", h.Libros.Reemplazar)
		r.Patch("/{id}", h.Libros.Modificar)
		r.Delete("/{id}", h.Libros.Eliminar)
	})

	r.Route("/prestamos", func(r chi.Router) {
		r.Post("/", h.Prestamos.Prestar)
		r.Get("/", h.Prestamos.Listar)
		r.Post("/{id}/devolucion", h.Prestamos.Devolver)
	})

	return r
}
