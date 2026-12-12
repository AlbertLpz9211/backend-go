package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador"
)

const ipA = "10.0.0.1"

func TestLoginLosPrimeros5FallosSon401YElSextoEs429ConRetryAfter(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 1; i <= 5; i++ {
		rec := e.login("ana@ung.mx", "mala-"+strconv.Itoa(i), ipA)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("intento %d: esperado 401, fue %d", i, rec.Code)
		}
		if rec.Header().Get("Retry-After") != "" {
			t.Fatalf("intento %d: un 401 no lleva Retry-After", i)
		}
	}
	rec := e.login("ana@ung.mx", "mala-6", ipA)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("el SEXTO intento debe ser 429, fue %d", rec.Code)
	}
	ra := rec.Header().Get("Retry-After")
	segundos, err := strconv.Atoi(ra)
	if err != nil {
		t.Fatalf("Retry-After debe ser un entero de segundos (RFC 9110), es %q", ra)
	}
	if segundos != 600 {
		t.Errorf("Retry-After = %d: la ventana de 10 min se abrio con el primer fallo y no ha pasado tiempo; se esperaba 600", segundos)
	}
	verificarErrorSobre(t, rec, http.StatusTooManyRequests, "demasiados_intentos", false)
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("el 429 tambien lleva X-Request-ID")
	}
	// Y sigue bloqueado.
	if rec := e.login("ana@ung.mx", "mala-7", ipA); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("el septimo tambien debe ser 429, fue %d", rec.Code)
	}
}

func TestLoginBloqueadoNoDejaPasarNiConLaContrasenaCorrecta(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 5; i++ {
		e.login("ana@ung.mx", "mala", ipA)
	}
	// Si la clave correcta entrara, el limite no frenaria nada: el atacante seguiria probando y la acertaria.
	if rec := e.login("ana@ung.mx", claveAna, ipA); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("bloqueado es bloqueado, aunque la clave sea correcta: fue %d", rec.Code)
	}
}

func TestLoginRetryAfterDescuentaElTiempoQuePasa(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 5; i++ {
		e.login("ana@ung.mx", "mala", ipA)
	}
	e.reloj.Avanzar(100*time.Second + 500*time.Millisecond)
	rec := e.login("ana@ung.mx", "mala", ipA)
	if rec.Code != 429 {
		t.Fatalf("fue %d", rec.Code)
	}
	// Quedan 499.5 s: se redondea HACIA ARRIBA (500). Redondear hacia abajo haria
	// que el cliente reintentara medio segundo antes de tiempo y recibiera otro 429.
	if ra := rec.Header().Get("Retry-After"); ra != "500" {
		t.Errorf("Retry-After = %q, se esperaba 500", ra)
	}
}

func TestLoginLaVentanaSeCierraYSePuedeReintentar(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 6; i++ {
		e.login("ana@ung.mx", "mala", ipA)
	}
	e.reloj.Avanzar(ventanaLogin)
	if rec := e.login("ana@ung.mx", claveAna, ipA); rec.Code != http.StatusOK {
		t.Fatalf("vencida la ventana el login correcto debe pasar: %d", rec.Code)
	}
}

func TestLoginExitosoLimpiaElContadorDeEseCorreo(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 4; i++ {
		e.login("ana@ung.mx", "mala", ipA)
	}
	if rec := e.login("ana@ung.mx", claveAna, ipA); rec.Code != http.StatusOK {
		t.Fatalf("el quinto intento, correcto, debe entrar: %d", rec.Code)
	}
	// Si el contador no se hubiera limpiado, estos 4 sumarian 8 y habria 429 desde el segundo.
	for i := 0; i < 5; i++ {
		if rec := e.login("ana@ung.mx", "mala", ipA); rec.Code != http.StatusUnauthorized {
			t.Fatalf("tras un login exitoso se parte de cero; intento %d dio %d", i+1, rec.Code)
		}
	}
}

func TestLoginElLimiteEsPorCorreoYPorIP(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 5; i++ {
		e.login("ana@ung.mx", "mala", ipA)
	}
	if rec := e.login("ana@ung.mx", "mala", ipA); rec.Code != 429 {
		t.Fatalf("precondicion: ana desde ipA esta bloqueada: %d", rec.Code)
	}
	if rec := e.login("otra@ung.mx", "mala", ipA); rec.Code != 401 {
		t.Errorf("OTRO correo desde la misma IP no esta bloqueado: %d", rec.Code)
	}
	if rec := e.login("ana@ung.mx", claveAna, "10.0.0.2"); rec.Code != 200 {
		t.Errorf("el MISMO correo desde OTRA IP no esta bloqueado (la victima legitima no queda fuera): %d", rec.Code)
	}
}

func TestLoginElCorreoSeNormalizaAntesDeContar(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	variantes := []string{"ana@ung.mx", "ANA@ung.mx", " Ana@UNG.mx ", "ana@ung.mx", "ANA@UNG.MX"}
	for _, v := range variantes {
		e.login(v, "mala", ipA)
	}
	if rec := e.login("aNa@ung.mx", "mala", ipA); rec.Code != 429 {
		t.Fatalf("mayusculas y espacios no deben evadir el limite: %d", rec.Code)
	}
}

func TestLoginTambienCuentanLosCorreosQueNoExisten(t *testing.T) {
	// Si solo se contaran los correos reales, el 429 delataria que cuentas existen (enumeracion).
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 5; i++ {
		if rec := e.login("nadie@ung.mx", "mala", ipA); rec.Code != 401 {
			t.Fatalf("intento %d: %d", i+1, rec.Code)
		}
	}
	if rec := e.login("nadie@ung.mx", "mala", ipA); rec.Code != 429 {
		t.Fatalf("un correo inexistente se bloquea igual: %d", rec.Code)
	}
}

func TestLoginUnJSONRotoNoSumaIntentos(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 8; i++ {
		if rec := e.peticion(http.MethodPost, "/api/auth/login", `{"correo":`, ipA, nil); rec.Code != 400 {
			t.Fatalf("JSON roto: esperado 400, fue %d", rec.Code)
		}
	}
	if rec := e.login("ana@ung.mx", claveAna, ipA); rec.Code != 200 {
		t.Fatalf("un 400 no es un intento de adivinar claves: %d", rec.Code)
	}
}

func TestLoginRespetaLosLimitesConfigurados(t *testing.T) {
	e := nuevoEntornoObs(t, func(d *Dependencias) { d.LoginIntentosMax, d.LoginVentana = 2, 30*time.Second })
	e.login("ana@ung.mx", "mala", ipA)
	e.login("ana@ung.mx", "mala", ipA)
	rec := e.login("ana@ung.mx", "mala", ipA)
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "30" {
		t.Fatalf("con max=2 y ventana=30s el tercero es 429 con Retry-After 30: %d %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestLoginElBloqueoSeRegistraSinCorreoCompletoYConElMismoRequestID(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	for i := 0; i < 5; i++ {
		e.login("ana@ung.mx", "mala", ipA)
	}
	e.peticion(http.MethodPost, "/api/auth/login", `{"correo":"ana@ung.mx","contrasena":"mala"}`, ipA, map[string]string{"X-Request-ID": "traza-bloqueo-1"})

	var bloqueo, acceso map[string]any
	for _, l := range e.log.lineas(t) {
		if l["request_id"] != "traza-bloqueo-1" {
			continue
		}
		if l["msg"] == "peticion" {
			acceso = l
		} else if strings.Contains(l["msg"].(string), "bloquead") {
			bloqueo = l
		}
	}
	if bloqueo == nil || acceso == nil {
		t.Fatalf("la peticion bloqueada debe dejar la linea del bloqueo Y la de acceso con el MISMO request_id:\n%s", e.log.String())
	}
	if bloqueo["level"] != "WARN" || bloqueo["correo"] != "a***a@ung.mx" || bloqueo["ip"] != ipA {
		t.Errorf("el bloqueo debe ser WARN con correo enmascarado e ip: %v", bloqueo)
	}
	if _, ok := bloqueo["reintentar_en_s"]; !ok {
		t.Errorf("falta reintentar_en_s: %v", bloqueo)
	}
	if acceso["estado"] != float64(429) {
		t.Errorf("la linea de acceso debe decir 429: %v", acceso)
	}
}

// limitadorRoto es un doble del PUERTO que siempre falla (como un Redis caido sin respaldo).
type limitadorRoto struct{}

func (limitadorRoto) Fallos(context.Context, string) (int, time.Duration, error) {
	return 0, 0, errors.New("limitador no disponible")
}
func (limitadorRoto) RegistrarFallo(context.Context, string, time.Duration) error {
	return errors.New("limitador no disponible")
}
func (limitadorRoto) Limpiar(context.Context, string) error {
	return errors.New("limitador no disponible")
}

func TestLoginSiElLimitadorFallaElLoginSigueFuncionandoYSeAvisa(t *testing.T) {
	e := nuevoEntornoObs(t, func(d *Dependencias) { d.Limitador = limitadorRoto{} })
	if rec := e.login("ana@ung.mx", claveAna, ipA); rec.Code != 200 {
		t.Fatalf("un contador roto no debe impedir entrar a los usuarios legitimos: %d", rec.Code)
	}
	if rec := e.login("ana@ung.mx", "mala", ipA); rec.Code != 401 {
		t.Fatalf("y una clave mala sigue siendo 401: %d", rec.Code)
	}
	avisos := 0
	for _, l := range e.log.lineas(t) {
		if l["level"] == "WARN" && strings.Contains(strings.ToLower(l["msg"].(string)), "limit") {
			avisos++
		}
	}
	if avisos == 0 {
		t.Errorf("el fallo del limitador debe quedar en el log:\n%s", e.log.String())
	}
}

func TestLoginSinLimitadorConfiguradoUsaUnoEnMemoria(t *testing.T) {
	e := nuevoEntornoObs(t, func(d *Dependencias) { d.Limitador, d.LoginIntentosMax, d.LoginVentana = nil, 0, 0 })
	for i := 0; i < 5; i++ {
		e.login("ana@ung.mx", "mala", ipA)
	}
	if rec := e.login("ana@ung.mx", "mala", ipA); rec.Code != 429 {
		t.Fatalf("por omision (5 intentos, 15 min) el sexto es 429: %d", rec.Code)
	}
}

func TestLoginElLimitadorEnMemoriaCumpleElPuerto(t *testing.T) {
	// El enrutador acepta cualquier implementacion del puerto; esta prueba compila solo si Memoria lo cumple.
	var _ interface {
		Fallos(context.Context, string) (int, time.Duration, error)
	} = limitador.NuevoMemoria(time.Now)
}

// --- CORS: sin Retry-After expuesto, JavaScript no lo ve ----------------------

func TestRetryAfterEstaExpuestoPorCORSEnLaRespuestaReal429(t *testing.T) {
	e := nuevoEntornoObs(t, nil)
	cab := map[string]string{"Origin": "http://localhost:5173"}
	for i := 0; i < 5; i++ {
		cuerpo := `{"correo":"ana@ung.mx","contrasena":"mala"}`
		e.peticion(http.MethodPost, "/api/auth/login", cuerpo, ipA, cab)
	}
	rec := e.peticion(http.MethodPost, "/api/auth/login", `{"correo":"ana@ung.mx","contrasena":"mala"}`, ipA, cab)
	if rec.Code != 429 {
		t.Fatalf("precondicion: 429, fue %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("el 429 debe llevar Retry-After")
	}
	// Lo que importa al navegador: la lista de cabeceras que JavaScript puede leer.
	expuestas := strings.ToLower(rec.Header().Get("Access-Control-Expose-Headers"))
	for _, nombre := range []string{"retry-after", "x-request-id", "location"} {
		if !strings.Contains(expuestas, nombre) {
			t.Errorf("Access-Control-Expose-Headers = %q: falta %s", expuestas, nombre)
		}
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Errorf("el 429 tambien debe llevar Allow-Origin, si no el navegador ni siquiera entrega la respuesta")
	}
}
