// Package domain es el nucleo de la aplicacion: entidades, reglas y errores.
package domain

import (
	"errors"
	"strings"
)

// Errores centinela que las capas comparan con errors.Is.
var (
	ErrNoEncontrado = errors.New("recurso no encontrado")
	ErrDuplicado    = errors.New("el recurso ya existe")
	ErrConflicto    = errors.New("conflicto de estado")

	// ErrCredencialesInvalidas se usa al iniciar sesion; NO distingue entre
	// "el correo no existe" y "la contrasena es incorrecta" a proposito.
	ErrCredencialesInvalidas = errors.New("correo o contraseña incorrectos")
	// ErrTokenInvalido cubre token mal formado, con firma falsa o expirado.
	ErrTokenInvalido = errors.New("token no válido")
)

// ErrValidacion indica que campo fallo y por que regla de negocio.
type ErrValidacion struct {
	Campo string
	Regla string
}

func (e *ErrValidacion) Error() string {
	return "campo " + e.Campo + ": " + e.Regla
}

// ErroresValidacion agrupa multiples errores de validacion por campo.
type ErroresValidacion []ErrValidacion

func (e ErroresValidacion) Error() string {
	partes := make([]string, 0, len(e))
	for i := range e {
		partes = append(partes, e[i].Error())
	}
	return strings.Join(partes, "; ")
}

func (e ErroresValidacion) Unwrap() []error {
	errs := make([]error, 0, len(e))
	for i := range e {
		item := e[i]
		errs = append(errs, &item)
	}
	return errs
}

// MapaCampos devuelve los errores indexados por nombre de campo.
func (e ErroresValidacion) MapaCampos() map[string]string {
	campos := make(map[string]string, len(e))
	for _, item := range e {
		campos[item.Campo] = item.Regla
	}
	return campos
}
