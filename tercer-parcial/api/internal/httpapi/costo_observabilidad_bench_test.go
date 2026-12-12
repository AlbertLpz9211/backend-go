package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/go-chi/chi/v5"
)

// Micro-benchmarks del COSTO de observar: la misma ruta con y sin el middleware de
// observabilidad (registro JSON redactado + metricas). El manejador no hace trabajo,
// asi que la diferencia es el costo puro de la instrumentacion, por peticion.
//   go test -run xxx -bench CostoObservar -benchmem -count 5 ./internal/httpapi/

func enrutadorParaBench(instrumentado bool) http.Handler {
	r := chi.NewRouter()
	r.Use(middlewareRequestID)
	if instrumentado {
		log := observabilidad.NuevoLogger(io.Discard, "json", slog.LevelInfo)
		r.Use(middlewareObservabilidad(log, observabilidad.NuevasMetricas()))
	}
	r.Get("/api/tareas/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":1,"titulo":"tarea de prueba"}`))
	})
	return r
}

func benchCostoObservar(b *testing.B, instrumentado bool) {
	h := enrutadorParaBench(instrumentado)
	req := httptest.NewRequest(http.MethodGet, "/api/tareas/42", nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
}

func BenchmarkCostoObservarSin(b *testing.B) { benchCostoObservar(b, false) }
func BenchmarkCostoObservarCon(b *testing.B) { benchCostoObservar(b, true) }
