package repository

import (
	"context"
	"errors"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// codigoViolacionUnica es el codigo SQLSTATE de PostgreSQL para "unique_violation".
const codigoViolacionUnica = "23505"

// UsuarioRepoPG implementa service.UsuarioRepo sobre pgxpool.
type UsuarioRepoPG struct {
	pool *pgxpool.Pool
}

// NuevoUsuarioRepoPG construye un repositorio PostgreSQL de usuarios.
func NuevoUsuarioRepoPG(pool *pgxpool.Pool) *UsuarioRepoPG {
	return &UsuarioRepoPG{pool: pool}
}

const columnasUsuario = `id, nombre, correo, hash_contrasena, creada`

// Crear inserta un usuario. Si el correo ya existe, el indice UNIQUE de la base
// rechaza el INSERT y aqui se traduce a domain.ErrDuplicado (para que las capas
// superiores no dependan de codigos de error de PostgreSQL).
func (r *UsuarioRepoPG) Crear(ctx context.Context, u domain.Usuario) (domain.Usuario, error) {
	const consulta = `
		INSERT INTO usuarios (nombre, correo, hash_contrasena)
		VALUES ($1, $2, $3)
		RETURNING ` + columnasUsuario

	creado, err := escanearUsuario(r.pool.QueryRow(ctx, consulta, u.Nombre, u.Correo, u.HashContrasena))
	var errPG *pgconn.PgError
	if errors.As(err, &errPG) && errPG.Code == codigoViolacionUnica {
		return domain.Usuario{}, domain.ErrDuplicado
	}
	return creado, err
}

// BuscarPorCorreo devuelve el usuario con ese correo, INCLUIDO su hash (hace
// falta para comprobar la contrasena al iniciar sesion).
func (r *UsuarioRepoPG) BuscarPorCorreo(ctx context.Context, correo string) (domain.Usuario, error) {
	const consulta = `SELECT ` + columnasUsuario + ` FROM usuarios WHERE correo = $1`

	u, err := escanearUsuario(r.pool.QueryRow(ctx, consulta, correo))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Usuario{}, domain.ErrNoEncontrado
	}
	return u, err
}

// ObtenerPorID devuelve el usuario con ese id.
func (r *UsuarioRepoPG) ObtenerPorID(ctx context.Context, id int64) (domain.Usuario, error) {
	const consulta = `SELECT ` + columnasUsuario + ` FROM usuarios WHERE id = $1`

	u, err := escanearUsuario(r.pool.QueryRow(ctx, consulta, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Usuario{}, domain.ErrNoEncontrado
	}
	return u, err
}

func escanearUsuario(fila pgx.Row) (domain.Usuario, error) {
	var u domain.Usuario
	err := fila.Scan(&u.ID, &u.Nombre, &u.Correo, &u.HashContrasena, &u.Creada)
	return u, err
}
