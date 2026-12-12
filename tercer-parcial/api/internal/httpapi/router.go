// Package httpapi expone los endpoints HTTP REST y middlewares de la API.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"github.com/go-chi/chi/v5"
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

	// --- Paso 4: operar la API. Todo es opcional: lo que falte toma un valor seguro. ---

	Log          *slog.Logger             // nil = no se registra nada (pruebas)
	Metricas     *observabilidad.Metricas // nil = se crean metricas nuevas
	Entorno      string                   // "desarrollo" abre /metrics sin token; cualquier otro lo cierra
	MetricsToken string                   // vacio = ver protegerMetricas
	SaludPlazo   time.Duration            // plazo de cada sonda de /salud; 0 = 2 s
	// Limitador cuenta los intentos fallidos del login; nil = uno en memoria.
	Limitador        service.LimitadorIntentos
	LoginIntentosMax int           // 0 = 5 (el sexto intento fallido es el bloqueado)
	LoginVentana     time.Duration // 0 = 15 min
}

// NuevoEnrutador construye el enrutador HTTP principal de la API.
func NuevoEnrutador(d Dependencias) chi.Router {
	// Valores por omision seguros para lo que no se haya configurado.
	log := d.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	metricas := d.Metricas
	if metricas == nil {
		metricas = observabilidad.NuevasMetricas()
	}
	limite := d.Limitador
	if limite == nil {
		limite = limitador.NuevoMemoria(time.Now)
	}
	maxIntentos := d.LoginIntentosMax
	if maxIntentos <= 0 {
		maxIntentos = 5
	}
	ventanaLogin := d.LoginVentana
	if ventanaLogin <= 0 {
		ventanaLogin = 15 * time.Minute
	}

	r := chi.NewRouter()

	// ORDEN de los eslabones (de afuera hacia adentro). Importa:
	//  1. RequestID: genera/respeta el id y lo mete al contexto. Va primero para que
	//     TODO lo de adentro (incluido el log de la peticion) lo conozca.
	//  2. Observabilidad: mide y registra. Va ANTES de CORS y del Recoverer para
	//     que cuenten tambien las respuestas que ellos producen (la del preflight,
	//     el 500 de un panic).
	//  3. CORS: contesta el preflight sin pedir token. OJO con el codigo: go-chi/cors
	//     responde el preflight con 200, no con 204 (el estandar permite cualquier
	//     2xx). Medido:
	//         curl -s -o /dev/null -w '%{http_code}\n' -X OPTIONS \
	//           localhost:8080/api/tareas -H 'Origin: http://localhost:5173' \
	//           -H 'Access-Control-Request-Method: POST'     -> 200
	//     Y otra sorpresa de CORS: Access-Control-Allow-Headers solo aparece si el
	//     preflight PREGUNTA por ella (cabecera Access-Control-Request-Headers), y
	//     Access-Control-Expose-Headers NO viaja nunca en el preflight, solo en la
	//     respuesta real.
	//  4. Recuperar: convierte un panic en 500.
	r.Use(middlewareRequestID)
	r.Use(middlewareObservabilidad(log, metricas))
	// CORS va ANTES de la autenticacion: el navegador manda las peticiones
	// "preflight" (OPTIONS) sin Authorization, y deben contestarse sin pedir token.
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: d.CORSOrigenes,
		AllowedMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders: []string{"Location", "X-Request-ID", "Retry-After"},
		MaxAge:         300,
	}))
	r.Use(middlewareRecuperar(log))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		responderError(w, http.StatusNotFound, "no_encontrado", "ruta no encontrada", nil)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		responderError(w, http.StatusMethodNotAllowed, "metodo_no_permitido", "método no permitido", nil)
	})

	// "Vivo" y "listo" son preguntas distintas: ver salud.go.
	r.Get("/salud/vivo", manejadorVivo())
	r.Get("/salud", manejadorSalud(d.Sondas, d.SaludPlazo, log))
	// /metrics en formato Prometheus, con acceso controlado (ver metricas_handler.go).
	r.Get("/metrics", protegerMetricas(d.Entorno, d.MetricsToken, metricas.Manejador()).ServeHTTP)

	autenticar := middlewareAutenticacion(d.Auth)

	// --- Autenticacion: registro y login son publicos; /yo exige token ---
	ah := nuevoAuthHandler(d.Auth, limite, maxIntentos, ventanaLogin, log)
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
