package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/go-chi/chi/v5"
)

// Prueba AGREGADA tras el congelado inicial (ver VERIFICACION_PASO4.md §1): el panic
// debe salir por slog (JSON, con request_id y redactado), no como pila en texto plano.
func TestRecuperarRegistraElPanicEnElLogEstructuradoYResponde500(t *testing.T) {
	var buf bufferSeguro
	log := observabilidad.NuevoLogger(&buf, "json", slog.LevelDebug)
	r := chi.NewRouter()
	r.Use(middlewareRequestID)
	r.Use(middlewareRecuperar(log))
	r.Get("/boom", func(http.ResponseWriter, *http.Request) {
		panic("fallo con Bearer abcdefghijklmnopqrstuvwxyz0123456789 dentro")
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set("X-Request-ID", "traza-panic-1")
	r.ServeHTTP(rec, req)

	verificarErrorSobre(t, rec, http.StatusInternalServerError, "error_interno", false)
	lineas := buf.lineasConMsg(t, "panic en el manejador")
	if len(lineas) != 1 {
		t.Fatalf("se esperaba 1 linea del panic, hay %d:\n%s", len(lineas), buf.String())
	}
	l := lineas[0]
	if l["level"] != "ERROR" || l["request_id"] != "traza-panic-1" {
		t.Errorf("debe ser ERROR con el request_id: %v", l)
	}
	if strings.Contains(buf.String(), "abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Errorf("el panic filtro un token al log: %s", buf.String())
	}
	if p, _ := l["pila"].(string); !strings.Contains(p, "recuperar_test.go") {
		t.Errorf("la pila debe indicar donde ocurrio el panic")
	}
}
