// Package domain es el NÚCLEO de la aplicación: entidades, reglas y errores.
//
// No importa nada de este proyecto (ni HTTP ni SQL). Todas las demás capas lo
// importan a él. Si mañana cambias PostgreSQL por MongoDB o REST por gRPC,
// este paquete no se toca.
package domain

import "errors"

// Errores "centinela": valores fijos que las capas comparan con errors.Is.
// El repositorio los PRODUCE (traduciendo errores de PostgreSQL) y el handler
// los CONSUME (traduciéndolos a códigos HTTP). El servicio solo los deja pasar.
var (
	ErrNoEncontrado = errors.New("recurso no encontrado") // → 404
	ErrDuplicado    = errors.New("el recurso ya existe")  // → 409
	ErrConflicto    = errors.New("conflicto de estado")   // → 409
)

// ErrValidacion dice QUÉ campo falló y POR QUÉ. Es un tipo (no un valor) porque
// lleva datos; se detecta con errors.As.                          → 422
type ErrValidacion struct {
	Campo string
	Regla string
}

func (e *ErrValidacion) Error() string {
	return "campo " + e.Campo + ": " + e.Regla
}
