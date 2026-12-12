package cache

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/redis/go-redis/v9"
)

// Ids de usuario reservados para estas pruebas, para no pisar datos reales.
const (
	usuarioA int64 = 9001
	usuarioB int64 = 9002
)

// abrirRedisPruebas se conecta al Redis REAL indicado en REDIS_URL_PRUEBAS y se
// salta la prueba si la variable no existe. OJO: al saltarse, `go test` igual
// imprime ok; por eso siempre se corre con -v y se revisa que NO diga SKIP.
func abrirRedisPruebas(t *testing.T) (*ResumenRedis, *redis.Client) {
	t.Helper()
	url := os.Getenv("REDIS_URL_PRUEBAS")
	if url == "" {
		t.Skip("REDIS_URL_PRUEBAS no definida; omitiendo pruebas de cache con Redis real")
	}
	cliente, err := AbrirRedis(url)
	if err != nil {
		t.Fatalf("no se pudo abrir Redis de pruebas: %v", err)
	}
	limpiar := func() {
		_ = cliente.Del(context.Background(), "tareas:resumen:9001", "tareas:resumen:9002").Err()
	}
	limpiar()
	t.Cleanup(func() { limpiar(); _ = cliente.Close() })
	return NuevoResumenRedis(cliente), cliente
}

func TestResumenRedisGuardarYObtener(t *testing.T) {
	cache, cliente := abrirRedisPruebas(t)
	ctx := context.Background()
	resumen := domain.ResumenTareas{Total: 25, Pendientes: 14, Completadas: 11, Vencidas: 3}

	if err := cache.Guardar(ctx, usuarioA, resumen, time.Minute); err != nil {
		t.Fatalf("Guardar fallo: %v", err)
	}

	obtenido, hay, err := cache.Obtener(ctx, usuarioA)
	if err != nil || !hay {
		t.Fatalf("Obtener debe encontrar el dato: hay=%v err=%v", hay, err)
	}
	if obtenido != resumen {
		t.Fatalf("resumen obtenido %+v, esperado %+v", obtenido, resumen)
	}

	// La clave tiene el formato documentado y el valor es el JSON del contrato.
	bruto, err := cliente.Get(ctx, "tareas:resumen:9001").Result()
	if err != nil {
		t.Fatalf("la clave tareas:resumen:9001 debe existir en Redis: %v", err)
	}
	var plano map[string]int
	if err := json.Unmarshal([]byte(bruto), &plano); err != nil {
		t.Fatalf("el valor guardado debe ser JSON: %v (%s)", err, bruto)
	}
	if plano["total"] != 25 || plano["pendientes"] != 14 || plano["completadas"] != 11 || plano["vencidas"] != 3 {
		t.Fatalf("JSON guardado inesperado: %s", bruto)
	}
}

func TestResumenRedisFalloDeCacheEsAusenciaSinError(t *testing.T) {
	cache, _ := abrirRedisPruebas(t)

	resumen, hay, err := cache.Obtener(context.Background(), usuarioA)
	if err != nil {
		t.Fatalf("una clave inexistente NO es un error: %v", err)
	}
	if hay || resumen != (domain.ResumenTareas{}) {
		t.Fatalf("se esperaba (vacio, false); se obtuvo (%+v, %v)", resumen, hay)
	}
}

func TestResumenRedisTTLConfigurado(t *testing.T) {
	cache, cliente := abrirRedisPruebas(t)
	ctx := context.Background()

	if err := cache.Guardar(ctx, usuarioA, domain.ResumenTareas{Total: 1}, 60*time.Second); err != nil {
		t.Fatal(err)
	}
	ttl, err := cliente.TTL(ctx, "tareas:resumen:9001").Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 55*time.Second || ttl > 60*time.Second {
		t.Fatalf("TTL esperado entre 55s y 60s, obtenido %v", ttl)
	}
}

func TestResumenRedisExpiraDeVerdad(t *testing.T) {
	cache, _ := abrirRedisPruebas(t)
	ctx := context.Background()

	if err := cache.Guardar(ctx, usuarioA, domain.ResumenTareas{Total: 9}, 150*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, hay, _ := cache.Obtener(ctx, usuarioA); !hay {
		t.Fatal("recien guardado debe estar disponible")
	}
	time.Sleep(400 * time.Millisecond)
	if _, hay, err := cache.Obtener(ctx, usuarioA); hay || err != nil {
		t.Fatalf("tras el TTL el dato debe haber desaparecido: hay=%v err=%v", hay, err)
	}
}

func TestResumenRedisCadaUsuarioTieneSuClave(t *testing.T) {
	cache, _ := abrirRedisPruebas(t)
	ctx := context.Background()
	a := domain.ResumenTareas{Total: 3, Pendientes: 3}
	b := domain.ResumenTareas{Total: 100, Completadas: 100}

	_ = cache.Guardar(ctx, usuarioA, a, time.Minute)
	_ = cache.Guardar(ctx, usuarioB, b, time.Minute)

	if got, _, _ := cache.Obtener(ctx, usuarioA); got != a {
		t.Fatalf("usuario A obtuvo %+v, esperado %+v", got, a)
	}
	if got, _, _ := cache.Obtener(ctx, usuarioB); got != b {
		t.Fatalf("usuario B obtuvo %+v, esperado %+v", got, b)
	}
}

func TestResumenRedisInvalidarSoloBorraAlUsuario(t *testing.T) {
	cache, _ := abrirRedisPruebas(t)
	ctx := context.Background()
	_ = cache.Guardar(ctx, usuarioA, domain.ResumenTareas{Total: 1}, time.Minute)
	_ = cache.Guardar(ctx, usuarioB, domain.ResumenTareas{Total: 2}, time.Minute)

	if err := cache.Invalidar(ctx, usuarioA); err != nil {
		t.Fatalf("Invalidar fallo: %v", err)
	}
	if _, hay, _ := cache.Obtener(ctx, usuarioA); hay {
		t.Fatal("la clave del usuario A debio borrarse")
	}
	if _, hay, _ := cache.Obtener(ctx, usuarioB); !hay {
		t.Fatal("la clave del usuario B NO debio tocarse")
	}
	// Invalidar algo que no existe no es un error.
	if err := cache.Invalidar(ctx, usuarioA); err != nil {
		t.Fatalf("invalidar una clave inexistente no debe fallar: %v", err)
	}
}

func TestResumenRedisValorCorruptoDaError(t *testing.T) {
	cache, cliente := abrirRedisPruebas(t)
	ctx := context.Background()
	if err := cliente.Set(ctx, "tareas:resumen:9001", "esto no es json", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}

	if _, hay, err := cache.Obtener(ctx, usuarioA); err == nil || hay {
		t.Fatalf("un valor corrupto debe dar error y no contar como acierto: hay=%v err=%v", hay, err)
	}
}

func TestResumenRedisSonda(t *testing.T) {
	cache, _ := abrirRedisPruebas(t)
	if err := cache.Sonda(context.Background()); err != nil {
		t.Fatalf("Redis arriba: la sonda debe dar nil, dio %v", err)
	}
}

// --- Pruebas que NO necesitan Redis ---

func TestResumenRedisGuardarExigeTTLPositivo(t *testing.T) {
	// Sin conectar a nada: la regla se comprueba antes de hablar con Redis. Un
	// resumen sin caducidad quedaria desactualizado para siempre.
	cliente, err := AbrirRedis("redis://127.0.0.1:1/0")
	if err != nil {
		t.Fatal(err)
	}
	defer cliente.Close()
	cache := NuevoResumenRedis(cliente)

	for _, ttl := range []time.Duration{0, -time.Second} {
		if err := cache.Guardar(context.Background(), usuarioA, domain.ResumenTareas{}, ttl); err == nil {
			t.Fatalf("Guardar con ttl=%v debe dar error", ttl)
		}
	}
}

func TestResumenRedisInalcanzableDaErrorRapido(t *testing.T) {
	// El puerto 1 no tiene a nadie escuchando: simula "Redis apagado".
	cliente, err := AbrirRedis("redis://127.0.0.1:1/0")
	if err != nil {
		t.Fatalf("abrir no debe conectar todavia ni fallar: %v", err)
	}
	defer cliente.Close()
	cache := NuevoResumenRedis(cliente)
	ctx := context.Background()

	inicio := time.Now()
	if _, _, err := cache.Obtener(ctx, usuarioA); err == nil {
		t.Error("Obtener con Redis apagado debe devolver error (el servicio lo degrada)")
	}
	if err := cache.Guardar(ctx, usuarioA, domain.ResumenTareas{}, time.Minute); err == nil {
		t.Error("Guardar con Redis apagado debe devolver error")
	}
	if err := cache.Invalidar(ctx, usuarioA); err == nil {
		t.Error("Invalidar con Redis apagado debe devolver error")
	}
	if err := cache.Sonda(ctx); err == nil {
		t.Error("Sonda con Redis apagado debe devolver error")
	}
	// Lo importante para la degradacion: fallar RAPIDO, no colgar la peticion.
	if transcurrido := time.Since(inicio); transcurrido > 4*time.Second {
		t.Fatalf("las 4 operaciones tardaron %v; con Redis apagado deben fallar en pocos segundos", transcurrido)
	}
}

func TestAbrirRedisURLInvalida(t *testing.T) {
	for _, url := range []string{"", "no-es-una-url", "http://localhost:6379"} {
		if cliente, err := AbrirRedis(url); err == nil {
			_ = cliente.Close()
			t.Errorf("AbrirRedis(%q) debe dar error", url)
		}
	}
}
