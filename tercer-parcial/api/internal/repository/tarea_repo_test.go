package repository

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

func abrirBasePruebas(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("DATABASE_URL_PRUEBAS")
	if dsn == "" {
		t.Skip("DATABASE_URL_PRUEBAS no definida; omitiendo pruebas de repositorio")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("error conectando a base de pruebas: %v", err)
	}

	limpiarEsquema(t, pool)
	aplicarMigracion(t, pool, "000001_tareas.up.sql")
	aplicarMigracion(t, pool, "000002_usuarios.up.sql")

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS tareas CASCADE")
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS usuarios CASCADE")
		pool.Close()
	})

	return pool
}

// limpiarEsquema deja la base de pruebas vacia: cada prueba arranca desde cero.
func limpiarEsquema(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, tabla := range []string{"tareas", "usuarios"} {
		if _, err := pool.Exec(context.Background(), "DROP TABLE IF EXISTS "+tabla+" CASCADE"); err != nil {
			pool.Close()
			t.Fatalf("error limpiando la tabla %s: %v", tabla, err)
		}
	}
}

// aplicarMigracion ejecuta un archivo REAL de migraciones/: asi se prueba el SQL
// que de verdad se despliega, no una copia.
func aplicarMigracion(t *testing.T, pool *pgxpool.Pool, archivo string) {
	t.Helper()
	sqlBytes, err := os.ReadFile("../../migraciones/" + archivo)
	if err != nil {
		t.Fatalf("error leyendo migracion %s: %v", archivo, err)
	}
	if _, err := pool.Exec(context.Background(), string(sqlBytes)); err != nil {
		t.Fatalf("error aplicando migracion %s: %v", archivo, err)
	}
}

// crearUsuarioDirecto inserta un usuario con SQL y devuelve su id (sin pasar por el repositorio de usuarios).
func crearUsuarioDirecto(t *testing.T, pool *pgxpool.Pool, correo string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(),
		`INSERT INTO usuarios (nombre, correo, hash_contrasena) VALUES ($1, $2, 'hash') RETURNING id`,
		"Usuario "+correo, correo).Scan(&id)
	if err != nil {
		t.Fatalf("error creando usuario de prueba: %v", err)
	}
	return id
}

func punteroFecha(s string) *string {
	return &s
}

func TestRepoPGCRUD(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoTareaRepoPG(pool)
	ctx := context.Background()
	uid := crearUsuarioDirecto(t, pool, "dueno@ung.mx")

	creada, err := repo.Crear(ctx, uid, domain.Tarea{
		Titulo:      "Primera tarea SQL",
		Descripcion: "Detalle en Postgres",
		Prioridad:   domain.PrioridadAlta,
		Completada:  false,
		Vence:       punteroFecha("2026-12-20"),
	})
	if err != nil {
		t.Fatalf("error al crear tarea: %v", err)
	}
	if creada.ID <= 0 {
		t.Fatalf("ID positivo esperado, obtenido %d", creada.ID)
	}
	if creada.Creada.IsZero() || creada.Actualizada.IsZero() {
		t.Fatal("se esperaban marcas temporales creada y actualizada")
	}
	if creada.Vence == nil || *creada.Vence != "2026-12-20" {
		t.Fatalf("vence esperado 2026-12-20, obtenido %v", creada.Vence)
	}

	obtenida, err := repo.Obtener(ctx, uid, creada.ID)
	if err != nil {
		t.Fatalf("error al obtener tarea: %v", err)
	}
	if obtenida.Titulo != "Primera tarea SQL" || obtenida.Prioridad != domain.PrioridadAlta {
		t.Fatalf("tarea obtenida inesperada: %+v", obtenida)
	}

	if _, err := repo.Obtener(ctx, uid, 999999); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado para id inexistente, se obtuvo %v", err)
	}

	actualizada, err := repo.Actualizar(ctx, uid, domain.Tarea{
		ID:          creada.ID,
		Titulo:      "Tarea actualizada SQL",
		Descripcion: "Nuevo detalle",
		Prioridad:   domain.PrioridadBaja,
		Completada:  true,
		Vence:       nil,
	})
	if err != nil {
		t.Fatalf("error al actualizar tarea: %v", err)
	}
	if actualizada.Titulo != "Tarea actualizada SQL" || !actualizada.Completada || actualizada.Vence != nil {
		t.Fatalf("tarea actualizada inesperada: %+v", actualizada)
	}

	if _, err := repo.Actualizar(ctx, uid, domain.Tarea{ID: 999999, Titulo: "Inexistente", Prioridad: "media"}); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado al actualizar inexistente, se obtuvo %v", err)
	}

	if err := repo.Eliminar(ctx, uid, creada.ID); err != nil {
		t.Fatalf("error al eliminar tarea: %v", err)
	}
	if _, err := repo.Obtener(ctx, uid, creada.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado tras eliminar, se obtuvo %v", err)
	}
	if err := repo.Eliminar(ctx, uid, creada.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado al eliminar dos veces, se obtuvo %v", err)
	}
}

func TestRepoPGListarFiltrosOrdenYPaginacion(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoTareaRepoPG(pool)
	ctx := context.Background()
	uid := crearUsuarioDirecto(t, pool, "dueno@ung.mx")

	entradas := []domain.Tarea{
		{Titulo: "Reunión matinal", Descripcion: "Equipo backend", Prioridad: domain.PrioridadBaja, Completada: false, Vence: punteroFecha("2026-12-15")},
		{Titulo: "Diseñar API", Descripcion: "Contratos REST", Prioridad: domain.PrioridadAlta, Completada: false, Vence: punteroFecha("2026-12-05")},
		{Titulo: "Documentar guía", Descripcion: "Reunion con alumnos", Prioridad: domain.PrioridadMedia, Completada: true, Vence: nil},
	}
	for _, item := range entradas {
		if _, err := repo.Crear(ctx, uid, item); err != nil {
			t.Fatalf("error sembrando tarea %q: %v", item.Titulo, err)
		}
	}

	estadoPend := domain.EstadoPendiente
	pagina, err := repo.Listar(ctx, uid, domain.FiltroTareas{
		Estado: &estadoPend,
		Texto:  "reunion",
		Orden:  domain.OrdenTituloAsc,
		Pagina: 1,
		Limite: 10,
	})
	if err != nil {
		t.Fatalf("error al listar con filtros: %v", err)
	}
	if pagina.Total != 1 || len(pagina.Datos) != 1 || pagina.Datos[0].Titulo != "Reunión matinal" {
		t.Fatalf("resultado de busqueda sin acentos inesperado: %+v", pagina)
	}

	pagOrden, err := repo.Listar(ctx, uid, domain.FiltroTareas{
		Orden:  domain.OrdenPrioridadDesc,
		Pagina: 1,
		Limite: 2,
	})
	if err != nil {
		t.Fatalf("error al listar ordenado por prioridad: %v", err)
	}
	if pagOrden.Total != 3 || len(pagOrden.Datos) != 2 {
		t.Fatalf("paginacion inesperada: %+v", pagOrden)
	}
	if pagOrden.Datos[0].Titulo != "Diseñar API" || pagOrden.Datos[1].Titulo != "Documentar guía" {
		t.Fatalf("orden -prioridad inesperado: %+v", pagOrden.Datos)
	}
}
