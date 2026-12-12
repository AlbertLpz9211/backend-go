package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"golang.org/x/crypto/bcrypt"
)

// bufferSeguro es un bytes.Buffer protegido: el log se escribe desde las
// gorutinas del servidor y se lee desde la prueba.
type bufferSeguro struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *bufferSeguro) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}
func (b *bufferSeguro) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// lineas devuelve cada linea del log ya decodificada (el log es JSON).
func (b *bufferSeguro) lineas(t *testing.T) []map[string]any {
	t.Helper()
	var salida []map[string]any
	for _, crudo := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		if crudo == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(crudo), &m); err != nil {
			t.Fatalf("linea de log que no es JSON: %v (%s)", err, crudo)
		}
		salida = append(salida, m)
	}
	return salida
}

// lineasConMsg filtra por el campo "msg".
func (b *bufferSeguro) lineasConMsg(t *testing.T, msg string) []map[string]any {
	t.Helper()
	var salida []map[string]any
	for _, l := range b.lineas(t) {
		if l["msg"] == msg {
			salida = append(salida, l)
		}
	}
	return salida
}

// relojPrueba es un reloj que se adelanta a voluntad.
type relojPrueba struct {
	mu    sync.Mutex
	ahora time.Time
}

func (r *relojPrueba) Ahora() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ahora
}
func (r *relojPrueba) Avanzar(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ahora = r.ahora.Add(d)
}

// entornoObs es la API REAL (servicios, JWT y bcrypt reales; solo la base y la
// cache son dobles en memoria) con el registro, las metricas y el limitador del paso 4.
type entornoObs struct {
	router   http.Handler
	log      *bufferSeguro
	metricas *observabilidad.Metricas
	reloj    *relojPrueba
	tokenAna string
}

const (
	claveAna        = "clave-segura-1"
	ventanaLogin    = 10 * time.Minute
	maxIntentosTest = 5
)

// nuevoEntornoObs arma el enrutador con valores de prueba razonables; `ajustar`
// permite cambiar cualquier dependencia antes de construirlo.
func nuevoEntornoObs(t *testing.T, ajustar func(*Dependencias)) *entornoObs {
	t.Helper()
	e := &entornoObs{
		log:      &bufferSeguro{},
		metricas: observabilidad.NuevasMetricas(),
		reloj:    &relojPrueba{ahora: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)},
	}
	log := observabilidad.NuevoLogger(e.log, "json", slog.LevelDebug)

	repoUsuarios := &usuarioRepoHTTP{porCorreo: make(map[string]domain.Usuario), siguiente: 1}
	ahoraJWT := e.reloj.Ahora()
	emisor := nuevoEmisor(secretoHTTP, &ahoraJWT)
	authSvc, err := service.NuevoAuthService(repoUsuarios, auth.NuevoBcrypt(bcrypt.MinCost), emisor)
	if err != nil {
		t.Fatalf("NuevoAuthService: %v", err)
	}
	tareasSvc := service.NuevoTareaService(nuevoRepoFalsoHTTP(), nil, 0, log)

	d := Dependencias{
		Tareas:           tareasSvc,
		Auth:             authSvc,
		CORSOrigenes:     []string{"http://localhost:5173"},
		Log:              log,
		Metricas:         e.metricas,
		Entorno:          "desarrollo",
		Limitador:        limitador.NuevoMemoria(e.reloj.Ahora),
		LoginIntentosMax: maxIntentosTest,
		LoginVentana:     ventanaLogin,
	}
	if ajustar != nil {
		ajustar(&d)
	}
	e.router = NuevoEnrutador(d)

	if _, err := authSvc.Registrar(context.Background(), domain.Registro{Nombre: "Ana", Correo: "ana@ung.mx", Contrasena: claveAna}); err != nil {
		t.Fatalf("registrar a Ana: %v", err)
	}
	sesion, err := authSvc.IniciarSesion(context.Background(), service.EntradaLogin{Correo: "ana@ung.mx", Contrasena: claveAna})
	if err != nil {
		t.Fatalf("login de Ana: %v", err)
	}
	e.tokenAna = sesion.Token
	return e
}

// peticion envia una peticion con IP de origen y cabeceras elegidas.
func (e *entornoObs) peticion(metodo, ruta, cuerpo, ip string, cabeceras map[string]string) *httptest.ResponseRecorder {
	var lector io.Reader
	if cuerpo != "" {
		lector = strings.NewReader(cuerpo)
	}
	req := httptest.NewRequest(metodo, ruta, lector)
	if ip != "" {
		req.RemoteAddr = ip + ":54321"
	}
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range cabeceras {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

// conToken pide una ruta protegida como Ana.
func (e *entornoObs) conToken(metodo, ruta string, cab map[string]string) *httptest.ResponseRecorder {
	if cab == nil {
		cab = map[string]string{}
	}
	cab["Authorization"] = "Bearer " + e.tokenAna
	return e.peticion(metodo, ruta, "", "", cab)
}

// login intenta iniciar sesion desde una IP.
func (e *entornoObs) login(correo, clave, ip string) *httptest.ResponseRecorder {
	cuerpo, _ := json.Marshal(map[string]string{"correo": correo, "contrasena": clave})
	return e.peticion(http.MethodPost, "/api/auth/login", string(cuerpo), ip, nil)
}

// metricasTexto devuelve lo que publica el registro de metricas.
func (e *entornoObs) metricasTexto() string {
	rec := httptest.NewRecorder()
	e.metricas.Manejador().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}
