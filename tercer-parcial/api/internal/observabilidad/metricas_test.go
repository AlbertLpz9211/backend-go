package observabilidad

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func raspar(t *testing.T, m *Metricas) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Manejador().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("el manejador de metricas respondio %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("Content-Type de Prometheus esperado text/plain, obtenido %q", ct)
	}
	return rec.Body.String()
}

func TestMetricasTraficoPorPatronMetodoYCodigo(t *testing.T) {
	m := NuevasMetricas()
	m.Observar("/api/tareas/{id}", "GET", 200, 30*time.Millisecond)
	m.Observar("/api/tareas/{id}", "GET", 200, 10*time.Millisecond)
	m.Observar("/api/tareas/{id}", "GET", 404, 5*time.Millisecond)

	salida := raspar(t, m)
	// Las etiquetas salen en orden alfabetico: codigo, metodo, ruta.
	for _, linea := range []string{
		`http_peticiones_total{codigo="200",metodo="GET",ruta="/api/tareas/{id}"} 2`,
		`http_peticiones_total{codigo="404",metodo="GET",ruta="/api/tareas/{id}"} 1`,
	} {
		if !strings.Contains(salida, linea) {
			t.Errorf("falta la linea %q en:\n%s", linea, salida)
		}
	}
}

func TestMetricasLatenciaEsUnHistogramaConLasCubetasDeclaradas(t *testing.T) {
	m := NuevasMetricas()
	m.Observar("/api/tareas", "GET", 200, 30*time.Millisecond) // 0.030 s: mayor que 0.025 y menor o igual que 0.05
	salida := raspar(t, m)
	etiquetas := `metodo="GET",ruta="/api/tareas"`
	for _, linea := range []string{
		`http_duracion_segundos_bucket{` + etiquetas + `,le="0.025"} 0`,
		`http_duracion_segundos_bucket{` + etiquetas + `,le="0.05"} 1`,
		`http_duracion_segundos_bucket{` + etiquetas + `,le="10"} 1`,
		`http_duracion_segundos_bucket{` + etiquetas + `,le="+Inf"} 1`,
		`http_duracion_segundos_count{` + etiquetas + `} 1`,
	} {
		if !strings.Contains(salida, linea) {
			t.Errorf("falta %q en:\n%s", linea, salida)
		}
	}
	if !regexp.MustCompile(`http_duracion_segundos_sum\{` + etiquetas + `\} 0\.03`).MatchString(salida) {
		t.Errorf("la suma de la latencia debe ser 0.03 s:\n%s", salida)
	}
}

func TestMetricasErroresSoloCuentan5xx(t *testing.T) {
	m := NuevasMetricas()
	m.Observar("/api/tareas", "POST", 400, time.Millisecond)
	m.Observar("/api/tareas", "POST", 404, time.Millisecond)
	m.Observar("/api/tareas", "POST", 500, time.Millisecond)
	m.Observar("/api/tareas", "POST", 503, time.Millisecond)
	salida := raspar(t, m)
	if !strings.Contains(salida, `http_errores_5xx_total{metodo="POST",ruta="/api/tareas"} 2`) {
		t.Errorf("deben contarse exactamente los 2 errores 5xx:\n%s", salida)
	}
}

func TestMetricasPeticionesEnVuelo(t *testing.T) {
	m := NuevasMetricas()
	if !strings.Contains(raspar(t, m), "http_en_vuelo 0") {
		t.Fatalf("el gauge debe existir desde el principio en 0:\n%s", raspar(t, m))
	}
	m.EnVueloMas()
	m.EnVueloMas()
	if !strings.Contains(raspar(t, m), "http_en_vuelo 2") {
		t.Errorf("con dos peticiones abiertas el gauge vale 2:\n%s", raspar(t, m))
	}
	m.EnVueloMenos()
	if !strings.Contains(raspar(t, m), "http_en_vuelo 1") {
		t.Errorf("tras cerrar una el gauge vale 1:\n%s", raspar(t, m))
	}
}

func TestMetricasIncluyenElRuntimeDeGo(t *testing.T) {
	salida := raspar(t, NuevasMetricas())
	for _, familia := range []string{"go_goroutines", "go_memstats_alloc_bytes", "go_gc_duration_seconds"} {
		if !strings.Contains(salida, familia) {
			t.Errorf("falta la metrica de runtime %s (saturacion)", familia)
		}
	}
}

func TestMetricasCadaInstanciaTieneSuPropioRegistro(t *testing.T) {
	// Con un registro global, crear dos Metricas (dos pruebas, o dos enrutadores)
	// reventaria con "duplicate metrics collector registration". Y los contadores
	// de una no deben aparecer en la otra.
	a, b := NuevasMetricas(), NuevasMetricas()
	a.Observar("/solo-a", "GET", 200, time.Millisecond)
	if strings.Contains(raspar(t, b), "/solo-a") {
		t.Error("las metricas de una instancia se filtraron a otra")
	}
}
