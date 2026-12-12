package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Autor es la entidad tal como la entiende el NEGOCIO, no como la guarda la base
// ni como viaja en JSON. Por eso no lleva etiquetas `json:"..."`.
type Autor struct {
	ID           int64
	Nombre       string
	Nacionalidad string // "" = desconocida (en la base se guarda como NULL)
	CreadoEn     time.Time
}

// Validar limpia los datos y revisa las invariantes. Recibe un puntero porque
// MODIFICA el autor (le quita espacios sobrantes).
func (a *Autor) Validar() error {
	a.Nombre = strings.TrimSpace(a.Nombre)
	a.Nacionalidad = strings.TrimSpace(a.Nacionalidad)

	// Se cuentan RUNAS (letras), no bytes: "Peña" son 4 letras pero 5 bytes.
	if n := utf8.RuneCountInString(a.Nombre); n < 2 || n > 120 {
		return &ErrValidacion{Campo: "nombre", Regla: "de 2 a 120 caracteres"}
	}
	if utf8.RuneCountInString(a.Nacionalidad) > 60 {
		return &ErrValidacion{Campo: "nacionalidad", Regla: "máximo 60 caracteres"}
	}
	return nil
}
