package limitador

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache"
	"github.com/redis/go-redis/v9"
)

// abrirRedisPruebas se conecta al Redis REAL de REDIS_URL_PRUEBAS. Como en el paso 3:
// si falta la variable la prueba se SALTA, y por eso se corre siempre con -v
// comprobando que no diga SKIP.
func abrirRedisPruebas(t *testing.T) (*Redis, *redis.Client, string) {
	t.Helper()
	url := os.Getenv("REDIS_URL_PRUEBAS")
	if url == "" {
		t.Skip("REDIS_URL_PRUEBAS no definida; omitiendo pruebas del limitador con Redis real")
	}
	cliente, err := cache.AbrirRedis(url)
	if err != nil {
		t.Fatalf("no se pudo abrir Redis de pruebas: %v", err)
	}
	// clave unica por prueba para no pisar otras ni datos reales
	clave := "prueba:" + strings.ReplaceAll(t.Name(), "/", "_")
	limpiar := func() { _ = cliente.Del(context.Background(), prefijoClave+clave).Err() }
	limpiar()
	t.Cleanup(func() { limpiar(); _ = cliente.Close() })
	return NuevoRedis(cliente), cliente, clave
}

func TestRedisCuentaFallosConVentanaReal(t *testing.T) {
	lim, cliente, clave := abrirRedisPruebas(t)
	ctx := context.Background()

	if n, restante, err := lim.Fallos(ctx, clave); err != nil || n != 0 || restante != 0 {
		t.Fatalf("clave nueva: n=%d restante=%v err=%v", n, restante, err)
	}
	for i := 0; i < 3; i++ {
		if err := lim.RegistrarFallo(ctx, clave, ventana); err != nil {
			t.Fatalf("RegistrarFallo: %v", err)
		}
	}
	n, restante, err := lim.Fallos(ctx, clave)
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v, se esperaba 3", n, err)
	}
	if restante <= ventana-5*time.Second || restante > ventana {
		t.Fatalf("restante = %v, se esperaba casi %v", restante, ventana)
	}
	// La clave NUNCA debe quedar sin caducidad: un contador eterno bloquearia al usuario para siempre.
	if ttl := cliente.PTTL(ctx, prefijoClave+clave).Val(); ttl <= 0 {
		t.Fatalf("la clave en Redis debe tener TTL positivo, tiene %v", ttl)
	}
}

func TestRedisLaVentanaNoSeExtiendeConNuevosFallos(t *testing.T) {
	lim, _, clave := abrirRedisPruebas(t)
	ctx := context.Background()
	_ = lim.RegistrarFallo(ctx, clave, 2*time.Second)
	_, antes, _ := lim.Fallos(ctx, clave)
	time.Sleep(300 * time.Millisecond)
	_ = lim.RegistrarFallo(ctx, clave, 2*time.Second)
	_, despues, _ := lim.Fallos(ctx, clave)
	if despues >= antes {
		t.Fatalf("el segundo fallo reinicio la ventana: antes=%v despues=%v", antes, despues)
	}
}

func TestRedisLaVentanaCaducaDeVerdad(t *testing.T) {
	lim, _, clave := abrirRedisPruebas(t)
	ctx := context.Background()
	_ = lim.RegistrarFallo(ctx, clave, 300*time.Millisecond)
	time.Sleep(450 * time.Millisecond)
	if n, restante, _ := lim.Fallos(ctx, clave); n != 0 || restante != 0 {
		t.Fatalf("Redis debio borrar el contador: n=%d restante=%v", n, restante)
	}
}

func TestRedisLimpiar(t *testing.T) {
	lim, _, clave := abrirRedisPruebas(t)
	ctx := context.Background()
	_ = lim.RegistrarFallo(ctx, clave, ventana)
	if err := lim.Limpiar(ctx, clave); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := lim.Fallos(ctx, clave); n != 0 {
		t.Fatalf("tras Limpiar quedan %d fallos", n)
	}
	if err := lim.Limpiar(ctx, clave); err != nil {
		t.Fatalf("limpiar dos veces no es un error: %v", err)
	}
}

func TestRedisCaidoDevuelveError(t *testing.T) {
	// Un Redis inalcanzable: la prueba NO necesita Redis real (puerto cerrado).
	cliente, err := cache.AbrirRedis("redis://127.0.0.1:1/0")
	if err != nil {
		t.Fatal(err)
	}
	defer cliente.Close()
	lim := NuevoRedis(cliente)
	if _, _, err := lim.Fallos(context.Background(), "k"); err == nil {
		t.Error("Fallos contra un Redis caido debe devolver error (para que ConRespaldo pueda degradar)")
	}
	if err := lim.RegistrarFallo(context.Background(), "k", ventana); err == nil {
		t.Error("RegistrarFallo contra un Redis caido debe devolver error")
	}
}
