package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"biblioteca/internal/domain"
)

// LibroRepo guarda y lee libros en PostgreSQL.
type LibroRepo struct {
	pool *pgxpool.Pool
}

func NuevoLibroRepo(pool *pgxpool.Pool) *LibroRepo {
	return &LibroRepo{pool: pool}
}

// columnasLibro se reutiliza en Obtener y Listar: un solo lugar que cambiar.
// El JOIN trae el nombre del autor para que el cliente no haga otra petición.
const columnasLibro = `
	l.id, l.titulo, l.autor_id, a.nombre, COALESCE(l.isbn, ''),
	l.anio, l.copias, l.disponibles, l.creado_en, l.actualizado_en`

// escanearLibro lee una fila en el MISMO orden que columnasLibro.
// pgx.Row es una interfaz que cumplen tanto QueryRow como rows (de Query).
func escanearLibro(fila pgx.Row) (domain.Libro, error) {
	var l domain.Libro
	err := fila.Scan(&l.ID, &l.Titulo, &l.AutorID, &l.AutorNombre, &l.ISBN,
		&l.Anio, &l.Copias, &l.Disponibles, &l.CreadoEn, &l.ActualizadoEn)
	return l, err
}

// ---------------------------------------------------------------- CREATE ----

func (r *LibroRepo) Crear(ctx context.Context, l domain.Libro) (int64, error) {
	// disponibles = copias al nacer ($5 dos veces): todos están en el estante.
	const q = `
		INSERT INTO libros (titulo, autor_id, isbn, anio, copias, disponibles)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $5)
		RETURNING id`

	var id int64
	err := r.pool.QueryRow(ctx, q, l.Titulo, l.AutorID, l.ISBN, l.Anio, l.Copias).Scan(&id)
	if err != nil {

		if c, _ := codigoPG(err); c == pgForaneaViolada {
			return 0, &domain.ErrValidacion{Campo: "autor_id", Regla: "el autor no existe"}
		}
		return 0, traducirError(err)
	}
	return id, nil
}

// ------------------------------------------------------------- READ uno ----

func (r *LibroRepo) Obtener(ctx context.Context, id int64) (domain.Libro, error) {
	q := `SELECT ` + columnasLibro + `
		FROM libros l
		JOIN autores a ON a.id = l.autor_id
		WHERE l.id = $1`

	l, err := escanearLibro(r.pool.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Libro{}, fmt.Errorf("libro %d: %w", id, domain.ErrNoEncontrado)
	}
	if err != nil {
		return domain.Libro{}, fmt.Errorf("obtener libro %d: %w", id, err)
	}
	return l, nil
}

// ----------------------------------------------------------- READ lista ----

// ordenes es la LISTA BLANCA: traduce cada llave de domain.OrdenesLibro a SQL.
// Los nombres de columna NO se pueden mandar como parámetro ($1), así que el
// usuario elige una LLAVE y nosotros ponemos el SQL. Lo que no está, no entra.
var ordenes = map[string]string{
	"titulo":  "l.titulo ASC",
	"-titulo": "l.titulo DESC",
	"anio":    "l.anio ASC",
	"-anio":   "l.anio DESC",
	"id":      "l.id ASC",
	"-id":     "l.id DESC",
}

func (r *LibroRepo) Listar(ctx context.Context, f domain.FiltroLibros) (domain.Pagina[domain.Libro], error) {
	res := domain.Pagina[domain.Libro]{Pagina: f.Pagina, Tam: f.Tam, Datos: []domain.Libro{}}

	// Filtrado DINÁMICO: cada filtro presente agrega una condición y un valor.
	// Las condiciones son texto NUESTRO; los valores van SIEMPRE en args ($n).
	var (
		conds []string
		args  []any
	)
	agregar := func(cond string, valor any) {
		args = append(args, valor)
		// fmt.Sprintf solo pone el NÚMERO del parámetro ($1, $2...), nunca el valor.
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if f.AutorID != nil {
		agregar("l.autor_id = $%d", *f.AutorID)
	}
	if f.AnioDesde != nil {
		agregar("l.anio >= $%d", *f.AnioDesde)
	}
	if f.AnioHasta != nil {
		agregar("l.anio <= $%d", *f.AnioHasta)
	}
	if f.Texto != "" {
		// Misma expresión que el índice GIN → PostgreSQL puede usar el índice.
		agregar("to_tsvector('spanish', l.titulo) @@ plainto_tsquery('spanish', $%d)", f.Texto)
	}
	if f.SoloConStock {
		conds = append(conds, "l.disponibles > 0") // sin valor: no necesita parámetro
	}

	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	// 1) ¿Cuántos hay en total? (para calcular el número de páginas)
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM libros l `+where, args...).Scan(&res.Total); err != nil {
		return res, fmt.Errorf("contar libros: %w", err)
	}

	// 2) La página pedida. El ", l.id" desempata: sin él, dos libros del mismo
	//    año podrían aparecer en dos páginas o en ninguna.
	orden := ordenes[f.Orden]
	if orden == "" {
		orden = ordenes["id"]
	}
	args = append(args, f.Tam, (f.Pagina-1)*f.Tam)
	q := fmt.Sprintf(`SELECT %s
		FROM libros l
		JOIN autores a ON a.id = l.autor_id
		%s
		ORDER BY %s, l.id
		LIMIT $%d OFFSET $%d`, columnasLibro, where, orden, len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return res, fmt.Errorf("listar libros: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		l, err := escanearLibro(rows)
		if err != nil {
			return res, fmt.Errorf("leer libro: %w", err)
		}
		res.Datos = append(res.Datos, l)
	}
	if err := rows.Err(); err != nil {
		return res, fmt.Errorf("recorrer libros: %w", err)
	}
	res.Paginas = (res.Total + int64(f.Tam) - 1) / int64(f.Tam)
	return res, nil
}

// ---------------------------------------------------------------- UPDATE ----

func (r *LibroRepo) Actualizar(ctx context.Context, l domain.Libro) error {
	// El truco de "disponibles": si había 3 copias con 1 prestada (disponibles 2)
	// y ahora pides 5 copias, disponibles = 2 + (5 - 3) = 4. En el SET, "copias"
	// y "disponibles" del lado derecho son los valores VIEJOS de la fila.
	// Si bajas copias por debajo de los prestados, disponibles queda negativo y
	// el CHECK de la base lo rechaza (23514) → ErrConflicto → 409.
	const q = `
		UPDATE libros
		SET titulo = $2, autor_id = $3, isbn = NULLIF($4, ''), anio = $5,
		    copias = $6, disponibles = disponibles + ($6 - copias),
		    actualizado_en = now()
		WHERE id = $1`

	tag, err := r.pool.Exec(ctx, q, l.ID, l.Titulo, l.AutorID, l.ISBN, l.Anio, l.Copias)
	if err != nil {
		if c, _ := codigoPG(err); c == pgForaneaViolada {
			return &domain.ErrValidacion{Campo: "autor_id", Regla: "el autor no existe"}
		}
		return traducirError(err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("libro %d: %w", l.ID, domain.ErrNoEncontrado)
	}
	return nil
}

// ---------------------------------------------------------------- DELETE ----

func (r *LibroRepo) Eliminar(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM libros WHERE id = $1`, id)
	if err != nil {
		return traducirError(err) // tiene préstamos (ON DELETE RESTRICT) → 409
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("libro %d: %w", id, domain.ErrNoEncontrado)
	}
	return nil
}
