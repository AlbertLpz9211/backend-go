// Package service contiene los CASOS DE USO: "registrar un libro", "prestar un
// libro". No sabe de HTTP ni de SQL; solo de reglas del negocio.
package service

import (
	"context"

	"biblioteca/internal/domain"
)

// Estas interfaces son los "PUERTOS": lo que el servicio NECESITA, dicho desde
// el punto de vista del servicio. El repositorio de PostgreSQL las cumple sin
// declararlo (en Go las interfaces se cumplen implícitamente), y en las pruebas
// las cumple un repositorio falso en memoria. Eso es INVERSIÓN DE DEPENDENCIAS:
// el servicio depende de una abstracción, no de pgx.

type AutorRepo interface {
	Crear(ctx context.Context, a domain.Autor) (domain.Autor, error)
	Obtener(ctx context.Context, id int64) (domain.Autor, error)
	Listar(ctx context.Context, texto string, pagina, tam int) (domain.Pagina[domain.Autor], error)
	Actualizar(ctx context.Context, a domain.Autor) (domain.Autor, error)
	Eliminar(ctx context.Context, id int64) error
}

type LibroRepo interface {
	Crear(ctx context.Context, l domain.Libro) (int64, error)
	Obtener(ctx context.Context, id int64) (domain.Libro, error)
	Listar(ctx context.Context, f domain.FiltroLibros) (domain.Pagina[domain.Libro], error)
	Actualizar(ctx context.Context, l domain.Libro) error
	Eliminar(ctx context.Context, id int64) error
}

type PrestamoRepo interface {
	Prestar(ctx context.Context, libroID, usuarioID int64, dias int) (domain.Prestamo, error)
	Devolver(ctx context.Context, id int64) (domain.Prestamo, error)
	Listar(ctx context.Context, soloActivos bool) ([]domain.Prestamo, error)
}
