package domain

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Libro es la entidad central del catálogo.
type Libro struct {
	ID            int64
	Titulo        string
	AutorID       int64
	AutorNombre   string // de solo lectura: viene del JOIN con autores
	ISBN          string // "" = sin ISBN (NULL en la base)
	Anio          int
	Copias        int // cuántos ejemplares tiene la biblioteca
	Disponibles   int // cuántos están en el estante ahora mismo (lo maneja el sistema)
	CreadoEn      time.Time
	ActualizadoEn time.Time
}

// Validar aplica las reglas que NINGUNA capa puede saltarse. Vive aquí (y no en
// el handler) para que un futuro importador de CSV las aplique igual.
func (l *Libro) Validar() error {
	l.Titulo = strings.TrimSpace(l.Titulo)
	l.ISBN = NormalizarISBN(strings.TrimSpace(l.ISBN))

	if n := utf8.RuneCountInString(l.Titulo); n < 2 || n > 140 {
		return &ErrValidacion{Campo: "titulo", Regla: "de 2 a 140 caracteres"}
	}
	if l.AutorID <= 0 {
		return &ErrValidacion{Campo: "autor_id", Regla: "obligatorio y positivo"}
	}
	if l.Anio < 1450 || l.Anio > time.Now().Year()+1 {
		return &ErrValidacion{Campo: "anio", Regla: "entre 1450 y el año próximo"}
	}
	if l.Copias < 0 || l.Copias > 1000 {
		return &ErrValidacion{Campo: "copias", Regla: "entre 0 y 1000"}
	}
	if l.ISBN != "" && !ISBN13Valido(l.ISBN) {
		return &ErrValidacion{Campo: "isbn", Regla: "ISBN-13 inválido"}
	}
	return nil
}

// FiltroLibros describe un listado: qué página, de qué tamaño, qué filtros y
// en qué orden. Los punteros significan "este filtro es opcional": nil = no filtrar.
type FiltroLibros struct {
	Pagina       int
	Tam          int
	AutorID      *int64
	AnioDesde    *int
	AnioHasta    *int
	SoloConStock bool   // true = solo libros con disponibles > 0
	Texto        string // búsqueda de texto completo en el título
	Orden        string // "titulo", "-anio", ... ya validado contra lista blanca
}

// OrdenesLibro son las únicas llaves de ordenamiento que acepta la API.
// El "-" adelante significa descendente. El repositorio traduce cada llave a SQL.
var OrdenesLibro = []string{"titulo", "-titulo", "anio", "-anio", "id", "-id"}

// OrdenLibroValido revisa que la llave pedida esté en la lista blanca.
func OrdenLibroValido(orden string) bool {
	return slices.Contains(OrdenesLibro, orden)
}
