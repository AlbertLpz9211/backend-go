package domain

import (
	"errors"
	"strings"
	"testing"
)

// registroValido devuelve un registro correcto que cada prueba modifica en UN solo campo.
func registroValido() Registro {
	return Registro{Nombre: "Ana Pérez", Correo: "ana@ung.mx", Contrasena: "clave-segura-1"}
}

// camposDe extrae el mapa campo -> regla de un error de validacion.
func camposDe(t *testing.T, err error) map[string]string {
	t.Helper()
	var errs ErroresValidacion
	if !errors.As(err, &errs) {
		t.Fatalf("se esperaba ErroresValidacion, se obtuvo %T (%v)", err, err)
	}
	return errs.MapaCampos()
}

func TestRegistroValidoNoDaError(t *testing.T) {
	if err := registroValido().Validar(); err != nil {
		t.Fatalf("un registro correcto no debe dar error, se obtuvo %v", err)
	}
}

func TestRegistroValidarCampoPorCampo(t *testing.T) {
	casos := []struct {
		nombre  string
		cambiar func(r *Registro)
		campo   string
		mensaje string
	}{
		{"nombre vacio", func(r *Registro) { r.Nombre = "" }, "nombre", "es obligatorio"},
		{"nombre solo espacios", func(r *Registro) { r.Nombre = "   " }, "nombre", "es obligatorio"},
		{"nombre demasiado largo", func(r *Registro) { r.Nombre = strings.Repeat("a", 101) }, "nombre", "no puede superar los 100 caracteres"},
		{"correo vacio", func(r *Registro) { r.Correo = "" }, "correo", "es obligatorio"},
		{"correo sin arroba", func(r *Registro) { r.Correo = "ana.ung.mx" }, "correo", "formato de correo no válido"},
		{"correo sin dominio", func(r *Registro) { r.Correo = "ana@" }, "correo", "formato de correo no válido"},
		{"correo sin punto en el dominio", func(r *Registro) { r.Correo = "ana@ung" }, "correo", "formato de correo no válido"},
		{"correo con espacios", func(r *Registro) { r.Correo = "a na@ung.mx" }, "correo", "formato de correo no válido"},
		{"correo con nombre visible", func(r *Registro) { r.Correo = "Ana <ana@ung.mx>" }, "correo", "formato de correo no válido"},
		{"contrasena vacia", func(r *Registro) { r.Contrasena = "" }, "contrasena", "es obligatoria"},
		{"contrasena de 7 caracteres", func(r *Registro) { r.Contrasena = "abcdefg" }, "contrasena", "debe tener al menos 8 caracteres"},
		{"contrasena de 7 caracteres multibyte", func(r *Registro) { r.Contrasena = "ñññññññ" }, "contrasena", "debe tener al menos 8 caracteres"},
		{"contrasena de 73 bytes (limite de bcrypt)", func(r *Registro) { r.Contrasena = strings.Repeat("a", 73) }, "contrasena", "no puede superar los 72 bytes"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			r := registroValido()
			c.cambiar(&r)
			campos := camposDe(t, r.Validar())
			if len(campos) != 1 {
				t.Fatalf("se esperaba error SOLO en %q, se obtuvo %v", c.campo, campos)
			}
			if campos[c.campo] != c.mensaje {
				t.Fatalf("mensaje de %q esperado %q, obtenido %q", c.campo, c.mensaje, campos[c.campo])
			}
		})
	}
}

func TestRegistroValidarLimitesAceptados(t *testing.T) {
	casos := map[string]string{
		"contrasena de exactamente 8 caracteres": "abcdefgh",
		"contrasena de exactamente 72 bytes":     strings.Repeat("a", 72),
		"contrasena de 8 caracteres multibyte":   "ññññññññ",
	}
	for nombre, contrasena := range casos {
		t.Run(nombre, func(t *testing.T) {
			r := registroValido()
			r.Contrasena = contrasena
			if err := r.Validar(); err != nil {
				t.Fatalf("debe aceptarse, se obtuvo %v", err)
			}
		})
	}
}

func TestRegistroValidarAcumulaTodosLosErrores(t *testing.T) {
	campos := camposDe(t, Registro{}.Validar())
	if len(campos) != 3 {
		t.Fatalf("se esperaban errores en nombre, correo y contrasena; se obtuvo %v", campos)
	}
	for _, campo := range []string{"nombre", "correo", "contrasena"} {
		if campos[campo] == "" {
			t.Fatalf("falta el error del campo %q en %v", campo, campos)
		}
	}
}

func TestNormalizarCorreo(t *testing.T) {
	casos := map[string]string{
		"  Demo@UNG.mx ": "demo@ung.mx",
		"ana@ung.mx":     "ana@ung.mx",
		"\tANA@UNG.MX\n": "ana@ung.mx",
		"":               "",
	}
	for entrada, esperado := range casos {
		if obtenido := NormalizarCorreo(entrada); obtenido != esperado {
			t.Errorf("NormalizarCorreo(%q) = %q, se esperaba %q", entrada, obtenido, esperado)
		}
	}
}
