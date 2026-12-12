package observabilidad

import (
	"strings"
	"testing"
	"time"
)

// Prueba AGREGADA tras el congelado inicial (ver VERIFICACION_PASO4.md §1): Go acepta
// cualquier palabra como metodo HTTP, y sin normalizar cada una crearia series nuevas.
func TestMetricasMetodosRarosSeAgrupanEnOTRO(t *testing.T) {
	m := NuevasMetricas()
	for _, metodo := range []string{"FOO", "BAR", "AAAAAAAAAAAAAAAA", "get"} {
		m.Observar("/x", metodo, 200, time.Millisecond)
	}
	m.Observar("/x", "GET", 200, time.Millisecond)
	salida := raspar(t, m)
	if !strings.Contains(salida, `http_peticiones_total{codigo="200",metodo="OTRO",ruta="/x"} 4`) {
		t.Errorf("los 4 metodos raros deben sumar en metodo=\"OTRO\":\n%s", salida)
	}
	if !strings.Contains(salida, `http_peticiones_total{codigo="200",metodo="GET",ruta="/x"} 1`) {
		t.Errorf("GET sigue siendo GET:\n%s", salida)
	}
	for _, rara := range []string{"FOO", "BAR", "AAAA"} {
		if strings.Contains(salida, rara) {
			t.Errorf("el metodo %s se colo como etiqueta", rara)
		}
	}
}
