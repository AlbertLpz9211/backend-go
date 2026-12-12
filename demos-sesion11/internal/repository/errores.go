package repository

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	"biblioteca/internal/domain"
)

// Códigos SQLSTATE de PostgreSQL que nos interesan. Son estándar: no cambian
// entre versiones. Lista completa: postgresql.org/docs/current/errcodes-appendix.html
const (
	pgUnicoViolado   = "23505" // unique_violation
	pgForaneaViolada = "23503" // foreign_key_violation
	pgCheckViolado   = "23514" // check_violation
)

// mensajes traduce el NOMBRE de cada restricción a una frase para humanos.
// Los nombres "libros_isbn_key", "libros_autor_id_fkey", etc. los inventa
// PostgreSQL al crear la tabla; se ven con \d libros en psql.
var mensajes = map[string]string{
	"libros_isbn_key":              "ya existe un libro con ese ISBN",
	"libros_autor_id_fkey":         "el autor tiene libros registrados",
	"prestamos_libro_id_fkey":      "el libro tiene préstamos registrados",
	"libros_disponibles_check":     "hay más ejemplares prestados que las copias que pides",
	"disponibles_no_excede_copias": "no puede haber más disponibles que copias",
	"idx_prestamo_activo_unico":    "ese usuario ya tiene ese libro prestado",
}

// codigoPG devuelve el SQLSTATE y el nombre de la restricción, o "" si el error
// no vino de PostgreSQL (por ejemplo, un contexto cancelado).
func codigoPG(err error) (codigo, restriccion string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) { // ¿hay un *PgError en algún lugar de la cadena?
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

// traducirError convierte un error de PostgreSQL en un error del DOMINIO.
// Así el handler nunca ve "23505" ni texto de PostgreSQL en inglés: ve
// domain.ErrDuplicado y responde 409 con un mensaje entendible.
func traducirError(err error) error {
	codigo, restriccion := codigoPG(err)
	msg, ok := mensajes[restriccion]
	if !ok {
		msg = restriccion
	}
	switch codigo {
	case pgUnicoViolado:
		return fmt.Errorf("%w: %s", domain.ErrDuplicado, msg)
	case pgForaneaViolada, pgCheckViolado:
		return fmt.Errorf("%w: %s", domain.ErrConflicto, msg)
	}
	return err // no lo reconocemos: sube tal cual y acabará como 500
}
