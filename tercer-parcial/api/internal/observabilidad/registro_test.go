package observabilidad

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestEnmascararCorreo(t *testing.T) {
	casos := []struct{ entrada, esperado string }{
		{"ana@ung.mx", "a***a@ung.mx"},
		{"alberto.lopez@ung.mx", "a***z@ung.mx"},
		{"ab@ung.mx", "a***@ung.mx"}, // parte local de 2 letras: no se muestra la ultima (seria casi todo el correo)
		{"a@ung.mx", "a***@ung.mx"},
		{"ÁNA@UNG.mx", "Á***A@UNG.mx"}, // por letras (runas), no por bytes: no se parte una "Á" a la mitad
		{"x@y@ung.mx", "x***y@ung.mx"}, // la arroba que cuenta es la ULTIMA (RFC: la parte local puede llevar arrobas entre comillas)
		{"sin-arroba", "***"},
		{"@ung.mx", "***"},
		{"ana@", "***"},
		{"", ""},
	}
	for _, c := range casos {
		if obtenido := EnmascararCorreo(c.entrada); obtenido != c.esperado {
			t.Errorf("EnmascararCorreo(%q) = %q, se esperaba %q", c.entrada, obtenido, c.esperado)
		}
	}
}

// lineasJSON ejecuta registrar con un logger JSON + redactor y devuelve la salida cruda.
func conRedactor(t *testing.T, registrar func(l *slog.Logger)) string {
	t.Helper()
	var buf bytes.Buffer
	registrar(slog.New(NuevoHandlerRedactor(slog.NewJSONHandler(&buf, nil))))
	return buf.String()
}

func TestRedactorOcultaAtributosSensiblesPorNombre(t *testing.T) {
	llaves := []string{"contrasena", "Contrasena", "CONTRASENA_NUEVA", "password", "token", "access_token",
		"authorization", "Authorization", "hash_contrasena", "secreto", "jwt_secreto", "cookie", "api_key", "clave"}
	for _, llave := range llaves {
		salida := conRedactor(t, func(l *slog.Logger) { l.Info("evento", llave, "valor-super-secreto-123") })
		if strings.Contains(salida, "valor-super-secreto-123") {
			t.Errorf("el atributo %q se filtro al log: %s", llave, salida)
		}
		if !strings.Contains(salida, "[REDACTADO]") {
			t.Errorf("el atributo %q debe quedar como [REDACTADO]: %s", llave, salida)
		}
	}
}

func TestRedactorRespetaLoQueNoEsSensible(t *testing.T) {
	salida := conRedactor(t, func(l *slog.Logger) {
		l.Info("peticion", "request_id", "prueba-de-clase-123", "ruta", "/api/tareas/{id}", "estado", 404, "usuario_id", 7)
	})
	var linea map[string]any
	if err := json.Unmarshal([]byte(salida), &linea); err != nil {
		t.Fatalf("la salida no es JSON: %v (%s)", err, salida)
	}
	if linea["request_id"] != "prueba-de-clase-123" || linea["ruta"] != "/api/tareas/{id}" || linea["estado"] != float64(404) || linea["usuario_id"] != float64(7) {
		t.Fatalf("el redactor altero atributos inocentes: %s", salida)
	}
}

func TestRedactorEnmascaraCorreosEnAtributosYEnTexto(t *testing.T) {
	salida := conRedactor(t, func(l *slog.Logger) {
		l.Warn("login fallido", "correo", "ana@ung.mx", "email", "bob@ung.mx")
		l.Error("fallo en la base", "error", errors.New(`duplicate key (correo)=(carla@ung.mx) ya existe`))
	})
	for _, completo := range []string{"ana@ung.mx", "bob@ung.mx", "carla@ung.mx"} {
		if strings.Contains(salida, completo) {
			t.Errorf("el correo completo %s aparece en el log: %s", completo, salida)
		}
	}
	for _, enmascarado := range []string{"a***a@ung.mx", "b***b@ung.mx", "c***a@ung.mx"} {
		if !strings.Contains(salida, enmascarado) {
			t.Errorf("falta el correo enmascarado %s: %s", enmascarado, salida)
		}
	}
}

func TestRedactorLimpiaSecretosDentroDeTextoLibre(t *testing.T) {
	hash := "$2a$10$" + strings.Repeat("abcdefghij", 5) + "XYZ" // 7 + 53 caracteres
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.firmaDeEjemploAAAAAAAAAAAAAAAAAAAAAAAAA"
	salida := conRedactor(t, func(l *slog.Logger) {
		l.Error("no se pudo", "detalle", "fila con hash "+hash+" y la cabecera Bearer "+jwt, "error", errors.New("token "+jwt+" rechazado"))
		l.Info("mensaje con Bearer abcdefghijklmnopqrstuvwxyz0123456789")
	})
	for _, prohibido := range []string{hash, "abcdefghijXYZ", jwt, "eyJhbGci", "abcdefghijklmnopqrstuvwxyz0123456789"} {
		if strings.Contains(salida, prohibido) {
			t.Errorf("secreto %q sigue en el log: %s", prohibido, salida)
		}
	}
}

func TestRedactorAlcanzaGruposYAtributosPersistentes(t *testing.T) {
	var buf bytes.Buffer
	base := slog.New(NuevoHandlerRedactor(slog.NewJSONHandler(&buf, nil)))
	// With(...) fija atributos para TODAS las lineas siguientes: tambien deben redactarse.
	base.With("password", "persistente-123").WithGroup("peticion").Info("hola",
		slog.Group("cuerpo", slog.String("contrasena", "anidada-456"), slog.String("nombre", "Ana")))
	salida := buf.String()
	if strings.Contains(salida, "persistente-123") || strings.Contains(salida, "anidada-456") {
		t.Fatalf("la redaccion no llego a With/grupos: %s", salida)
	}
	if !strings.Contains(salida, `"nombre":"Ana"`) {
		t.Fatalf("el atributo inocente dentro del grupo debe conservarse: %s", salida)
	}
}

func TestContextoAgregaRequestIDALasLineasDeLaPeticion(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(NuevoHandlerContexto(slog.NewJSONHandler(&buf, nil)))

	ctx := ConRequestID(context.Background(), "abc-123")
	if RequestIDDesde(ctx) != "abc-123" {
		t.Fatalf("RequestIDDesde no devuelve lo guardado: %q", RequestIDDesde(ctx))
	}
	log.WarnContext(ctx, "con contexto")
	log.Warn("sin contexto") // sin ctx no hay de donde sacarlo
	lineas := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lineas) != 2 {
		t.Fatalf("se esperaban 2 lineas, hay %d: %s", len(lineas), buf.String())
	}
	if !strings.Contains(lineas[0], `"request_id":"abc-123"`) {
		t.Errorf("la linea con contexto debe llevar request_id: %s", lineas[0])
	}
	if strings.Contains(lineas[1], "request_id") {
		t.Errorf("la linea sin contexto no debe inventar request_id: %s", lineas[1])
	}
	if RequestIDDesde(context.Background()) != "" {
		t.Error("un contexto virgen no tiene request_id")
	}
}

func TestNuevoLoggerJSONFiltraPorNivelYRedacta(t *testing.T) {
	var buf bytes.Buffer
	log := NuevoLogger(&buf, "json", slog.LevelWarn)
	log.Info("esto no debe salir")
	log.WarnContext(ConRequestID(context.Background(), "r-1"), "esto si", "contrasena", "hunter2", "correo", "ana@ung.mx")

	lineas := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lineas) != 1 {
		t.Fatalf("con nivel WARN solo debia salir 1 linea, salieron %d: %s", len(lineas), buf.String())
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(lineas[0]), &m); err != nil {
		t.Fatalf("la linea no es JSON valido: %v (%s)", err, lineas[0])
	}
	if m["level"] != "WARN" || m["msg"] != "esto si" || m["request_id"] != "r-1" {
		t.Errorf("campos inesperados: %v", m)
	}
	if strings.Contains(lineas[0], "hunter2") || strings.Contains(lineas[0], "ana@ung.mx") {
		t.Errorf("NuevoLogger debe incluir la redaccion: %s", lineas[0])
	}
}

func TestNuevoLoggerTextoEsLegibleYTambienRedacta(t *testing.T) {
	var buf bytes.Buffer
	log := NuevoLogger(&buf, "texto", slog.LevelDebug)
	log.Debug("hola", "token", "t0k3n-secreto")
	salida := buf.String()
	if !strings.Contains(salida, "level=DEBUG") || !strings.Contains(salida, "msg=hola") {
		t.Errorf("el formato texto debe ser key=value: %s", salida)
	}
	if json.Valid([]byte(strings.TrimSpace(salida))) {
		t.Errorf("el formato texto no debe ser JSON: %s", salida)
	}
	if strings.Contains(salida, "t0k3n-secreto") {
		t.Errorf("el formato texto tambien debe redactar: %s", salida)
	}
}
