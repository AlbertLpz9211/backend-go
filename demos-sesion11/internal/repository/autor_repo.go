package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"biblioteca/internal/domain"
)

// AutorRepo guarda y lee autores en PostgreSQL.
type AutorRepo struct {
	pool *pgxpool.Pool // dependencia INYECTADA desde main, no creada aquí
}


func NuevoAutorRepo(pool *pgxpool.Pool) *AutorRepo {
	return &AutorRepo{pool: pool}
}

// ---------------------------------------------------------------- CREATE ----

func (r *AutorRepo) Crear(ctx context.Context, a domain.Autor) (domain.Autor, error) {
	// $1, $2 son PARÁMETROS: el valor viaja separado del SQL y jamás se
	// interpreta como código. Esto es lo que impide la inyección SQL.
	// NULLIF($2, '') guarda NULL cuando la nacionalidad viene vacía.
	// RETURNING devuelve lo que generó la base, sin una segunda consulta.
	const q = `
		INSERT INTO autores (nombre, nacionalidad)
		VALUES ($1, NULLIF($2, ''))
		RETURNING id, creado_en`

	err := r.pool.QueryRow(ctx, q, a.Nombre, a.Nacionalidad).Scan(&a.ID, &a.CreadoEn)
	if err != nil {
		return domain.Autor{}, traducirError(err)
	}
	return a, nil
}

// ------------------------------------------------------------- READ uno ----

func (r *AutorRepo) Obtener(ctx context.Context, id int64) (domain.Autor, error) {
	
	const q = `
		SELECT id, nombre, COALESCE(nacionalidad, ''), creado_en
		FROM autores
		WHERE id = $1`

	var a domain.Autor
	err := r.pool.QueryRow(ctx, q, id).Scan(&a.ID, &a.Nombre, &a.Nacionalidad, &a.CreadoEn)
	if errors.Is(err, pgx.ErrNoRows) { // "no hay fila" NO es una falla: es un 404
		return domain.Autor{}, fmt.Errorf("autor %d: %w", id, domain.ErrNoEncontrado)
	}
	if err != nil {
		return domain.Autor{}, fmt.Errorf("obtener autor %d: %w", id, err)
	}
	return a, nil
}

// ----------------------------------------------------------- READ lista ----

func (r *AutorRepo) Listar(ctx context.Context, texto string, pagina, tam int) (domain.Pagina[domain.Autor], error) {
	res := domain.Pagina[domain.Autor]{Pagina: pagina, Tam: tam, Datos: []domain.Autor{}}

	// ILIKE = LIKE sin distinguir mayúsculas. '%' || $1 || '%' arma el patrón
	// %texto% DENTRO de SQL; el texto sigue siendo un parámetro.
	// ($1 = '' OR ...) hace el filtro opcional sin armar SQL a pedazos.
	// Ojo: un % o _ que escriba el usuario sigue siendo comodín (?q=_ trae todo).
	// No es inyección (no sale de la cadena), pero sí una búsqueda imprecisa.
	const filtro = `WHERE ($1 = '' OR nombre ILIKE '%' || $1 || '%')`

	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM autores `+filtro, texto).Scan(&res.Total); err != nil {
		return res, fmt.Errorf("contar autores: %w", err)
	}

	// LIMIT = cuántas filas; OFFSET = cuántas saltar. Página 3 de 10 → salta 20.
	rows, err := r.pool.Query(ctx, `
		SELECT id, nombre, COALESCE(nacionalidad, ''), creado_en
		FROM autores `+filtro+`
		ORDER BY nombre, id
		LIMIT $2 OFFSET $3`, texto, tam, (pagina-1)*tam)
	if err != nil {
		return res, fmt.Errorf("listar autores: %w", err)
	}
	defer rows.Close() // devuelve la conexión al pool aunque algo falle abajo

	for rows.Next() {
		var a domain.Autor
		if err := rows.Scan(&a.ID, &a.Nombre, &a.Nacionalidad, &a.CreadoEn); err != nil {
			return res, fmt.Errorf("leer autor: %w", err)
		}
		res.Datos = append(res.Datos, a)
	}
	// rows.Err() atrapa errores que ocurrieron A MITAD del recorrido.
	if err := rows.Err(); err != nil {
		return res, fmt.Errorf("recorrer autores: %w", err)
	}
	res.Paginas = (res.Total + int64(tam) - 1) / int64(tam) // división redondeando hacia arriba
	return res, nil
}

// ---------------------------------------------------------------- UPDATE ----

func (r *AutorRepo) Actualizar(ctx context.Context, a domain.Autor) (domain.Autor, error) {
	const q = `
		UPDATE autores
		SET nombre = $2, nacionalidad = NULLIF($3, '')
		WHERE id = $1
		RETURNING creado_en`

	err := r.pool.QueryRow(ctx, q, a.ID, a.Nombre, a.Nacionalidad).Scan(&a.CreadoEn)
	if errors.Is(err, pgx.ErrNoRows) { // RETURNING sin fila = el WHERE no encontró nada
		return domain.Autor{}, fmt.Errorf("autor %d: %w", a.ID, domain.ErrNoEncontrado)
	}
	if err != nil {
		return domain.Autor{}, traducirError(err)
	}
	return a, nil
}

// ---------------------------------------------------------------- DELETE ----

func (r *AutorRepo) Eliminar(ctx context.Context, id int64) error {
	// Exec se usa cuando NO esperamos filas de vuelta. Devuelve un CommandTag
	// que dice cuántas filas tocó la sentencia.
	tag, err := r.pool.Exec(ctx, `DELETE FROM autores WHERE id = $1`, id)
	if err != nil {
		return traducirError(err) // 23503: tiene libros → ErrConflicto → 409
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("autor %d: %w", id, domain.ErrNoEncontrado)
	}
	return nil
}
