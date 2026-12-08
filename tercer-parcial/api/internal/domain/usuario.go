package domain

import (
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

// Usuario es una persona registrada en el sistema.
type Usuario struct {
	ID     int64  `json:"id"`
	Nombre string `json:"nombre"`
	Correo string `json:"correo"`
	// HashContrasena nunca se serializa (json:"-"): asi es imposible que se
	// filtre por accidente en una respuesta HTTP.
	HashContrasena string    `json:"-"`
	Creada         time.Time `json:"-"`
}

// Registro son los datos que envia quien crea una cuenta.
type Registro struct {
	Nombre     string `json:"nombre"`
	Correo     string `json:"correo"`
	Contrasena string `json:"contrasena"`
}

// ResumenTareas son los contadores del tablero de un usuario.
type ResumenTareas struct {
	Total       int `json:"total"`
	Pendientes  int `json:"pendientes"`
	Completadas int `json:"completadas"`
	Vencidas    int `json:"vencidas"`
}

// Limites de los datos de registro.
const (
	largoMaxNombre     = 100
	largoMinContrasena = 8
	bytesMaxContrasena = 72 // bcrypt solo lee los primeros 72 bytes
)

// NormalizarCorreo deja el correo en su forma canonica: sin espacios en los
// extremos y en minusculas. Se usa SIEMPRE antes de guardar o buscar, para que
// "Ana@UNG.mx" y "ana@ung.mx" sean la misma cuenta (si no, alguien podria
// registrar dos veces el mismo correo cambiando solo las mayusculas).
func NormalizarCorreo(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// Validar comprueba las reglas del registro y acumula TODOS los errores por campo,
// para que el cliente pueda pintar cada uno junto a su casilla (HTTP 422).
func (r Registro) Validar() error {
	var errores ErroresValidacion

	nombre := strings.TrimSpace(r.Nombre)
	switch {
	case nombre == "":
		errores = append(errores, ErrValidacion{Campo: "nombre", Regla: "es obligatorio"})
	case utf8.RuneCountInString(nombre) > largoMaxNombre:
		errores = append(errores, ErrValidacion{Campo: "nombre", Regla: "no puede superar los 100 caracteres"})
	}

	correo := NormalizarCorreo(r.Correo)
	if correo == "" {
		errores = append(errores, ErrValidacion{Campo: "correo", Regla: "es obligatorio"})
	} else if !correoConFormatoValido(correo) {
		errores = append(errores, ErrValidacion{Campo: "correo", Regla: "formato de correo no válido"})
	}

	switch {
	case r.Contrasena == "":
		errores = append(errores, ErrValidacion{Campo: "contrasena", Regla: "es obligatoria"})
	case utf8.RuneCountInString(r.Contrasena) < largoMinContrasena:
		// Se cuentan caracteres (no bytes): "ñññññññ" son 7 caracteres aunque ocupen 14 bytes.
		errores = append(errores, ErrValidacion{Campo: "contrasena", Regla: "debe tener al menos 8 caracteres"})
	case len(r.Contrasena) > bytesMaxContrasena:
		// Aqui SI se cuentan bytes porque asi lo hace bcrypt. Rechazarla evita
		// que una contrasena larga se recorte en silencio.
		errores = append(errores, ErrValidacion{Campo: "contrasena", Regla: "no puede superar los 72 bytes"})
	}

	if len(errores) > 0 {
		return errores
	}
	return nil
}

// correoConFormatoValido acepta solo direcciones simples "usuario@dominio.tld".
// net/mail entiende mas formatos de los que queremos (por ejemplo
// "Ana <ana@ung.mx>"), asi que ademas se exige que la direccion sea EXACTAMENTE
// lo escrito y que el dominio tenga un punto.
func correoConFormatoValido(correo string) bool {
	direccion, err := mail.ParseAddress(correo)
	if err != nil || direccion.Address != correo {
		return false
	}
	_, dominio, _ := strings.Cut(correo, "@")
	return strings.Contains(dominio, ".") && !strings.HasPrefix(dominio, ".") && !strings.HasSuffix(dominio, ".")
}
