package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
)

// Herencia del paso 3: si Redis esta caido cuando se escribe, la invalidacion
// falla y, al volver Redis, reaparece el resumen VIEJO. El servicio recuerda (en
// memoria) los usuarios cuya invalidacion fallo y, al siguiente resumen, lee de
// Postgres y sobrescribe la clave vieja. Estas pruebas fijan ese comportamiento.

func TestResumenTrasFalloDeInvalidacionNoSirveElDatoViejo(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	cache := nuevaCacheFalsa()
	svc := NuevoTareaService(repo, cache, ttlPrueba, nil)
	ctx := context.Background()

	// 1. El resumen se calcula y queda en cache: total 3.
	if res, _ := svc.Resumen(ctx, usuarioA); res.Total != 3 {
		t.Fatalf("total inicial esperado 3, obtenido %d", res.Total)
	}
	// 2. Redis "se cae": se escribe una tarea y la invalidacion falla. La clave vieja (total 3) sigue en Redis.
	cache.errInvalidar = errors.New("redis: connection refused")
	if _, err := svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "Escrita con Redis caido", Prioridad: "alta"}); err != nil {
		t.Fatal(err)
	}
	if cache.datos[usuarioA].Total != 3 {
		t.Fatalf("precondicion: la clave vieja debe seguir ahi, hay %+v", cache.datos[usuarioA])
	}
	if svc.ResumenesSospechosos() != 1 {
		t.Fatalf("debe constar 1 resumen sospechoso, constan %d", svc.ResumenesSospechosos())
	}
	// 3. Redis vuelve: la lectura NO debe servir el 3 viejo, sino el 4 real de Postgres.
	cache.errInvalidar = nil
	lecturasAntes := repo.llamadasResumen
	res, err := svc.Resumen(ctx, usuarioA)
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 4 {
		t.Fatalf("se sirvio el resumen OBSOLETO: total %d, se esperaba 4", res.Total)
	}
	if repo.llamadasResumen != lecturasAntes+1 {
		t.Fatalf("debio leer de Postgres exactamente una vez; lecturas nuevas: %d", repo.llamadasResumen-lecturasAntes)
	}
	// 4. La clave vieja quedo sobrescrita y la sospecha se levanto: la siguiente lectura ya es un acierto de cache.
	if cache.datos[usuarioA].Total != 4 {
		t.Fatalf("la cache debe quedar reparada con total 4, tiene %+v", cache.datos[usuarioA])
	}
	if svc.ResumenesSospechosos() != 0 {
		t.Fatalf("reparada la clave, no debe quedar sospecha: %d", svc.ResumenesSospechosos())
	}
	lecturas := repo.llamadasResumen
	if res, _ := svc.Resumen(ctx, usuarioA); res.Total != 4 || repo.llamadasResumen != lecturas {
		t.Fatalf("tras reparar, la cache vuelve a servir: total=%d lecturas nuevas=%d", res.Total, repo.llamadasResumen-lecturas)
	}
}

func TestSospechaNoAfectaAOtrosUsuarios(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	cache := nuevaCacheFalsa()
	svc := NuevoTareaService(repo, cache, ttlPrueba, nil)
	ctx := context.Background()

	_, _ = svc.Resumen(ctx, usuarioA)
	_, _ = svc.Resumen(ctx, usuarioB)
	cache.errInvalidar = errors.New("redis caido")
	_, _ = svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "Solo de A", Prioridad: "baja"})
	cache.errInvalidar = nil

	lecturas := repo.llamadasResumen
	if _, err := svc.Resumen(ctx, usuarioB); err != nil {
		t.Fatal(err)
	}
	if repo.llamadasResumen != lecturas {
		t.Fatalf("B no tiene sospecha: su resumen debe salir de la cache (lecturas nuevas: %d)", repo.llamadasResumen-lecturas)
	}
}

func TestSiRedisSigueCaidoLaSospechaSeMantiene(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	cache := nuevaCacheFalsa()
	svc := NuevoTareaService(repo, cache, ttlPrueba, nil)
	ctx := context.Background()

	_, _ = svc.Resumen(ctx, usuarioA)
	cache.errInvalidar = errors.New("redis caido")
	_, _ = svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "Otra", Prioridad: "baja"})
	// Redis sigue caido tambien al leer y al guardar: se contesta desde Postgres, pero la clave vieja NO se pudo reparar.
	cache.errObtener = errors.New("redis caido")
	cache.errGuardar = errors.New("redis caido")
	if res, err := svc.Resumen(ctx, usuarioA); err != nil || res.Total != 4 {
		t.Fatalf("con Redis caido se responde desde Postgres: res=%+v err=%v", res, err)
	}
	if svc.ResumenesSospechosos() != 1 {
		t.Fatalf("si no se pudo reparar la clave, la sospecha debe seguir: %d", svc.ResumenesSospechosos())
	}
}

func TestLaSospechaCaducaConElTTLPorqueLaClaveViejaYaNoExiste(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	cache := nuevaCacheFalsa()
	svc := NuevoTareaService(repo, cache, ttlPrueba, nil)
	ahora := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	svc.ahora = func() time.Time { return ahora }
	ctx := context.Background()

	cache.errInvalidar = errors.New("redis caido")
	_, _ = svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "Marca", Prioridad: "baja"})
	if svc.ResumenesSospechosos() != 1 {
		t.Fatalf("debe haber 1 sospechoso, hay %d", svc.ResumenesSospechosos())
	}
	// Una clave vieja vive, como mucho, un TTL. Pasado ese plazo ya no puede estar en Redis:
	// seguir marcandola sospechosa mantendria /salud en "degradado" para siempre.
	ahora = ahora.Add(ttlPrueba - time.Second)
	if svc.ResumenesSospechosos() != 1 {
		t.Fatalf("aun no vence el TTL: debe seguir 1, hay %d", svc.ResumenesSospechosos())
	}
	ahora = ahora.Add(2 * time.Second)
	if svc.ResumenesSospechosos() != 0 {
		t.Fatalf("vencido el TTL la sospecha debe desaparecer: %d", svc.ResumenesSospechosos())
	}
}

func TestSinCacheNuncaHaySospechas(t *testing.T) {
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo, nil, ttlPrueba, nil)
	_, _ = svc.Crear(context.Background(), usuarioA, EntradaCrearTarea{Titulo: "Sin redis", Prioridad: "baja"})
	if svc.ResumenesSospechosos() != 0 {
		t.Fatalf("sin cache no hay nada que sospechar: %d", svc.ResumenesSospechosos())
	}
}

func TestLaSospechaYSuReparacionSeRegistranConElRequestID(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	cache := nuevaCacheFalsa()
	var buf strings.Builder
	log := observabilidad.NuevoLogger(&buf, "json", -4)
	svc := NuevoTareaService(repo, cache, ttlPrueba, log)
	ctx := observabilidad.ConRequestID(context.Background(), "req-sospecha-1")

	_, _ = svc.Resumen(ctx, usuarioA)
	cache.errInvalidar = errors.New("redis: connection refused")
	_, _ = svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "Marca", Prioridad: "baja"})
	cache.errInvalidar = nil
	_, _ = svc.Resumen(ctx, usuarioA)

	lineas := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var aviso, reparacion string
	for _, l := range lineas {
		switch {
		case strings.Contains(l, `"level":"WARN"`) && strings.Contains(l, "invalidar"):
			aviso = l
		case strings.Contains(l, "reparad"):
			reparacion = l
		}
	}
	if aviso == "" || reparacion == "" {
		t.Fatalf("faltan el aviso de sospecha o el de reparacion en el log:\n%s", buf.String())
	}
	for _, l := range []string{aviso, reparacion} {
		if !strings.Contains(l, `"request_id":"req-sospecha-1"`) {
			t.Errorf("los avisos del servicio deben llevar el request_id de la peticion (usar *Context): %s", l)
		}
	}
	if !strings.Contains(aviso, `"cache_sospechosa":true`) {
		t.Errorf("el aviso debe decir cache_sospechosa=true: %s", aviso)
	}
}
