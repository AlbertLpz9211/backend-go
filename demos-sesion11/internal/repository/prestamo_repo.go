package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"biblioteca/internal/domain"
)

// PrestamoRepo maneja préstamos. Aquí aparece la TRANSACCIÓN: prestar un libro
// toca DOS tablas (insertar en prestamos y restar en libros) y las dos cosas
// deben pasar juntas o no pasar ninguna.
type PrestamoRepo struct {
	pool *pgxpool.Pool
}

func NuevoPrestamoRepo(pool *pgxpool.Pool) *PrestamoRepo {
	return &PrestamoRepo{pool: pool}
}

// ----------------------------------------------------------------- PRESTAR ----

func (r *PrestamoRepo) Prestar(ctx context.Context, libroID, usuarioID int64, dias int) (domain.Prestamo, error) {
	tx, err := r.pool.Begin(ctx) // BEGIN: a partir de aquí, todo o nada
	if err != nil {
		return domain.Prestamo{}, fmt.Errorf("iniciar transacción: %w", err)
	}
	// Si salimos por cualquier error, se deshace todo. Si ya hicimos Commit,
	// Rollback no hace nada (devuelve un error que ignoramos a propósito).
	defer tx.Rollback(ctx)

	// FOR UPDATE bloquea ESTA fila hasta el COMMIT: si dos personas piden el
	// último ejemplar al mismo tiempo, la segunda espera y luego ve 0.
	var disponibles int
	err = tx.QueryRow(ctx, `SELECT disponibles FROM libros WHERE id = $1 FOR UPDATE`, libroID).Scan(&disponibles)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Prestamo{}, fmt.Errorf("libro %d: %w", libroID, domain.ErrNoEncontrado)
	}
	if err != nil {
		return domain.Prestamo{}, fmt.Errorf("leer disponibles: %w", err)
	}
	if disponibles == 0 {
		return domain.Prestamo{}, fmt.Errorf("%w: no quedan ejemplares disponibles", domain.ErrConflicto)
	}

	p := domain.Prestamo{LibroID: libroID, UsuarioID: usuarioID}
	err = tx.QueryRow(ctx, `
		INSERT INTO prestamos (libro_id, usuario_id, vence_en)
		VALUES ($1, $2, now() + make_interval(days => $3))
		RETURNING id, prestado_en, vence_en`,
		libroID, usuarioID, dias).Scan(&p.ID, &p.PrestadoEn, &p.VenceEn)
	if err != nil {
		if c, _ := codigoPG(err); c == pgForaneaViolada {
			return domain.Prestamo{}, &domain.ErrValidacion{Campo: "usuario_id", Regla: "el usuario no existe"}
		}
		return domain.Prestamo{}, traducirError(err) // 23505: ya lo tiene prestado → 409
	}

	if _, err := tx.Exec(ctx,
		`UPDATE libros SET disponibles = disponibles - 1, actualizado_en = now() WHERE id = $1`,
		libroID); err != nil {
		return domain.Prestamo{}, traducirError(err)
	}

	if err := tx.Commit(ctx); err != nil { // COMMIT: ahora sí, todo se guarda junto
		return domain.Prestamo{}, fmt.Errorf("confirmar préstamo: %w", err)
	}
	return p, nil
}

// ---------------------------------------------------------------- DEVOLVER ----

func (r *PrestamoRepo) Devolver(ctx context.Context, id int64) (domain.Prestamo, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Prestamo{}, fmt.Errorf("iniciar transacción: %w", err)
	}
	defer tx.Rollback(ctx)

	// REGLA DE ORO DE LOS BLOQUEOS: todas las transacciones bloquean en el
	// MISMO ORDEN. Prestar bloquea primero el libro y después toca prestamos;
	// Devolver hace lo mismo. Si aquí actualizáramos primero el préstamo y
	// después el libro, un "devolver" y un "prestar" simultáneos se esperarían
	// uno al otro para siempre (deadlock) y PostgreSQL abortaría uno → 500.
	// FOR UPDATE OF l = bloquea solo la fila de libros, no la del préstamo.
	var libroID int64
	err = tx.QueryRow(ctx, `
		SELECT l.id FROM libros l
		JOIN prestamos p ON p.libro_id = l.id
		WHERE p.id = $1
		FOR UPDATE OF l`, id).Scan(&libroID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Prestamo{}, fmt.Errorf("préstamo %d: %w", id, domain.ErrNoEncontrado)
	}
	if err != nil {
		return domain.Prestamo{}, fmt.Errorf("bloquear libro: %w", err)
	}

	// "AND devuelto_en IS NULL" evita devolver dos veces el mismo préstamo.
	p := domain.Prestamo{ID: id}
	err = tx.QueryRow(ctx, `
		UPDATE prestamos SET devuelto_en = now()
		WHERE id = $1 AND devuelto_en IS NULL
		RETURNING libro_id, usuario_id, prestado_en, vence_en, devuelto_en`, id).
		Scan(&p.LibroID, &p.UsuarioID, &p.PrestadoEn, &p.VenceEn, &p.DevueltoEn)
	if errors.Is(err, pgx.ErrNoRows) { // existe (lo vimos arriba) pero ya estaba devuelto
		return domain.Prestamo{}, fmt.Errorf("%w: el préstamo ya fue devuelto", domain.ErrConflicto)
	}
	if err != nil {
		return domain.Prestamo{}, fmt.Errorf("devolver: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE libros SET disponibles = disponibles + 1, actualizado_en = now() WHERE id = $1`,
		p.LibroID); err != nil {
		return domain.Prestamo{}, traducirError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Prestamo{}, fmt.Errorf("confirmar devolución: %w", err)
	}
	return p, nil
}

// ------------------------------------------------------------------ LISTAR ----

func (r *PrestamoRepo) Listar(ctx context.Context, soloActivos bool) ([]domain.Prestamo, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, libro_id, usuario_id, prestado_en, vence_en, devuelto_en
		FROM prestamos
		WHERE (NOT $1 OR devuelto_en IS NULL)
		ORDER BY id DESC
		LIMIT 100`, soloActivos)
	if err != nil {
		return nil, fmt.Errorf("listar préstamos: %w", err)
	}
	// CollectRows recorre, escanea y cierra por nosotros. RowToStructByPos
	// asigna las columnas a los campos del struct EN ORDEN.
	ps, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Prestamo])
	if err != nil {
		return nil, fmt.Errorf("leer préstamos: %w", err)
	}
	return ps, nil
}
