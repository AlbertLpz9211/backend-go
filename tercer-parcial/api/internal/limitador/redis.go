package limitador

import (
	"context"
	"fmt"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"github.com/redis/go-redis/v9"
)

// prefijoClave agrupa en Redis todas las claves de este limitador.
const prefijoClave = "login:fallos:"

// Redis cuenta los fallos en Redis, compartidos entre todas las replicas.
type Redis struct {
	cliente *redis.Client
}

// NuevoRedis envuelve un cliente de Redis ya abierto (cache.AbrirRedis).
func NuevoRedis(cliente *redis.Client) *Redis { return &Redis{cliente: cliente} }

var _ service.LimitadorIntentos = (*Redis)(nil)

// scriptRegistrar suma un fallo y, SOLO si es el primero, fija la caducidad.
//
// Por que un script Lua y no dos comandos (INCR y luego PEXPIRE) desde Go: Redis
// ejecuta el script completo sin intercalar otros comandos (es atomico). Con dos
// comandos, si la API muere o la red se corta entre ellos, la clave quedaria SIN
// caducidad y el usuario bloqueado para siempre. Con el script, o se hacen las dos
// cosas o ninguna.
var scriptRegistrar = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return n
`)

// RegistrarFallo suma un fallo (ventana fija: solo el primero fija el plazo).
func (r *Redis) RegistrarFallo(ctx context.Context, clave string, ventana time.Duration) error {
	if err := scriptRegistrar.Run(ctx, r.cliente, []string{prefijoClave + clave}, ventana.Milliseconds()).Err(); err != nil {
		return fmt.Errorf("redis: registrar fallo de login: %w", err)
	}
	return nil
}

// Fallos lee el contador y el tiempo que le queda a la ventana.
func (r *Redis) Fallos(ctx context.Context, clave string) (int, time.Duration, error) {
	// Los dos comandos viajan juntos en una sola ida y vuelta (pipeline).
	pipe := r.cliente.Pipeline()
	get := pipe.Get(ctx, prefijoClave+clave)
	ttl := pipe.PTTL(ctx, prefijoClave+clave)
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return 0, 0, fmt.Errorf("redis: leer fallos de login: %w", err)
	}
	n, err := get.Int()
	if err == redis.Nil {
		return 0, 0, nil // no hay clave: sin fallos
	}
	if err != nil {
		return 0, 0, fmt.Errorf("redis: contador ilegible: %w", err)
	}
	restante := ttl.Val()
	if restante <= 0 { // clave sin caducidad o ya vencida: no se bloquea a nadie por un dato raro
		return 0, 0, nil
	}
	return n, restante, nil
}

// Limpiar borra el contador. Borrar una clave inexistente no es un error.
func (r *Redis) Limpiar(ctx context.Context, clave string) error {
	if err := r.cliente.Del(ctx, prefijoClave+clave).Err(); err != nil {
		return fmt.Errorf("redis: limpiar fallos de login: %w", err)
	}
	return nil
}
