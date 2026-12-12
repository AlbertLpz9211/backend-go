// Package repository implementa la persistencia de tareas en PostgreSQL.
package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	letrasAcentuadas = "áàäâãéèëêíìïîóòöôõúùüûñç"
	letrasSinAcento  = "aaaaaeeeeiiiiooooouuuunc"
)

var reemplazoAcentos = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n",
	"ç", "c",
)

// TareaRepoPG implementa service.TareaRepo sobre pgxpool.
type TareaRepoPG struct {
	pool *pgxpool.Pool
}

// NuevoTareaRepoPG construye un repositorio PostgreSQL de tareas.
func NuevoTareaRepoPG(pool *pgxpool.Pool) *TareaRepoPG {
	return &TareaRepoPG{pool: pool}
}

// REGLA DE ORO DE ESTE ARCHIVO (aislamiento por usuario, defensa contra IDOR/BOLA):
// TODA consulta lleva "usuario_id = <el del token>" en su WHERE. Asi, pedir la
// tarea 7 de otro usuario no devuelve "prohibido": devuelve "no existe" (0 filas),
// y no se le confirma a nadie que ese id esta ocupado. Si algun dia se agrega una
// consulta nueva sin ese filtro, se abre un agujero: las pruebas de
// aislamiento_repo_test.go existen para que eso no pase desapercibido.

// Crear inserta una tarea del usuario y devuelve el registro completo.
func (r *TareaRepoPG) Crear(ctx context.Context, usuarioID int64, t domain.Tarea) (domain.Tarea, error) {
	vencePG, err := aFechaPG(t.Vence)
	if err != nil {
		return domain.Tarea{}, err
	}

	const consulta = `
		INSERT INTO tareas (titulo, descripcion, prioridad, completada, vence, usuario_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, titulo, descripcion, prioridad, completada, vence, creada, actualizada`

	fila := r.pool.QueryRow(ctx, consulta, t.Titulo, t.Descripcion, string(t.Prioridad), t.Completada, vencePG, usuarioID)
	return escanearTarea(fila)
}

// Obtener busca una tarea por su identificador.
func (r *TareaRepoPG) Obtener(ctx context.Context, usuarioID, id int64) (domain.Tarea, error) {
	const consulta = `
		SELECT id, titulo, descripcion, prioridad, completada, vence, creada, actualizada
		FROM tareas
		WHERE id = $1 AND usuario_id = $2`

	tarea, err := escanearTarea(r.pool.QueryRow(ctx, consulta, id, usuarioID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	return tarea, err
}

// consultasListado es el resultado de armar el SQL de un listado: la consulta del
// total (para la paginacion) y la de la pagina, cada una con sus argumentos.
type consultasListado struct {
	SQLTotal      string
	ArgsTotal     []any
	SQLListado    string
	ArgsListado   []any
	Pagina, Limit int
}

// construirConsultasListado arma (SIN tocar la base) el SQL del listado a partir del
// filtro. Esta separada de Listar para poder medirla con un benchmark de Go
// (sesion 23): es la parte "pura", sin red ni Postgres.
func construirConsultasListado(usuarioID int64, f domain.FiltroTareas) consultasListado {
	pagina := f.Pagina
	if pagina <= 0 {
		pagina = 1
	}
	limite := f.Limite
	if limite <= 0 {
		limite = 10
	}
	offset := (pagina - 1) * limite

	// La primera condicion SIEMPRE es el dueño. Como "whereSQL" se reutiliza tal
	// cual en el COUNT de abajo, el total de la paginacion tambien cuenta solo las
	// tareas del usuario (si no, el cliente veria "pagina 1 de 3" con una sola tarea).
	condiciones := []string{"usuario_id = $1"}
	args := []any{usuarioID}

	if f.Estado != nil {
		switch *f.Estado {
		case domain.EstadoPendiente:
			condiciones = append(condiciones, "completada = false")
		case domain.EstadoCompletada:
			condiciones = append(condiciones, "completada = true")
		}
	}

	if qNorm := normalizarTexto(f.Texto); qNorm != "" {
		args = append(args, "%"+escaparLike(qNorm)+"%")
		pos := len(args)
		condiciones = append(condiciones, fmt.Sprintf(
			"(translate(lower(titulo), '%s', '%s') LIKE $%d ESCAPE '\\' OR translate(lower(descripcion), '%s', '%s') LIKE $%d ESCAPE '\\')",
			letrasAcentuadas, letrasSinAcento, pos,
			letrasAcentuadas, letrasSinAcento, pos,
		))
	}

	whereSQL := ""
	if len(condiciones) > 0 {
		whereSQL = " WHERE " + strings.Join(condiciones, " AND ")
	}

	argsListado := append(append([]any(nil), args...), limite, offset)
	return consultasListado{
		SQLTotal:  "SELECT COUNT(*) FROM tareas" + whereSQL,
		ArgsTotal: args,
		SQLListado: fmt.Sprintf(
			"SELECT id, titulo, descripcion, prioridad, completada, vence, creada, actualizada FROM tareas%s ORDER BY %s LIMIT $%d OFFSET $%d",
			whereSQL,
			clausulaOrden(f.Orden),
			len(args)+1,
			len(args)+2,
		),
		ArgsListado: argsListado,
		Pagina:      pagina,
		Limit:       limite,
	}
}

// Listar consulta tareas aplicando filtros de estado, texto sin acentos, orden y paginacion.
func (r *TareaRepoPG) Listar(ctx context.Context, usuarioID int64, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error) {
	c := construirConsultasListado(usuarioID, f)
	pagina, limite := c.Pagina, c.Limit

	var total int
	if err := r.pool.QueryRow(ctx, c.SQLTotal, c.ArgsTotal...).Scan(&total); err != nil {
		return domain.Pagina[domain.Tarea]{}, err
	}

	filas, err := r.pool.Query(ctx, c.SQLListado, c.ArgsListado...)
	if err != nil {
		return domain.Pagina[domain.Tarea]{}, err
	}
	defer filas.Close()

	datos := make([]domain.Tarea, 0)
	for filas.Next() {
		tarea, err := escanearTarea(filas)
		if err != nil {
			return domain.Pagina[domain.Tarea]{}, err
		}
		datos = append(datos, tarea)
	}
	if err := filas.Err(); err != nil {
		return domain.Pagina[domain.Tarea]{}, err
	}

	return domain.Pagina[domain.Tarea]{
		Datos:  datos,
		Pagina: pagina,
		Limite: limite,
		Total:  total,
	}, nil
}

// Actualizar modifica todos los campos editables de una tarea existente.
func (r *TareaRepoPG) Actualizar(ctx context.Context, usuarioID int64, t domain.Tarea) (domain.Tarea, error) {
	vencePG, err := aFechaPG(t.Vence)
	if err != nil {
		return domain.Tarea{}, err
	}

	const consulta = `
		UPDATE tareas
		SET titulo = $2,
			descripcion = $3,
			prioridad = $4,
			completada = $5,
			vence = $6,
			actualizada = now()
		WHERE id = $1 AND usuario_id = $7
		RETURNING id, titulo, descripcion, prioridad, completada, vence, creada, actualizada`

	tarea, err := escanearTarea(r.pool.QueryRow(ctx, consulta, t.ID, t.Titulo, t.Descripcion, string(t.Prioridad), t.Completada, vencePG, usuarioID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	return tarea, err
}

// Eliminar borra una tarea por su identificador.
func (r *TareaRepoPG) Eliminar(ctx context.Context, usuarioID, id int64) error {
	const consulta = `DELETE FROM tareas WHERE id = $1 AND usuario_id = $2`

	res, err := r.pool.Exec(ctx, consulta, id, usuarioID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return domain.ErrNoEncontrado
	}
	return nil
}

// Resumen cuenta las tareas del usuario en UNA sola consulta (un solo recorrido
// de la tabla) usando FILTER, en lugar de cuatro COUNT separados.
//
// "Vencida" = no completada y con fecha de vencimiento anterior a hoy. Las
// completadas nunca son vencidas, y "vence hoy" todavia no cuenta como vencida.
// La fecha de hoy la pone la propia base (CURRENT_DATE), asi que no depende de la
// zona horaria del servidor de la API. COUNT sobre cero filas devuelve 0 (no NULL),
// por eso un usuario sin tareas obtiene todo en cero sin tratamiento especial.
func (r *TareaRepoPG) Resumen(ctx context.Context, usuarioID int64) (domain.ResumenTareas, error) {
	const consulta = `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE NOT completada),
			COUNT(*) FILTER (WHERE completada),
			COUNT(*) FILTER (WHERE NOT completada AND vence < CURRENT_DATE)
		FROM tareas
		WHERE usuario_id = $1`

	var res domain.ResumenTareas
	err := r.pool.QueryRow(ctx, consulta, usuarioID).Scan(&res.Total, &res.Pendientes, &res.Completadas, &res.Vencidas)
	return res, err
}

func escanearTarea(fila pgx.Row) (domain.Tarea, error) {
	var t domain.Tarea
	var prioridad string
	var vence pgtype.Date

	err := fila.Scan(
		&t.ID,
		&t.Titulo,
		&t.Descripcion,
		&prioridad,
		&t.Completada,
		&vence,
		&t.Creada,
		&t.Actualizada,
	)
	if err != nil {
		return domain.Tarea{}, err
	}

	t.Prioridad = domain.Prioridad(prioridad)
	if vence.Valid {
		fecha := vence.Time.Format("2006-01-02")
		t.Vence = &fecha
	}
	t.Creada = t.Creada.UTC()
	t.Actualizada = t.Actualizada.UTC()
	return t, nil
}

func aFechaPG(v *string) (pgtype.Date, error) {
	if v == nil {
		return pgtype.Date{Valid: false}, nil
	}
	fecha, err := time.Parse("2006-01-02", *v)
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: fecha, Valid: true}, nil
}

func clausulaOrden(orden domain.OrdenTareas) string {
	switch orden {
	case domain.OrdenCreadaAsc:
		return "creada ASC, id ASC"
	case domain.OrdenTituloAsc:
		return "titulo ASC, id ASC"
	case domain.OrdenPrioridadDesc:
		return "CASE prioridad WHEN 'alta' THEN 3 WHEN 'media' THEN 2 ELSE 1 END DESC, id ASC"
	case domain.OrdenVenceAsc:
		return "vence ASC NULLS LAST, id ASC"
	default:
		return "creada DESC, id DESC"
	}
}

func normalizarTexto(s string) string {
	return reemplazoAcentos.Replace(strings.ToLower(strings.TrimSpace(s)))
}

func escaparLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
