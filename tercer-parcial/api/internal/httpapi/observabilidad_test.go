package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// --- Registro por peticion ---------------------------------------------------

func TestRegistroUnaLineaPorPeticionConPatronDeRutaYRequestID(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	rec := e.conToken(http.MethodGet, "/api/tareas/99999", map[string]string{"X-Request-ID": "prueba-de-clase-123"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("precondicion: la tarea 99999 no existe, se esperaba 404 y fue %d", rec.Code)
	}

	lineas := e.log.lineasConMsg(t, "peticion")
	if len(lineas) != 1 {
		t.Fatalf("se esperaba EXACTAMENTE una linea 'peticion', hay %d:\n%s", len(lineas), e.log.String())
	}
	l := lineas[0]
	if l["request_id"] != "prueba-de-clase-123" {
		t.Errorf("request_id = %v: el log debe respetar el X-Request-ID que mando el cliente", l["request_id"])
	}
	if l["metodo"] != "GET" {
		t.Errorf("metodo = %v", l["metodo"])
	}
	if l["ruta"] != "/api/tareas/{id}" {
		t.Errorf("ruta = %v: debe ser el PATRON, no la ruta concreta", l["ruta"])
	}
	if l["estado"] != float64(404) {
		t.Errorf("estado = %v", l["estado"])
	}
	if l["level"] != "WARN" {
		t.Errorf("un 404 es del cliente: nivel WARN, fue %v", l["level"])
	}
	if d, ok := l["duracion_ms"].(float64); !ok || d < 0 {
		t.Errorf("duracion_ms debe ser un numero >= 0: %v", l["duracion_ms"])
	}
	if b, ok := l["bytes"].(float64); !ok || b <= 0 {
		t.Errorf("bytes debe ser > 0 (el cuerpo del 404): %v", l["bytes"])
	}
	if l["ip"] != "192.0.2.1" {
		t.Errorf("ip = %v: debe ser solo la IP, sin puerto", l["ip"])
	}
	if l["usuario_id"] != float64(1) {
		t.Errorf("usuario_id = %v: con sesion debe constar el id del usuario (Ana = 1)", l["usuario_id"])
	}
	if strings.Contains(e.log.String(), "99999") {
		t.Errorf("la ruta concreta se filtro al log:\n%s", e.log.String())
	}
	if rec.Header().Get("X-Request-ID") != "prueba-de-clase-123" {
		t.Errorf("la respuesta debe devolver el mismo id")
	}
}

func TestRegistroSinSesionNoInventaUsuario(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	e.peticion(http.MethodGet, "/api/tareas", "", "", nil) // sin token: 401
	lineas := e.log.lineasConMsg(t, "peticion")
	if len(lineas) != 1 {
		t.Fatalf("lineas: %d", len(lineas))
	}
	if _, hay := lineas[0]["usuario_id"]; hay {
		t.Errorf("sin sesion no debe haber usuario_id: %v", lineas[0])
	}
	if lineas[0]["estado"] != float64(401) || lineas[0]["level"] != "WARN" {
		t.Errorf("un 401 es WARN con estado 401: %v", lineas[0])
	}
}

func enrutadorMedido(log *slog.Logger, m *observabilidad.Metricas, registrar func(r chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(middlewareRequestID)
	r.Use(middlewareObservabilidad(log, m))
	r.Use(middleware.Recoverer)
	registrar(r)
	return r
}

func TestRegistroElNivelDependeDelCodigo(t *testing.T) {
	var buf bufferSeguro
	log := observabilidad.NuevoLogger(&buf, "json", slog.LevelDebug)
	h := enrutadorMedido(log, observabilidad.NuevasMetricas(), func(r chi.Router) {
		for ruta, codigo := range map[string]int{"/c200": 200, "/c201": 201, "/c204": 204, "/c301": 301, "/c400": 400, "/c404": 404, "/c429": 429, "/c500": 500, "/c503": 503} {
			r.Get(ruta, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(codigo) })
		}
	})
	esperado := map[string]string{
		"/c200": "INFO", "/c201": "INFO", "/c204": "INFO", "/c301": "INFO",
		"/c400": "WARN", "/c404": "WARN", "/c429": "WARN", "/c500": "ERROR", "/c503": "ERROR",
	}
	for ruta := range esperado {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, ruta, nil))
	}
	vistas := 0
	for _, l := range buf.lineasConMsg(t, "peticion") {
		ruta, _ := l["ruta"].(string)
		if l["level"] != esperado[ruta] {
			t.Errorf("%s (estado %v): nivel %v, se esperaba %s", ruta, l["estado"], l["level"], esperado[ruta])
		}
		vistas++
	}
	if vistas != len(esperado) {
		t.Fatalf("se esperaban %d lineas, hay %d", len(esperado), vistas)
	}
}

func TestRegistroContabilizaLosBytesEscritos(t *testing.T) {
	var buf bufferSeguro
	h := enrutadorMedido(observabilidad.NuevoLogger(&buf, "json", slog.LevelInfo), observabilidad.NuevasMetricas(), func(r chi.Router) {
		r.Get("/bytes", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("12345")) // sin WriteHeader: el estado es 200 implicito
			_, _ = w.Write([]byte("678"))
		})
	})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/bytes", nil))
	lineas := buf.lineasConMsg(t, "peticion")
	if len(lineas) != 1 {
		t.Fatalf("se esperaba 1 linea 'peticion', hay %d", len(lineas))
	}
	l := lineas[0]
	if l["bytes"] != float64(8) || l["estado"] != float64(200) {
		t.Fatalf("bytes=%v estado=%v, se esperaba 8 y 200", l["bytes"], l["estado"])
	}
}

func TestRegistroUnPanicSeVuelve500ErrorYQuedaRegistrado(t *testing.T) {
	var buf bufferSeguro
	m := observabilidad.NuevasMetricas()
	h := enrutadorMedido(observabilidad.NuevoLogger(&buf, "json", slog.LevelInfo), m, func(r chi.Router) {
		r.Get("/boom/{id}", func(http.ResponseWriter, *http.Request) { panic("explota") })
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom/77", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("el Recoverer debe responder 500, fue %d", rec.Code)
	}
	l := buf.lineasConMsg(t, "peticion")
	if len(l) != 1 || l[0]["estado"] != float64(500) || l[0]["level"] != "ERROR" || l[0]["ruta"] != "/boom/{id}" {
		t.Fatalf("el panic debe quedar como una linea ERROR 500 con su patron: %v", l)
	}
}

func TestRegistroRutaInexistenteUsaUnaEtiquetaFijaNoLaRutaCrudaDelAtacante(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	// CORRECCION al congelado inicial (ver VERIFICACION_PASO4.md §1): la version original
	// esperaba "sin_ruta" tambien para una ruta basura bajo /api/tareas, pero ahi el
	// middleware de autenticacion responde 401 ANTES de que el subenrutador resuelva
	// la ruta, y el patron que existe en ese momento es el comodin del grupo
	// "/api/tareas/*": acotado (uno por grupo montado), no la ruta cruda.
	esperadas := map[string]string{
		"/wp-admin/12345":             "sin_ruta",
		"/.env":                       "sin_ruta",
		"/api/tareas/1/secreto/98765": "/api/tareas/*",
	}
	for r := range esperadas {
		e.peticion(http.MethodGet, r, "", "", nil)
	}
	lineas := e.log.lineasConMsg(t, "peticion")
	if len(lineas) != len(esperadas) {
		t.Fatalf("se esperaban %d lineas, hay %d", len(esperadas), len(lineas))
	}
	for _, l := range lineas {
		if l["ruta"] != "sin_ruta" && l["ruta"] != "/api/tareas/*" {
			t.Errorf("etiqueta no acotada para una ruta basura: %v", l["ruta"])
		}
	}
	vistas := map[string]int{}
	for _, l := range lineas {
		vistas[l["ruta"].(string)]++
	}
	if vistas["sin_ruta"] != 2 || vistas["/api/tareas/*"] != 1 {
		t.Errorf("distribucion de etiquetas inesperada: %v", vistas)
	}
	// Si cada ruta basura creara una serie nueva, cualquiera podria llenar la memoria del servidor de metricas.
	texto := e.metricasTexto()
	for _, basura := range []string{"wp-admin", ".env", "12345", "98765"} {
		if strings.Contains(texto, basura) {
			t.Errorf("la ruta basura %q se colo en las metricas", basura)
		}
	}
	if !strings.Contains(texto, `ruta="sin_ruta"`) {
		t.Errorf("deben contarse bajo ruta=\"sin_ruta\":\n%s", texto)
	}
}

func TestRegistroLasRutasDeInfraestructuraSoloSalenEnDebug(t *testing.T) {
	// /salud lo sondea el cliente cada 10 s y el orquestador cada pocos segundos:
	// en INFO taparian el log real. Con 200 van a DEBUG; si fallan (503) sube el nivel.
	var info, debug bufferSeguro
	for _, c := range []struct {
		buf *bufferSeguro
		niv slog.Level
	}{{&info, slog.LevelInfo}, {&debug, slog.LevelDebug}} {
		e := nuevoEntornoObs(t, func(d *Dependencias) {
			d.Log = observabilidad.NuevoLogger(c.buf, "json", c.niv)
			d.Sondas = map[string]func(context.Context) error{"bd": sondaOK}
		})
		_ = e
		rec := httptest.NewRecorder()
		e.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/salud", nil))
		e.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/salud/vivo", nil))
		e.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	}
	for _, l := range info.lineasConMsg(t, "peticion") {
		t.Errorf("con nivel INFO no debe salir el ruido de infraestructura: %v", l)
	}
	n := 0
	for _, l := range debug.lineasConMsg(t, "peticion") {
		if l["level"] != "DEBUG" {
			t.Errorf("las rutas de infraestructura con 200 van en DEBUG: %v", l)
		}
		n++
	}
	if n != 3 {
		t.Errorf("con DEBUG deben salir las 3 lineas de infraestructura, salieron %d", n)
	}
}

func TestRegistroElGaugeDePeticionesEnVueloSubeYBaja(t *testing.T) {
	var buf bufferSeguro
	m := observabilidad.NuevasMetricas()
	dentro, soltar, terminada := make(chan struct{}), make(chan struct{}), make(chan struct{})
	h := enrutadorMedido(observabilidad.NuevoLogger(&buf, "json", slog.LevelInfo), m, func(r chi.Router) {
		r.Get("/lenta", func(w http.ResponseWriter, _ *http.Request) { close(dentro); <-soltar })
	})
	go func() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/lenta", nil))
		close(terminada)
	}()
	<-dentro
	rec := httptest.NewRecorder()
	m.Manejador().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec.Body.String(), "http_en_vuelo 1") {
		t.Errorf("con una peticion abierta el gauge vale 1:\n%s", rec.Body.String())
	}
	close(soltar)
	<-terminada
	rec = httptest.NewRecorder()
	m.Manejador().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec.Body.String(), "http_en_vuelo 0") {
		t.Errorf("al terminar el gauge vuelve a 0:\n%s", rec.Body.String())
	}
}

// --- X-Request-ID -----------------------------------------------------------

func TestRequestIDSeRespetaSiEsSeguroYSeRegeneraSiNo(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	largo := strings.Repeat("a", 200)
	casos := []struct {
		enviado string
		respeta bool
	}{
		{"prueba-de-clase-123", true},
		{"550e8400-e29b-41d4-a716-446655440000", true},
		{"abc_DEF.123-xyz", true},
		{largo, false},                 // mas de 128 caracteres: un cliente podria inflar el log
		{"con espacios y\ttab", false}, // caracteres de control/espacios
		{"inyeccion\"},{\"level\":\"ERROR", false},
		{"emoji-😀", false},
	}
	for _, c := range casos {
		rec := e.peticion(http.MethodGet, "/salud/vivo", "", "", map[string]string{"X-Request-ID": c.enviado})
		recibido := rec.Header().Get("X-Request-ID")
		if c.respeta && recibido != c.enviado {
			t.Errorf("%q debia respetarse, volvio %q", c.enviado, recibido)
		}
		if !c.respeta && (recibido == c.enviado || len(recibido) != 32) {
			t.Errorf("%q no es un id seguro: debia generarse uno nuevo de 32 hex y volvio %q", c.enviado, recibido)
		}
	}
}

// --- Datos sensibles --------------------------------------------------------

func TestElLogNuncaContieneSecretos(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	// Un recorrido completo que toca todo lo delicado: registro, login bueno y malo, token en cabecera,
	// 429 por demasiados intentos y una busqueda con texto personal en la URL.
	e.peticion(http.MethodPost, "/api/auth/registro", `{"nombre":"Bob","correo":"bob.secreto@ung.mx","contrasena":"Contra-Secreta-77"}`, "", nil)
	e.login("ana@ung.mx", claveAna, "")
	for i := 0; i < maxIntentosTest+2; i++ {
		e.login("ana@ung.mx", "intento-erroneo-"+string(rune('a'+i)), "10.9.9.9")
	}
	e.login("fantasma.privado@ung.mx", "otra-clave-mala-9", "")
	e.conToken(http.MethodGet, "/api/tareas?q=dato-personal-privado", nil)
	e.conToken(http.MethodGet, "/api/auth/yo", nil)

	salida := e.log.String()
	// Una prueba de "no aparece X" es vacia si el log esta vacio: se exige que SI haya registro de cada peticion.
	if n := len(e.log.lineasConMsg(t, "peticion")); n < 10 {
		t.Fatalf("el recorrido hizo 12 peticiones y solo hay %d lineas 'peticion': la prueba no demostraria nada", n)
	}
	prohibidos := []string{
		claveAna, "Contra-Secreta-77", "intento-erroneo-", "otra-clave-mala-9",
		e.tokenAna, "Bearer ", "bob.secreto@ung.mx", "ana@ung.mx", "fantasma.privado@ung.mx",
		"dato-personal-privado",
	}
	for _, p := range prohibidos {
		if strings.Contains(salida, p) {
			t.Errorf("el log contiene %q:\n%s", p, salida)
		}
	}
	for _, patron := range []string{`\$2[aby]\$`, `Bearer [A-Za-z0-9_-]{20,}`, `eyJ[A-Za-z0-9_-]{10,}\.`, `(?i)contrasena"\s*:\s*"[^\[]`} {
		if regexp.MustCompile(patron).MatchString(salida) {
			t.Errorf("el patron sensible %s aparece en el log", patron)
		}
	}
}

// --- /metrics ---------------------------------------------------------------

func TestMetricasExponeLasCuatroSenalesYControlaLaCardinalidad(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	e.conToken(http.MethodGet, "/api/tareas/42", nil)
	e.conToken(http.MethodGet, "/api/tareas/99999", nil)
	e.conToken(http.MethodGet, "/api/tareas?limite=1", nil)
	e.peticion(http.MethodGet, "/ruta/que/no/existe/31337", "", "", nil)

	rec := e.peticion(http.MethodGet, "/metrics", "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics en desarrollo y sin token debe ser 200, fue %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	texto := rec.Body.String()
	for _, familia := range []string{"http_peticiones_total", "http_duracion_segundos_bucket", "http_en_vuelo", "go_goroutines"} {
		if !strings.Contains(texto, familia) {
			t.Errorf("falta la familia %s (senal dorada)", familia)
		}
	}
	if !strings.Contains(texto, `http_peticiones_total{codigo="404",metodo="GET",ruta="/api/tareas/{id}"} 2`) {
		t.Errorf("las dos consultas por id deben sumar en UNA serie con el patron:\n%s", texto)
	}
	// Cardinalidad: ninguna etiqueta con un id concreto.
	if sospechoso := regexp.MustCompile(`ruta="/api/tareas/[0-9]`).FindString(texto); sospechoso != "" {
		t.Errorf("hay una etiqueta con id concreto: %s", sospechoso)
	}
	for _, id := range []string{"42", "99999", "31337"} {
		if regexp.MustCompile(`ruta="[^"]*` + id).MatchString(texto) {
			t.Errorf("el id %s aparece dentro de una etiqueta ruta", id)
		}
	}
}

func TestMetricasCuentaErrores5xxConSuPropioContador(t *testing.T) {
	m := observabilidad.NuevasMetricas()
	var buf bufferSeguro
	h := enrutadorMedido(observabilidad.NuevoLogger(&buf, "json", slog.LevelInfo), m, func(r chi.Router) {
		r.Get("/fallo/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) })
		r.Get("/mal/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(400) })
	})
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/fallo/1", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/fallo/2", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/mal/3", nil))
	rec := httptest.NewRecorder()
	m.Manejador().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(rec.Body.String(), `http_errores_5xx_total{metodo="GET",ruta="/fallo/{id}"} 2`) {
		t.Errorf("faltan los 2 errores 5xx por patron:\n%s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `http_errores_5xx_total{metodo="GET",ruta="/mal/{id}"}`) {
		t.Errorf("un 400 no es error del servidor")
	}
}

func TestMetricasNoEsPublicoEnNingunEntornoSalvoDesarrollo(t *testing.T) {
	casos := []struct {
		nombre, entorno, token, cabecera string
		esperado                         int
	}{
		{"desarrollo sin token: abierto", "desarrollo", "", "", 200},
		{"desarrollo con token y sin cabecera: pide credenciales", "desarrollo", "s3creto", "", 401},
		{"produccion sin token: no se expone (404, no 403)", "produccion", "", "", 404},
		{"produccion sin token aunque mande una cabecera: 404", "produccion", "", "Bearer cualquiera", 404},
		{"entorno vacio sin token: se trata como produccion", "", "", "", 404},
		{"entorno desconocido sin token: 404", "staging", "", "", 404},
		{"produccion con token y sin cabecera: 401", "produccion", "s3creto", "", 401},
		{"produccion con token incorrecto: 401", "produccion", "s3creto", "Bearer otro", 401},
		{"produccion con token de otro esquema: 401", "produccion", "s3creto", "Basic s3creto", 401},
		{"produccion con token correcto: 200", "produccion", "s3creto", "Bearer s3creto", 200},
		{"desarrollo con token correcto: 200", "desarrollo", "s3creto", "Bearer s3creto", 200},
		{"token correcto pero con un caracter de mas: 401", "produccion", "s3creto", "Bearer s3creto2", 401},
	}
	for _, c := range casos {
		e := nuevoEntornoObs(t, func(d *Dependencias) { d.Entorno, d.MetricsToken = c.entorno, c.token })
		cab := map[string]string{}
		if c.cabecera != "" {
			cab["Authorization"] = c.cabecera
		}
		rec := e.peticion(http.MethodGet, "/metrics", "", "", cab)
		if rec.Code != c.esperado {
			t.Errorf("%s: esperado %d, obtenido %d", c.nombre, c.esperado, rec.Code)
		}
		switch rec.Code {
		case 404:
			if !strings.Contains(rec.Body.String(), "no_encontrado") {
				t.Errorf("%s: el 404 debe ser indistinguible de una ruta inexistente: %s", c.nombre, rec.Body.String())
			}
		case 401:
			if rec.Header().Get("WWW-Authenticate") == "" {
				t.Errorf("%s: un 401 debe llevar WWW-Authenticate", c.nombre)
			}
			if strings.Contains(rec.Body.String(), "http_") {
				t.Errorf("%s: el 401 no debe filtrar metricas", c.nombre)
			}
		case 200:
			if !strings.Contains(rec.Body.String(), "go_goroutines") {
				t.Errorf("%s: el 200 debe traer las metricas", c.nombre)
			}
		}
	}
}

func TestMetricasElTokenNoSeEscribeEnElLog(t *testing.T) {
	e := nuevoEntornoObs(t, func(d *Dependencias) { d.Entorno, d.MetricsToken = "produccion", "token-de-metricas-muy-secreto" })
	e.peticion(http.MethodGet, "/metrics", "", "", map[string]string{"Authorization": "Bearer token-de-metricas-muy-secreto"})
	e.peticion(http.MethodGet, "/metrics", "", "", map[string]string{"Authorization": "Bearer equivocado"})
	if n := len(e.log.lineasConMsg(t, "peticion")); n != 2 {
		t.Fatalf("debian registrarse las 2 peticiones a /metrics (hay %d)", n)
	}
	if strings.Contains(e.log.String(), "token-de-metricas-muy-secreto") || strings.Contains(e.log.String(), "equivocado") {
		t.Errorf("la cabecera Authorization no debe llegar al log:\n%s", e.log.String())
	}
}
