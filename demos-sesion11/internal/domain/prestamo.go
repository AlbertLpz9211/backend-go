package domain

import "time"

// Prestamo registra que un usuario se llevó un ejemplar de un libro.
type Prestamo struct {
	ID         int64
	LibroID    int64
	UsuarioID  int64
	PrestadoEn time.Time
	VenceEn    time.Time
	DevueltoEn *time.Time // puntero: nil = todavía no se devuelve (NULL en la base)
}

// Activo dice si el préstamo sigue abierto.
func (p Prestamo) Activo() bool { return p.DevueltoEn == nil }

// ValidarDias revisa el plazo pedido para un préstamo nuevo.
func ValidarDias(dias int) error {
	if dias < 1 || dias > 30 {
		return &ErrValidacion{Campo: "dias", Regla: "entre 1 y 30"}
	}
	return nil
}
