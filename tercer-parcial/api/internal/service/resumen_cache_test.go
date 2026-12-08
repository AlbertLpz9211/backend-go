package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// cacheFalsa es un doble en memoria del PUERTO CacheResumen. Permite inyectar
// fallos (como si Redis estuviera apagado) y contar cuantas veces se uso.
type cacheFalsa struct {
	datos        map[int64]domain.ResumenTareas
	ttlGuardado  time.Duration
	guardados    int
	invalidadas  []int64
	errObtener   error
	errGuardar   error
	errInvalidar error
}

func nuevaCacheFalsa() *cacheFalsa { return &cacheFalsa{datos: make(map[int64]domain.ResumenTareas)} }

func (c *cacheFalsa) Obtener(_ context.Context, usuarioID int64) (domain.ResumenTareas, bool, error) {
	if c.errObtener != nil {
		return domain.ResumenTareas{}, false, c.errObtener
	}
	r, ok := c.datos[usuarioID]
	return r, ok, nil
}

func (c *cacheFalsa) Guardar(_ context.Context, usuarioID int64, r domain.ResumenTareas, ttl time.Duration) error {
	if c.errGuardar != nil {
		return c.errGuardar
	}
	c.datos[usuarioID] = r
	c.ttlGuardado = ttl
	c.guardados++
	return nil
}

func (c *cacheFalsa) Invalidar(_ context.Context, usuarioID int64) error {
	c.invalidadas = append(c.invalidadas, usuarioID)
	if c.errInvalidar != nil {
		return c.errInvalidar
	}
	delete(c.datos, usuarioID)
	return nil
}

// registroEnMemoria devuelve un logger que escribe en un buffer para poder
// comprobar que los fallos de cache se REGISTRAN (no se tragan en silencio).
func registroEnMemoria() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

const (
	usuarioA  int64 = 11
	usuarioB  int64 = 22
	ttlPrueba       = 45 * time.Second
)

// sembrar crea 3 tareas de usuarioA: 1 completada, 1 pendiente vencida, 1 pendiente a futuro.
func sembrar(t *testing.T, repo *repoFalso) {
	t.Helper()
	ctx := context.Background()
	for _, tarea := range []domain.Tarea{
		{Titulo: "Hecha", Prioridad: domain.PrioridadBaja, Completada: true, Vence: punteroStr("2026-11-01")},
		{Titulo: "Vencida", Prioridad: domain.PrioridadAlta, Vence: punteroStr("2026-12-07")},
		{Titulo: "Futura", Prioridad: domain.PrioridadMedia, Vence: punteroStr("2026-12-30")},
	} {
		if _, err := repo.Crear(ctx, usuarioA, tarea); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResumenSinCacheLeeSiempreDelRepositorio(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	svc := NuevoTareaService(repo, nil, ttlPrueba, nil) // nil = API sin REDIS_URL

	for i := 0; i < 2; i++ {
		res, err := svc.Resumen(context.Background(), usuarioA)
		if err != nil {
			t.Fatal(err)
		}
		if res != (domain.ResumenTareas{Total: 3, Pendientes: 2, Completadas: 1, Vencidas: 1}) {
			t.Fatalf("resumen inesperado: %+v", res)
		}
	}
	if repo.llamadasResumen != 2 {
		t.Fatalf("sin cache cada llamada va al repositorio: esperadas 2, hubo %d", repo.llamadasResumen)
	}
}

func TestResumenFallaEnCacheLuegoAcierta(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	cache := nuevaCacheFalsa()
	svc := NuevoTareaService(repo, cache, ttlPrueba, nil)
	ctx := context.Background()
	esperado := domain.ResumenTareas{Total: 3, Pendientes: 2, Completadas: 1, Vencidas: 1}

	// 1.a llamada: la cache esta vacia (fallo) -> lee la base y la llena con el TTL configurado.
	res, err := svc.Resumen(ctx, usuarioA)
	if err != nil || res != esperado {
		t.Fatalf("primera llamada: res=%+v err=%v", res, err)
	}
	if repo.llamadasResumen != 1 || cache.guardados != 1 {
		t.Fatalf("tras el fallo se esperaba 1 lectura de BD y 1 guardado; BD=%d guardados=%d", repo.llamadasResumen, cache.guardados)
	}
	if cache.ttlGuardado != ttlPrueba {
		t.Fatalf("TTL guardado esperado %v, obtenido %v", ttlPrueba, cache.ttlGuardado)
	}

	// Se cambia la base POR FUERA del servicio (sin invalidar): si la 2.a respuesta
	// sale vieja, demuestra que realmente se sirvio desde la cache.
	if _, err := repo.Crear(ctx, usuarioA, domain.Tarea{Titulo: "Nueva por fuera", Prioridad: domain.PrioridadBaja}); err != nil {
		t.Fatal(err)
	}

	res, err = svc.Resumen(ctx, usuarioA)
	if err != nil || res != esperado {
		t.Fatalf("segunda llamada debe venir de la cache (dato anterior): res=%+v err=%v", res, err)
	}
	if repo.llamadasResumen != 1 {
		t.Fatalf("un acierto de cache NO debe consultar la BD; consultas=%d", repo.llamadasResumen)
	}
}

func TestResumenLaCacheEsPorUsuario(t *testing.T) {
	repo := nuevoRepoFalso()
	sembrar(t, repo) // 3 tareas de A; B no tiene ninguna
	cache := nuevaCacheFalsa()
	svc := NuevoTareaService(repo, cache, ttlPrueba, nil)
	ctx := context.Background()

	if _, err := svc.Resumen(ctx, usuarioA); err != nil {
		t.Fatal(err)
	}
	resB, err := svc.Resumen(ctx, usuarioB)
	if err != nil {
		t.Fatal(err)
	}
	if resB != (domain.ResumenTareas{}) {
		t.Fatalf("B no tiene tareas; recibio el resumen de A: %+v", resB)
	}
	if repo.llamadasResumen != 2 {
		t.Fatalf("B debe consultar su propio dato (2 consultas en total), hubo %d", repo.llamadasResumen)
	}
}

func TestResumenDegradaSiRedisFalla(t *testing.T) {
	casos := []struct {
		nombre string
		fallar func(c *cacheFalsa)
	}{
		{"falla la lectura", func(c *cacheFalsa) { c.errObtener = errors.New("redis: connection refused") }},
		{"falla la escritura", func(c *cacheFalsa) { c.errGuardar = errors.New("redis: timeout") }},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			repo := nuevoRepoFalso()
			sembrar(t, repo)
			cache := nuevaCacheFalsa()
			caso.fallar(cache)
			log, buf := registroEnMemoria()
			svc := NuevoTareaService(repo, cache, ttlPrueba, log)

			res, err := svc.Resumen(context.Background(), usuarioA)
			if err != nil {
				t.Fatalf("un fallo de la cache NO debe propagarse como error: %v", err)
			}
			if res != (domain.ResumenTareas{Total: 3, Pendientes: 2, Completadas: 1, Vencidas: 1}) {
				t.Fatalf("debe responder con los datos de la BD: %+v", res)
			}
			salida := buf.String()
			if !strings.Contains(salida, "level=WARN") || !strings.Contains(salida, "redis") {
				t.Fatalf("el fallo debe registrarse como WARN con la causa; log: %q", salida)
			}
		})
	}
}

func TestEscriturasInvalidanLaCacheDelUsuario(t *testing.T) {
	ctx := context.Background()
	escrituras := map[string]func(svc *TareaService, id int64) error{
		"Crear": func(svc *TareaService, _ int64) error {
			_, err := svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "Otra tarea", Prioridad: "baja"})
			return err
		},
		"Actualizar": func(svc *TareaService, id int64) error {
			_, err := svc.Actualizar(ctx, usuarioA, id, EntradaActualizarTarea{Titulo: "Editada", Prioridad: "alta"})
			return err
		},
		"ActualizarParcial": func(svc *TareaService, id int64) error {
			_, err := svc.ActualizarParcial(ctx, usuarioA, id, EntradaParcialTarea{Completada: punteroBool(true)})
			return err
		},
		"Eliminar": func(svc *TareaService, id int64) error {
			return svc.Eliminar(ctx, usuarioA, id)
		},
	}
	for nombre, escribir := range escrituras {
		t.Run(nombre, func(t *testing.T) {
			repo := nuevoRepoFalso()
			sembrar(t, repo)
			cache := nuevaCacheFalsa()
			cache.datos[usuarioA] = domain.ResumenTareas{Total: 99}
			cache.datos[usuarioB] = domain.ResumenTareas{Total: 7}
			svc := NuevoTareaService(repo, cache, ttlPrueba, nil)

			if err := escribir(svc, 1); err != nil {
				t.Fatalf("la escritura debio funcionar: %v", err)
			}
			if _, hay := cache.datos[usuarioA]; hay {
				t.Fatal("la cache del usuario que escribio debe invalidarse")
			}
			if cache.datos[usuarioB].Total != 7 {
				t.Fatal("la cache de OTRO usuario no debe tocarse")
			}
			if len(cache.invalidadas) != 1 || cache.invalidadas[0] != usuarioA {
				t.Fatalf("se esperaba exactamente una invalidacion del usuario %d, hubo %v", usuarioA, cache.invalidadas)
			}
		})
	}
}

func TestEscrituraFallidaNoInvalida(t *testing.T) {
	ctx := context.Background()
	repo := nuevoRepoFalso()
	sembrar(t, repo)
	cache := nuevaCacheFalsa()
	cache.datos[usuarioA] = domain.ResumenTareas{Total: 3}
	svc := NuevoTareaService(repo, cache, ttlPrueba, nil)

	// Validacion fallida, tarea inexistente y tarea ajena: ninguna cambia datos.
	_, _ = svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "x"})
	_, _ = svc.Actualizar(ctx, usuarioA, 999, EntradaActualizarTarea{Titulo: "Hola mundo", Prioridad: "alta"})
	_ = svc.Eliminar(ctx, usuarioB, 1) // la tarea 1 es de A

	if len(cache.invalidadas) != 0 {
		t.Fatalf("si nada cambio no hay por que invalidar; invalidaciones: %v", cache.invalidadas)
	}
	if _, hay := cache.datos[usuarioA]; !hay {
		t.Fatal("la cache de A debe seguir intacta")
	}
}

func TestFalloAlInvalidarNoRompeLaEscritura(t *testing.T) {
	repo := nuevoRepoFalso()
	cache := nuevaCacheFalsa()
	cache.errInvalidar = errors.New("redis: connection refused")
	log, buf := registroEnMemoria()
	svc := NuevoTareaService(repo, cache, ttlPrueba, log)

	creada, err := svc.Crear(context.Background(), usuarioA, EntradaCrearTarea{Titulo: "Se guarda igual", Prioridad: "media"})
	if err != nil {
		t.Fatalf("la tarea YA se guardo en Postgres; un fallo de Redis no debe convertirla en error: %v", err)
	}
	if creada.ID == 0 || len(repo.tareas) != 1 {
		t.Fatalf("la tarea debio persistirse: %+v", creada)
	}
	if !strings.Contains(buf.String(), "level=WARN") {
		t.Fatalf("el fallo de invalidacion debe registrarse; log: %q", buf.String())
	}
}

func TestElServicioPasaElUsuarioAlRepositorioEnTodasLasOperaciones(t *testing.T) {
	ctx := context.Background()
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo, nuevaCacheFalsa(), ttlPrueba, nil)
	const yo int64 = 77

	creada, err := svc.Crear(ctx, yo, EntradaCrearTarea{Titulo: "Mia", Prioridad: "media"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.Obtener(ctx, yo, creada.ID)
	_, _ = svc.Listar(ctx, yo, domain.FiltroTareas{})
	_, _ = svc.Actualizar(ctx, yo, creada.ID, EntradaActualizarTarea{Titulo: "Mia 2", Prioridad: "baja"})
	_, _ = svc.ActualizarParcial(ctx, yo, creada.ID, EntradaParcialTarea{Completada: punteroBool(true)})
	_, _ = svc.Resumen(ctx, yo)
	_ = svc.Eliminar(ctx, yo, creada.ID)

	if len(repo.usuariosVistos) < 8 {
		t.Fatalf("se esperaban al menos 8 llamadas al repositorio, hubo %d", len(repo.usuariosVistos))
	}
	for i, visto := range repo.usuariosVistos {
		if visto != yo {
			t.Fatalf("la llamada %d al repositorio uso el usuario %d en vez de %d", i, visto, yo)
		}
	}
	if repo.duenos[creada.ID] != 0 { // se elimino al final: ya no hay dueno registrado
		t.Fatal("la tarea debio eliminarse")
	}
}

func TestAislamientoEntreUsuariosEnElServicio(t *testing.T) {
	ctx := context.Background()
	repo := nuevoRepoFalso()
	svc := nuevoServicioSinCache(repo)

	deA, err := svc.Crear(ctx, usuarioA, EntradaCrearTarea{Titulo: "Secreta de A", Prioridad: "alta"})
	if err != nil {
		t.Fatal(err)
	}

	// Para B, la tarea de A es indistinguible de una inexistente: ErrNoEncontrado (404), no "prohibido" (403).
	if _, err := svc.Obtener(ctx, usuarioB, deA.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Errorf("Obtener ajena: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
	if _, err := svc.Actualizar(ctx, usuarioB, deA.ID, EntradaActualizarTarea{Titulo: "Hackeada", Prioridad: "baja"}); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Errorf("Actualizar ajena: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
	if _, err := svc.ActualizarParcial(ctx, usuarioB, deA.ID, EntradaParcialTarea{Completada: punteroBool(true)}); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Errorf("ActualizarParcial ajena: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
	if err := svc.Eliminar(ctx, usuarioB, deA.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Errorf("Eliminar ajena: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
	if pagina, _ := svc.Listar(ctx, usuarioB, domain.FiltroTareas{}); pagina.Total != 0 {
		t.Errorf("B no debe ver tareas de A en su lista; total=%d", pagina.Total)
	}

	// Y la tarea de A sigue intacta.
	intacta, err := svc.Obtener(ctx, usuarioA, deA.ID)
	if err != nil || intacta.Titulo != "Secreta de A" || intacta.Completada {
		t.Fatalf("la tarea de A no debio cambiar: %+v err=%v", intacta, err)
	}
}
