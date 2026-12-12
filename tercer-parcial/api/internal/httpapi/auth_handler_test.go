package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// claves devuelve los nombres de las claves de un objeto JSON (para comprobar la FORMA exacta del contrato).
func claves(t *testing.T, cuerpo []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(cuerpo, &m); err != nil {
		t.Fatalf("cuerpo no es un objeto JSON: %v (%s)", err, cuerpo)
	}
	return m
}

func exigirClaves(t *testing.T, cuerpo []byte, esperadas ...string) {
	t.Helper()
	m := claves(t, cuerpo)
	if len(m) != len(esperadas) {
		t.Fatalf("se esperaban exactamente las claves %v; cuerpo: %s", esperadas, cuerpo)
	}
	for _, c := range esperadas {
		if _, ok := m[c]; !ok {
			t.Fatalf("falta la clave %q en: %s", c, cuerpo)
		}
	}
}

// --- POST /api/auth/registro ---

func TestRegistro201(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/registro",
		`{"nombre":"Carla Gómez","correo":"Carla@UNG.mx","contrasena":"clave-segura-9"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperado 201, obtenido %d (%s)", rec.Code, rec.Body.String())
	}
	// Contrato: EXACTAMENTE {id, nombre, correo}. Nada de contrasena ni hash.
	exigirClaves(t, rec.Body.Bytes(), "id", "nombre", "correo")
	var u domain.Usuario
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
		t.Fatal(err)
	}
	if u.ID != 3 || u.Nombre != "Carla Gómez" || u.Correo != "carla@ung.mx" {
		t.Fatalf("usuario inesperado: %+v", u)
	}
	if strings.Contains(rec.Body.String(), "clave-segura-9") || strings.Contains(rec.Body.String(), "$2") {
		t.Fatalf("la respuesta no debe contener la contrasena ni su hash: %s", rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("falta X-Request-ID")
	}
}

func TestRegistro409CorreoRepetido(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/registro",
		`{"nombre":"Otra Ana","correo":"ANA@ung.mx","contrasena":"clave-segura-9"}`, nil)
	sobre := verificarErrorSobre(t, rec, http.StatusConflict, "conflicto", false)
	if !strings.Contains(sobre.Error.Mensaje, "correo") {
		t.Fatalf("el mensaje debe decir que el correo ya esta registrado: %q", sobre.Error.Mensaje)
	}
}

func TestRegistro422ValidacionPorCampo(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/registro",
		`{"nombre":"  ","correo":"no-es-correo","contrasena":"corta"}`, nil)
	sobre := verificarErrorSobre(t, rec, http.StatusUnprocessableEntity, "validacion", true)
	esperados := map[string]string{
		"nombre":     "es obligatorio",
		"correo":     "formato de correo no válido",
		"contrasena": "debe tener al menos 8 caracteres",
	}
	if len(sobre.Error.Campos) != 3 {
		t.Fatalf("se esperaban errores en los 3 campos: %v", sobre.Error.Campos)
	}
	for campo, mensaje := range esperados {
		if sobre.Error.Campos[campo] != mensaje {
			t.Errorf("campos[%s] esperado %q, obtenido %q", campo, mensaje, sobre.Error.Campos[campo])
		}
	}
}

func TestRegistro400JSONInvalido(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	for _, cuerpo := range []string{`{"nombre":`, ``, `[]`, `{"nombre":"A","correo":"a@b.mx","contrasena":"clave-segura-9"} basura`} {
		rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/registro", cuerpo, nil)
		verificarErrorSobre(t, rec, http.StatusBadRequest, "json_invalido", false)
	}
}

func TestRegistroNoRequiereToken(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/registro",
		`{"nombre":"Dani","correo":"dani@ung.mx","contrasena":"clave-segura-9"}`, nil)
	if rec.Code == http.StatusUnauthorized {
		t.Fatal("registrarse no puede exigir token: nadie lo tiene todavia")
	}
}

// --- POST /api/auth/login ---

func TestLogin200(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/login",
		`{"correo":"Ana@ung.mx","contrasena":"clave-segura-1"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtenido %d (%s)", rec.Code, rec.Body.String())
	}
	exigirClaves(t, rec.Body.Bytes(), "token", "expira_en", "usuario")

	var cuerpo struct {
		Token    string          `json:"token"`
		ExpiraEn string          `json:"expira_en"`
		Usuario  json.RawMessage `json:"usuario"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cuerpo)

	if partes := strings.Split(cuerpo.Token, "."); len(partes) != 3 {
		t.Fatalf("el token debe ser un JWT de 3 partes: %q", cuerpo.Token)
	}
	expira, err := time.Parse(time.RFC3339, cuerpo.ExpiraEn)
	if err != nil {
		t.Fatalf("expira_en debe ser RFC 3339: %q (%v)", cuerpo.ExpiraEn, err)
	}
	if esperada := e.reloj.Add(time.Hour); !expira.Equal(esperada) {
		t.Fatalf("expira_en esperado %v (ahora + JWT_DURACION), obtenido %v", esperada, expira)
	}
	exigirClaves(t, cuerpo.Usuario, "id", "nombre", "correo")
	var u domain.Usuario
	_ = json.Unmarshal(cuerpo.Usuario, &u)
	if u.ID != e2eAnaID || u.Nombre != "Ana" || u.Correo != "ana@ung.mx" {
		t.Fatalf("usuario inesperado: %+v", u)
	}
}

func TestLoginElTokenEmitidoSirveEnLasRutasProtegidas(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/login", `{"correo":"bob@ung.mx","contrasena":"clave-segura-1"}`, nil)
	var cuerpo struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cuerpo)

	yo := ejecutarPeticion(e.router, http.MethodGet, "/api/auth/yo", "", map[string]string{"Authorization": "Bearer " + cuerpo.Token})
	if yo.Code != http.StatusOK || !strings.Contains(yo.Body.String(), `"bob@ung.mx"`) {
		t.Fatalf("el token del login debe identificar a Bob: %d %s", yo.Code, yo.Body.String())
	}
}

func TestLogin401NoRevelaQueFallo(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	malaContrasena := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/login", `{"correo":"ana@ung.mx","contrasena":"equivocada-123"}`, nil)
	correoInexistente := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/login", `{"correo":"nadie@ung.mx","contrasena":"clave-segura-1"}`, nil)

	a := verificarErrorSobre(t, malaContrasena, http.StatusUnauthorized, "credenciales_invalidas", false)
	b := verificarErrorSobre(t, correoInexistente, http.StatusUnauthorized, "credenciales_invalidas", false)
	if a.Error.Mensaje != b.Error.Mensaje {
		t.Fatalf("el mensaje debe ser IDENTICO en ambos casos: %q vs %q", a.Error.Mensaje, b.Error.Mensaje)
	}
	if a.Error.Mensaje != "correo o contraseña incorrectos" {
		t.Fatalf("mensaje inesperado: %q", a.Error.Mensaje)
	}
	if malaContrasena.Body.String() != correoInexistente.Body.String() {
		t.Fatalf("los cuerpos completos deben ser identicos:\n%s\n%s", malaContrasena.Body.String(), correoInexistente.Body.String())
	}
}

func TestLogin400JSONInvalido(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/login", `{"correo":`, nil)
	verificarErrorSobre(t, rec, http.StatusBadRequest, "json_invalido", false)
}

// --- GET /api/auth/yo ---

func TestYo200(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/auth/yo", "", map[string]string{"Authorization": "Bearer " + e.tokenAna})
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtenido %d (%s)", rec.Code, rec.Body.String())
	}
	exigirClaves(t, rec.Body.Bytes(), "id", "nombre", "correo")
	var u domain.Usuario
	_ = json.Unmarshal(rec.Body.Bytes(), &u)
	if u.ID != e2eAnaID || u.Nombre != "Ana" || u.Correo != "ana@ung.mx" {
		t.Fatalf("usuario inesperado: %+v", u)
	}
}

// cabecerasInvalidas son las formas de "no estoy autenticado" que TODA ruta protegida debe rechazar con 401.
func cabecerasInvalidas(e *entornoHTTP) map[string]map[string]string {
	valido := e.tokenAna
	// Firma alterada: se cambia el PRIMER caracter de la firma. (No el ultimo: en
	// base64url el ultimo caracter de una firma de 32 bytes solo aporta 4 bits
	// utiles, y cambiar los 2 bits sobrantes decodifica a los mismos bytes, asi que
	// ese "cambio" no alteraria nada. Este fallo del test se descubrio al correrlo.)
	partes := strings.Split(valido, ".")
	primero := partes[2][0]
	cambiado := byte('A')
	if primero == 'A' {
		cambiado = 'B'
	}
	firmaAlterada := partes[0] + "." + partes[1] + "." + string(cambiado) + partes[2][1:]

	// Token firmado por OTRO servidor (otro secreto).
	otroServidor := nuevoEntornoHTTPConSecreto("otro-secreto-completamente-distinto-de-mas-de-32-bytes", e.reloj)

	// Token valido pero ya vencido: se emite con un reloj atrasado 2 horas (duracion 1 hora).
	pasado := e.reloj.Add(-2 * time.Hour)
	vencido := nuevoEntornoHTTPConSecreto(secretoHTTP, &pasado)

	return map[string]map[string]string{
		"sin cabecera":             {},
		"Bearer sin token":         {"Authorization": "Bearer"},
		"Bearer con token vacio":   {"Authorization": "Bearer "},
		"esquema Basic":            {"Authorization": "Basic YW5hOmNsYXZl"},
		"token sin esquema":        {"Authorization": valido},
		"token basura":             {"Authorization": "Bearer esto.no.es-un-jwt"},
		"token mal formado":        {"Authorization": "Bearer abc"},
		"firma alterada":           {"Authorization": "Bearer " + firmaAlterada},
		"firmado con otro secreto": {"Authorization": "Bearer " + otroServidor},
		"token expirado":           {"Authorization": "Bearer " + vencido},
	}
}

func TestYo401ConTodasLasFormasDeNoAutenticado(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	for nombre, cabeceras := range cabecerasInvalidas(e) {
		t.Run(nombre, func(t *testing.T) {
			rec := ejecutarPeticion(e.router, http.MethodGet, "/api/auth/yo", "", cabeceras)
			verificarErrorSobre(t, rec, http.StatusUnauthorized, "no_autenticado", false)
			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("un 401 debe llevar WWW-Authenticate: Bearer, obtenido %q", rec.Header().Get("WWW-Authenticate"))
			}
		})
	}
}

func TestYoEsquemaBearerNoDistingueMayusculas(t *testing.T) {
	// RFC 7235: el nombre del esquema de autenticacion no distingue mayusculas.
	e := nuevoEntornoHTTP(t)
	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/auth/yo", "", map[string]string{"Authorization": "bearer " + e.tokenAna})
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200 con 'bearer' en minusculas, obtenido %d", rec.Code)
	}
}

func TestYoTokenValidoDeUsuarioBorradoEs401(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	e.repoUsers.borrar("ana@ung.mx") // la cuenta se elimino pero su token aun no vence

	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/auth/yo", "", map[string]string{"Authorization": "Bearer " + e.tokenAna})
	verificarErrorSobre(t, rec, http.StatusUnauthorized, "no_autenticado", false)
}

func TestYoMetodoNoPermitido(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/auth/yo", "{}", map[string]string{"Authorization": "Bearer " + e.tokenAna})
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("esperado 405, obtenido %d", rec.Code)
	}
}

// nuevoEntornoHTTPConSecreto emite un token de Ana (id 1) con el secreto y reloj indicados.
func nuevoEntornoHTTPConSecreto(secreto string, reloj *time.Time) string {
	emisor := nuevoEmisor(secreto, reloj)
	token, _, _ := emisor.Emitir(e2eAnaID)
	return token
}

// --- middleware de autenticacion (aislado) ---

type validadorFalso struct{ ids map[string]int64 }

func (v validadorFalso) ValidarToken(token string) (int64, error) {
	if id, ok := v.ids[token]; ok {
		return id, nil
	}
	return 0, domain.ErrTokenInvalido
}

func TestMiddlewareAutenticacionPoneElUsuarioEnElContexto(t *testing.T) {
	var vistoEnElHandler int64
	var habia bool
	siguiente := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vistoEnElHandler, habia = UsuarioIDDesdeContexto(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})
	mw := middlewareAutenticacion(validadorFalso{ids: map[string]int64{"tok-42": 42}})(siguiente)

	rec := ejecutarPeticion(mw, http.MethodGet, "/x", "", map[string]string{"Authorization": "Bearer tok-42"})
	if rec.Code != http.StatusNoContent || !habia || vistoEnElHandler != 42 {
		t.Fatalf("el handler debia ejecutarse con el usuario 42 en el contexto: codigo=%d habia=%v id=%d", rec.Code, habia, vistoEnElHandler)
	}
}

func TestMiddlewareAutenticacionBloqueaSinLlamarAlHandler(t *testing.T) {
	llamado := false
	siguiente := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { llamado = true })
	mw := middlewareAutenticacion(validadorFalso{ids: map[string]int64{"bueno": 1}})(siguiente)

	rec := ejecutarPeticion(mw, http.MethodGet, "/x", "", map[string]string{"Authorization": "Bearer malo"})
	if rec.Code != http.StatusUnauthorized || llamado {
		t.Fatalf("un token invalido debe cortar la cadena: codigo=%d handlerLlamado=%v", rec.Code, llamado)
	}
}

func TestMiddlewareIgnoraCabecerasQueIntentanSuplantarAlUsuario(t *testing.T) {
	var visto int64
	siguiente := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		visto, _ = UsuarioIDDesdeContexto(r.Context())
	})
	mw := middlewareAutenticacion(validadorFalso{ids: map[string]int64{"tok-bob": 2}})(siguiente)

	// Bob manda un X-Usuario-ID de otro y un usuario_id en la URL: solo cuenta el TOKEN.
	ejecutarPeticion(mw, http.MethodGet, "/x?usuario_id=1", "", map[string]string{
		"Authorization": "Bearer tok-bob",
		"X-Usuario-ID":  "1",
	})
	if visto != 2 {
		t.Fatalf("el usuario debe salir SOLO del token (2), se obtuvo %d", visto)
	}
}

func TestUsuarioIDDesdeContextoUsaClaveDeTipoPropio(t *testing.T) {
	// Si la clave fuera un string, cualquier otro paquete que use el mismo texto
	// podria pisar o leer el valor. Con un tipo propio, esto es imposible.
	ctx := context.Background()
	for _, texto := range []string{"usuarioID", "usuario_id", "usuario", "id", "UsuarioID"} {
		ctx = context.WithValue(ctx, texto, int64(999)) //nolint:staticcheck // justo lo que se quiere demostrar
	}
	if id, ok := UsuarioIDDesdeContexto(ctx); ok {
		t.Fatalf("un valor puesto con clave string NO debe leerse como usuario (id=%d)", id)
	}
	if id, ok := UsuarioIDDesdeContexto(context.Background()); ok || id != 0 {
		t.Fatalf("contexto vacio: se esperaba (0,false), se obtuvo (%d,%v)", id, ok)
	}
}

func TestPreflightCORSNoPideToken(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	for _, ruta := range []string{"/api/tareas", "/api/tareas/resumen", "/api/auth/yo"} {
		rec := ejecutarPeticion(e.router, http.MethodOptions, ruta, "", map[string]string{
			"Origin":                         "http://localhost:5173",
			"Access-Control-Request-Method":  http.MethodGet,
			"Access-Control-Request-Headers": "Authorization",
		})
		if rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
			t.Errorf("preflight de %s debe responder 200/204 sin token, obtuvo %d", ruta, rec.Code)
		}
		if !strings.Contains(strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers")), "authorization") {
			t.Errorf("preflight de %s debe permitir la cabecera Authorization: %q", ruta, rec.Header().Get("Access-Control-Allow-Headers"))
		}
	}
}
