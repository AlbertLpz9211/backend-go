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

// Crear inserta una tarea en la tabla tareas y devuelve el registro completo.
func (r *TareaRepoPG) Crear(ctx context.Context, t domain.Tarea) (domain.Tarea, error) {
	vencePG, err := aFechaPG(t.Vence)
	if err != nil {
		return domain.Tarea{}, err
	}

	const consulta = `
		INSERT INTO tareas (titulo, descripcion, prioridad, completada, vence)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, titulo, descripcion, prioridad, completada, vence, creada, actualizada`

	fila := r.pool.QueryRow(ctx, consulta, t.Titulo, t.Descripcion, string(t.Prioridad), t.Completada, vencePG)
	return escanearTarea(fila)
}

// Obtener busca una tarea por su identificador.
func (r *TareaRepoPG) Obtener(ctx context.Context, id int64) (domain.Tarea, error) {
	const consulta = `
		SELECT id, titulo, descripcion, prioridad, completada, vence, creada, actualizada
		FROM tareas
		WHERE id = $1`

	tarea, err := escanearTarea(r.pool.QueryRow(ctx, consulta, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	return tarea, err
}

// Listar consulta tareas aplicando filtros de estado, texto sin acentos, orden y paginacion.
func (r *TareaRepoPG) Listar(ctx context.Context, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error) {
	pagina := f.Pagina
	if pagina <= 0 {
		pagina = 1
	}
	limite := f.Limite
	if limite <= 0 {
		limite = 10
	}
	offset := (pagina - 1) * limite

	condiciones := make([]string, 0, 2)
	args := make([]any, 0, 2)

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

	var total int
	consultaTotal := "SELECT COUNT(*) FROM tareas" + whereSQL
	if err := r.pool.QueryRow(ctx, consultaTotal, args...).Scan(&total); err != nil {
		return domain.Pagina[domain.Tarea]{}, err
	}

	argsListado := append(append([]any(nil), args...), limite, offset)
	consultaListado := fmt.Sprintf(
		"SELECT id, titulo, descripcion, prioridad, completada, vence, creada, actualizada FROM tareas%s ORDER BY %s LIMIT $%d OFFSET $%d",
		whereSQL,
		clausulaOrden(f.Orden),
		len(args)+1,
		len(args)+2,
	)

	filas, err := r.pool.Query(ctx, consultaListado, argsListado...)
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
func (r *TareaRepoPG) Actualizar(ctx context.Context, t domain.Tarea) (domain.Tarea, error) {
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
		WHERE id = $1
		RETURNING id, titulo, descripcion, prioridad, completada, vence, creada, actualizada`

	tarea, err := escanearTarea(r.pool.QueryRow(ctx, consulta, t.ID, t.Titulo, t.Descripcion, string(t.Prioridad), t.Completada, vencePG))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	return tarea, err
}

// Eliminar borra una tarea por su identificador.
func (r *TareaRepoPG) Eliminar(ctx context.Context, id int64) error {
	const consulta = `DELETE FROM tareas WHERE id = $1`

	res, err := r.pool.Exec(ctx, consulta, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return domain.ErrNoEncontrado
	}
	return nil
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

