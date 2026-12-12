package httpapi

// Benchmarks de la sesion 23 (serializacion de la respuesta y middleware de
// observabilidad). Se corren con:
//
//	go test ./internal/httpapi -run '^$' -bench . -benchmem -count 10

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/go-chi/chi/v5"
)

// escritorDescarte es un http.ResponseWriter que tira lo que se le escribe: asi el
// benchmark mide NUESTRO codigo y no el costo de acumular bytes en un grabador
// (httptest.ResponseRecorder asigna memoria por cada escritura).
type escritorDescarte struct{ cabeceras http.Header }

func (e *escritorDescarte) Header() http.Header         { return e.cabeceras }
func (e *escritorDescarte) Write(p []byte) (int, error) { return len(p), nil }
func (e *escritorDescarte) WriteHeader(int)             {}

func paginaDePrueba(n int) domain.Pagina[domain.Tarea] {
	vence := "2026-12-20"
	datos := make([]domain.Tarea, n)
	for i := range datos {
		datos[i] = domain.Tarea{
			ID: int64(i + 1), Titulo: "Revisar informe de gestión #" + strconv.Itoa(i),
			Descripcion: "Descripción de la tarea con acentos y eñes, texto de relleno.",
			Prioridad:   domain.PrioridadAlta, Completada: i%2 == 0, Vence: &vence,
			Creada: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Actualizada: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
		}
	}
	return domain.Pagina[domain.Tarea]{Datos: datos, Pagina: 1, Limite: n, Total: 10000}
}

// BenchmarkResponderJSON mide serializar una pagina de tareas (json.Marshal + escribir).
func BenchmarkResponderJSON(b *testing.B) {
	for _, n := range []int{1, 20, 100} {
		b.Run("tareas_"+strconv.Itoa(n), func(b *testing.B) {
			pagina := paginaDePrueba(n)
			w := &escritorDescarte{cabeceras: http.Header{}}
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				responderJSON(w, http.StatusOK, pagina)
			}
		})
	}
}

// BenchmarkMiddlewareObservabilidad mide lo que cuesta la instrumentacion por
// peticion: el RequestID, el cronometro, el envoltorio del ResponseWriter, la
// observacion en el histograma de Prometheus y la linea de log JSON (a io.Discard).
// "base" es la MISMA ruta sin ningun middleware: la resta es el costo de la observabilidad.
func BenchmarkMiddlewareObservabilidad(b *testing.B) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	sin := chi.NewRouter()
	sin.Get("/api/tareas/{id}", ok)

	log := observabilidad.NuevoLogger(io.Discard, "json", slog.LevelInfo)
	con := chi.NewRouter()
	con.Use(middlewareRequestID)
	con.Use(middlewareObservabilidad(log, observabilidad.NuevasMetricas()))
	con.Get("/api/tareas/{id}", ok)

	casos := []struct {
		nombre string
		h      http.Handler
	}{{"base_sin_middleware", sin}, {"con_observabilidad", con}}
	for _, c := range casos {
		b.Run(c.nombre, func(b *testing.B) {
			w := &escritorDescarte{cabeceras: http.Header{}}
			r := httptest.NewRequest(http.MethodGet, "/api/tareas/42", nil)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				c.h.ServeHTTP(w, r)
			}
		})
	}
}
