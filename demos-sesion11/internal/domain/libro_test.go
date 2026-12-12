package domain

import (
	"errors"
	"testing"
)

// Prueba "de tabla": una lista de casos y un solo bucle que los revisa todos.
// Agregar un caso nuevo es agregar una línea, no una función.
func TestISBN13Valido(t *testing.T) {
	casos := []struct {
		nombre string
		isbn   string
		quiero bool
	}{
		{"válido de la semilla", "9786071000378", true},
		{"dígito verificador cambiado", "9786071000379", false},
		{"muy corto", "978607100037", false},
		{"con letra", "97860710003X8", false},
		{"vacío", "", false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := ISBN13Valido(c.isbn); got != c.quiero {
				t.Errorf("ISBN13Valido(%q) = %v; quiero %v", c.isbn, got, c.quiero)
			}
		})
	}
}

func TestLibroValidar(t *testing.T) {
	base := func() Libro {
		return Libro{Titulo: "  Pedro Páramo  ", AutorID: 1, ISBN: "978-607-1000-37-8", Anio: 1955, Copias: 3}
	}

	l := base()
	if err := l.Validar(); err != nil {
		t.Fatalf("un libro válido no debería fallar: %v", err)
	}
	if l.Titulo != "Pedro Páramo" || l.ISBN != "9786071000378" {
		t.Errorf("Validar debió limpiar título e ISBN; quedó %q y %q", l.Titulo, l.ISBN)
	}

	casos := []struct {
		campo  string
		romper func(*Libro)
	}{
		{"titulo", func(l *Libro) { l.Titulo = "A" }},
		{"autor_id", func(l *Libro) { l.AutorID = 0 }},
		{"anio", func(l *Libro) { l.Anio = 1200 }},
		{"copias", func(l *Libro) { l.Copias = -1 }},
		{"isbn", func(l *Libro) { l.ISBN = "123" }},
	}
	for _, c := range casos {
		t.Run(c.campo, func(t *testing.T) {
			l := base()
			c.romper(&l)
			var ev *ErrValidacion
			if err := l.Validar(); !errors.As(err, &ev) || ev.Campo != c.campo {
				t.Errorf("quería ErrValidacion en %q, obtuve %v", c.campo, err)
			}
		})
	}
}
