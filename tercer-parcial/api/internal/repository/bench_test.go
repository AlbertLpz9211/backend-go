package repository

// Benchmarks de la sesion 23. Se corren con:
//
//	go test ./internal/repository -run '^$' -bench . -benchmem -count 10
//
//	-run '^$'    no corre ninguna prueba normal (solo los benchmarks)
//	-bench .     corre todos los benchmarks (el punto es una expresion regular)
//	-benchmem    agrega "B/op" (bytes pedidos por operacion) y "allocs/op" (cuantas veces
//	             se pidio memoria al recolector): menos asignaciones = menos trabajo del GC
//	-count 10    repite todo 10 veces: benchstat necesita varias muestras para decir si
//	             una diferencia es real o ruido

import (
	"context"
	"os"
	"testing"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

// resultadoGlobal evita que el compilador descarte el calculo del benchmark por
// "no usarse" (optimizacion de codigo muerto): se asigna aqui el resultado.
var resultadoGlobal consultasListado

// BenchmarkConstruirConsultasListado mide el ARMADO del SQL del listado (sin base de
// datos): concatenar condiciones, normalizar el texto sin acentos, escapar el LIKE.
func BenchmarkConstruirConsultasListado(b *testing.B) {
	pendiente := domain.EstadoPendiente
	casos := []struct {
		nombre string
		filtro domain.FiltroTareas
	}{
		{"sin_filtros", domain.FiltroTareas{Pagina: 1, Limite: 20, Orden: domain.OrdenCreadaDesc}},
		{"estado_orden_pagina", domain.FiltroTareas{Estado: &pendiente, Pagina: 30, Limite: 20, Orden: domain.OrdenPrioridadDesc}},
		{"con_texto_acentuado", domain.FiltroTareas{Texto: "Presentación Árbol_100%", Pagina: 1, Limite: 20, Orden: domain.OrdenCreadaDesc}},
	}
	for _, c := range casos {
		b.Run(c.nombre, func(b *testing.B) {
			b.ReportAllocs()
			// b.N lo decide Go: sube hasta que la medicion dura lo suficiente para ser estable.
			for i := 0; i < b.N; i++ {
				resultadoGlobal = construirConsultasListado(14, c.filtro)
			}
		})
	}
}

// abrirBaseBench conecta a la base de pruebas y la deja con el esquema y 10 000 tareas
// de UN usuario (el mismo tamaño por usuario que la prueba de carga).
// Se salta sola si DATABASE_URL_PRUEBAS no esta definida.
func abrirBaseBench(b *testing.B) (*pgxpool.Pool, int64) {
	b.Helper()
	dsn := os.Getenv("DATABASE_URL_PRUEBAS")
	if dsn == "" {
		b.Skip("DATABASE_URL_PRUEBAS no definida; omitiendo benchmark con Postgres")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		b.Fatalf("conectando: %v", err)
	}
	b.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS tareas CASCADE")
		_, _ = pool.Exec(context.Background(), "DROP TABLE IF EXISTS usuarios CASCADE")
		pool.Close()
	})
	for _, t := range []string{"tareas", "usuarios"} {
		if _, err := pool.Exec(ctx, "DROP TABLE IF EXISTS "+t+" CASCADE"); err != nil {
			b.Fatalf("limpiando %s: %v", t, err)
		}
	}
	for _, m := range []string{"000001_tareas.up.sql", "000002_usuarios.up.sql"} {
		sqlBytes, err := os.ReadFile("../../migraciones/" + m)
		if err != nil {
			b.Fatalf("leyendo %s: %v", m, err)
		}
		if _, err := pool.Exec(ctx, string(sqlBytes)); err != nil {
			b.Fatalf("aplicando %s: %v", m, err)
		}
	}
	var uid int64
	if err := pool.QueryRow(ctx, `INSERT INTO usuarios (nombre, correo, hash_contrasena) VALUES ('b', 'b@b.mx', 'x') RETURNING id`).Scan(&uid); err != nil {
		b.Fatalf("usuario: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO tareas (usuario_id, titulo, descripcion, completada, vence)
		SELECT $1, 'Tarea ' || i, '', (i % 10) < 4,
		       CASE WHEN i % 5 = 0 THEN NULL ELSE CURRENT_DATE + ((i % 120) - 60) END
		FROM generate_series(1, 10000) AS i`, uid)
	if err != nil {
		b.Fatalf("tareas: %v", err)
	}
	if _, err := pool.Exec(ctx, "ANALYZE tareas"); err != nil {
		b.Fatalf("analyze: %v", err)
	}
	return pool, uid
}

// BenchmarkResumenPostgres compara dos formas de calcular el resumen de un usuario con
// 10 000 tareas: la del repositorio (UNA consulta con FILTER, un solo recorrido) contra
// la ingenua (cuatro COUNT, cuatro viajes y cuatro recorridos). El comentario de
// TareaRepoPG.Resumen afirma que la primera es mejor: aqui se comprueba con numeros.
func BenchmarkResumenPostgres(b *testing.B) {
	pool, uid := abrirBaseBench(b)
	ctx := context.Background()

	b.Run("una_consulta_FILTER", func(b *testing.B) {
		repo := NuevoTareaRepoPG(pool)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := repo.Resumen(ctx, uid); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("cuatro_COUNT", func(b *testing.B) {
		consultas := []string{
			`SELECT COUNT(*) FROM tareas WHERE usuario_id = $1`,
			`SELECT COUNT(*) FROM tareas WHERE usuario_id = $1 AND NOT completada`,
			`SELECT COUNT(*) FROM tareas WHERE usuario_id = $1 AND completada`,
			`SELECT COUNT(*) FROM tareas WHERE usuario_id = $1 AND NOT completada AND vence < CURRENT_DATE`,
		}
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			var res domain.ResumenTareas
			destinos := []*int{&res.Total, &res.Pendientes, &res.Completadas, &res.Vencidas}
			for j, q := range consultas {
				if err := pool.QueryRow(ctx, q, uid).Scan(destinos[j]); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}
