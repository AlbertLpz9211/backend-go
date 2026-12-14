package diagnostico

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi"
)

func TestSinVariablePprofNoExiste(t *testing.T) {
	t.Setenv(VariableDireccion, "")
	if srv := NuevoServidorPprofDeEntorno(nil); srv != nil {
		t.Fatalf("sin %s no debe haber servidor de pprof, hubo uno en %q", VariableDireccion, srv.Addr)
	}
	if srv := NuevoServidorPprof("   ", nil); srv != nil {
		t.Fatal("una direccion de solo espacios cuenta como vacia")
	}
}

func TestConVariablePprofSirveElIndiceYNoCuelgaDeDefaultServeMux(t *testing.T) {
	t.Setenv(VariableDireccion, "127.0.0.1:6060")
	srv := NuevoServidorPprofDeEntorno(nil)
	if srv == nil || srv.Addr != "127.0.0.1:6060" {
		t.Fatalf("se esperaba un servidor en 127.0.0.1:6060, hubo %+v", srv)
	}
	if srv.WriteTimeout < 60e9 {
		t.Fatalf("WriteTimeout %v corta el perfil de CPU de 30 s", srv.WriteTimeout)
	}

	res := httptest.NewRecorder()
	srv.Handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/debug/pprof/goroutine?debug=1", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("goroutine: estado %d, se esperaba 200", res.Code)
	}

	// El enrutador PUBLICO de la API no debe conocer /debug/pprof/.
	// (OJO, hallazgo de esta sesion: importar "net/http/pprof" registra sus rutas en
	// http.DefaultServeMux SIEMPRE, por un init(). La API no usa DefaultServeMux, usa
	// chi, asi que no se expone; pero una API que si lo usara quedaria abierta aunque
	// nunca llamara a pprof. Por eso esta prueba revisa el enrutador publico real.)
	res = httptest.NewRecorder()
	httpapi.NuevoEnrutador(httpapi.Dependencias{}).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("el enrutador publico sirve pprof (estado %d)", res.Code)
	}
}

func TestDireccionAbierta(t *testing.T) {
	casos := map[string]bool{
		":6060":          true,
		"0.0.0.0:6060":   true,
		"127.0.0.1:6060": false,
		"localhost:6060": false,
		"[::1]:6060":     false,
		"basura":         true,
	}
	for dir, esperado := range casos {
		if got := direccionAbierta(dir); got != esperado {
			t.Errorf("direccionAbierta(%q) = %v, se esperaba %v", dir, got, esperado)
		}
	}
}
