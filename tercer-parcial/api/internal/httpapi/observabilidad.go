package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// rutaSinPatron es la etiqueta de las peticiones que NO coincidieron con ninguna
// ruta (404 por ruta inexistente). Es una constante a proposito: si se usara la
// ruta cruda, cada "/wp-admin/xyz" que pruebe un escaner crearia una serie nueva
// de metricas y una linea de log distinta (explosion de cardinalidad).
const rutaSinPatron = "sin_ruta"

// anotaciones es una "libreta" que el middleware de observabilidad pone en el
// contexto ANTES de que corra el resto de la cadena, para que los eslabones de
// adentro apunten en ella lo que el eslabon de afuera necesita al final.
//
// Es necesaria porque el contexto es inmutable hacia ARRIBA: el middleware de
// autenticacion crea un contexto nuevo con el id del usuario (context.WithValue),
// pero ese contexto solo lo ven los eslabones de adentro. El de afuera, que arma la
// linea de log al terminar, seguiria sin saber quien era. Un puntero compartido si
// lo ve.
type anotaciones struct {
	usuarioID atomic.Int64 // 0 = sin sesion (los ids reales empiezan en 1)
}

type claveAnotaciones struct{}

// anotarUsuario lo llama el middleware de autenticacion cuando el token es valido.
func anotarUsuario(ctx context.Context, usuarioID int64) {
	if a, ok := ctx.Value(claveAnotaciones{}).(*anotaciones); ok {
		a.usuarioID.Store(usuarioID)
	}
}

// ipCliente devuelve solo la IP del origen de la conexion (sin el puerto).
//
// OJO: es la IP del vecino TCP, que detras de un balanceador (Render, nginx) es la
// del balanceador. Leer X-Forwarded-For seria peor sin confiar en el proxy: lo
// escribe el cliente y un atacante pondria ahi la IP que quiera para evadir el
// limite de tasa.
func ipCliente(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// patronDeRuta devuelve el patron con el que chi atendio la peticion
// ("/api/tareas/{id}"), o rutaSinPatron si ninguna ruta coincidio.
func patronDeRuta(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		// OJO: dentro de un grupo montado (por ejemplo /api/tareas, que exige token) el
		// patron puede ser el comodin del grupo ("/api/tareas/*"). Pasa cuando una
		// respuesta sale ANTES de que el subenrutador resuelva la ruta, como el 401 del
		// middleware de autenticacion. Es una etiqueta honesta y ACOTADA (una por grupo
		// montado), asi que se conserva tal cual en lugar de esconderla como "sin_ruta".
		if patron := rctx.RoutePattern(); patron != "" {
			return patron
		}
	}
	return rutaSinPatron
}

// esRutaDeInfraestructura: sondeos que se repiten todo el dia (el cliente web
// pregunta por /salud cada 10 s; el orquestador y Prometheus tambien). Si salen en
// INFO tapan el log real, asi que, mientras respondan bien, se registran en DEBUG.
func esRutaDeInfraestructura(patron string) bool {
	return patron == "/salud" || patron == "/salud/vivo" || patron == "/metrics"
}

// middlewareObservabilidad mide cada peticion y deja UNA linea de log y UNA
// observacion en las metricas cuando termina.
//
// POR QUE LEER LA RUTA AL FINAL Y NO AL PRINCIPIO: este middleware corre ANTES de
// que el enrutador decida que ruta atiende la peticion. chi va llenando su
// contexto de ruta (RoutePattern) mientras enruta, de modo que al empezar esta
// vacio, y solo despues de next.ServeHTTP tiene el patron completo
// ("/api/tareas/{id}"). Por eso la linea se arma en el defer, al final.
func middlewareObservabilidad(log *slog.Logger, m *observabilidad.Metricas) func(http.Handler) http.Handler {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inicio := time.Now()
			notas := &anotaciones{}
			r = r.WithContext(context.WithValue(r.Context(), claveAnotaciones{}, notas))

			// NewWrapResponseWriter envuelve al ResponseWriter para recordar el codigo y
			// los bytes escritos (el original no los expone) sin perder interfaces
			// opcionales como Flusher o Hijacker.
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			m.EnVueloMas()
			// defer: se ejecuta SIEMPRE, incluso si el manejador entra en panico.
			defer func() {
				m.EnVueloMenos()
				duracion := time.Since(inicio)

				estado := ww.Status()
				if estado == 0 {
					estado = http.StatusOK // si nadie llamo a WriteHeader, Go responde 200
				}
				patron := patronDeRuta(r)
				m.Observar(patron, r.Method, estado, duracion)

				nivel := slog.LevelInfo
				switch {
				case estado >= 500:
					nivel = slog.LevelError
				case estado >= 400:
					nivel = slog.LevelWarn
				case esRutaDeInfraestructura(patron):
					nivel = slog.LevelDebug
				}
				atributos := []slog.Attr{
					slog.String("metodo", r.Method),
					slog.String("ruta", patron),
					slog.Int("estado", estado),
					slog.Float64("duracion_ms", float64(duracion.Microseconds())/1000),
					slog.Int("bytes", ww.BytesWritten()),
					slog.String("ip", ipCliente(r)),
				}
				if id := notas.usuarioID.Load(); id != 0 {
					atributos = append(atributos, slog.Int64("usuario_id", id))
				}
				// r.Context() lleva el request_id: el manejador de contexto lo agrega solo.
				log.LogAttrs(r.Context(), nivel, "peticion", atributos...)
			}()

			siguiente.ServeHTTP(ww, r)
		})
	}
}

// middlewareRecuperar convierte un panic en un 500 ordinario y lo registra con
// slog (con request_id y pasando por el redactor). Reemplaza a chi's Recoverer, que
// escribe la pila en texto plano a stderr, fuera del log estructurado y sin redaccion.
func middlewareRecuperar(log *slog.Logger) func(http.Handler) http.Handler {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				recuperado := recover()
				if recuperado == nil {
					return
				}
				// http.ErrAbortHandler es la forma OFICIAL de abortar una respuesta
				// (net/http la silencia): no es un error nuestro y se vuelve a lanzar.
				if recuperado == http.ErrAbortHandler {
					panic(recuperado)
				}
				log.ErrorContext(r.Context(), "panic en el manejador",
					"panic", fmt.Sprint(recuperado), "pila", string(debug.Stack()))
				responderError(w, http.StatusInternalServerError, "error_interno", "error interno del servidor", nil)
			}()
			siguiente.ServeHTTP(w, r)
		})
	}
}
