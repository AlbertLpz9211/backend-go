package service

// Benchmark de la sesion 23: el camino del resumen en el SERVICIO (patron cache-aside)
// con dobles en memoria, es decir, sin red: mide la logica (el mapa de "sospechosos"
// con su mutex, el reloj, el registro) y no a Redis ni a Postgres.
//
//	go test ./internal/service -run '^$' -bench . -benchmem -count 10

import (
	"context"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

var resumenGlobal domain.ResumenTareas

func BenchmarkResumenServicio(b *testing.B) {
	ctx := context.Background()

	b.Run("acierto_de_cache", func(b *testing.B) {
		repo := nuevoRepoFalso()
		cache := nuevaCacheFalsa()
		cache.datos[7] = domain.ResumenTareas{Total: 10000, Pendientes: 6000, Completadas: 4000, Vencidas: 120}
		svc := NuevoTareaService(repo, cache, time.Minute, nil)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			r, err := svc.Resumen(ctx, 7)
			if err != nil {
				b.Fatal(err)
			}
			resumenGlobal = r
		}
	})

	b.Run("fallo_de_cache_va_a_la_base", func(b *testing.B) {
		repo := nuevoRepoFalso()
		repo.tareas[1] = domain.Tarea{ID: 1, Titulo: "uno", Prioridad: domain.PrioridadAlta}
		repo.duenos[1] = 7
		cache := nuevaCacheFalsa()
		svc := NuevoTareaService(repo, cache, time.Minute, nil)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			delete(cache.datos, 7) // fuerza el fallo de cache en cada vuelta
			r, err := svc.Resumen(ctx, 7)
			if err != nil {
				b.Fatal(err)
			}
			resumenGlobal = r
		}
	})
}
