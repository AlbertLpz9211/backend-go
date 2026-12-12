// Package cache contiene el adaptador de Redis para el resumen de tareas.
// Implementa el puerto service.CacheResumen.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/redis/go-redis/v9"
)

// Tiempos maximos de red hacia Redis. Son CORTOS a proposito: si Redis se cae, lo
// peor que debe pasarle a una peticion es esperar medio segundo antes de leer de
// Postgres. Con los valores por omision de la libreria (5 s, y 3 reintentos)
// una caida de Redis volveria lenta TODA la API.
const tiempoMaxRedis = 500 * time.Millisecond

// ResumenRedis guarda el resumen de cada usuario como un JSON bajo la clave
// "tareas:resumen:<usuario_id>", con caducidad (TTL).
type ResumenRedis struct {
	cliente *redis.Client
}

// AbrirRedis crea el cliente a partir de una URL como redis://host:6379/0
// (o rediss:// para TLS, como pide Upstash). NO se conecta todavia: la conexion se
// abre al primer comando. Asi la API puede arrancar aunque Redis este apagado.
func AbrirRedis(url string) (*redis.Client, error) {
	opciones, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("REDIS_URL no es una URL de Redis valida: %w", err)
	}
	if opciones.DialTimeout == 0 {
		opciones.DialTimeout = tiempoMaxRedis
	}
	if opciones.ReadTimeout == 0 {
		opciones.ReadTimeout = tiempoMaxRedis
	}
	if opciones.WriteTimeout == 0 {
		opciones.WriteTimeout = tiempoMaxRedis
	}
	// -1 desactiva los reintentos internos: ante un fallo se responde YA desde
	// Postgres en lugar de insistir contra un Redis caido.
	opciones.MaxRetries = -1
	// Igual con la conexion: por omision el pool intenta marcar 5 veces con pausas
	// (~400 ms perdidos en CADA peticion mientras Redis esta caido). Un solo intento basta.
	opciones.DialerRetries = 1
	return redis.NewClient(opciones), nil
}

// NuevoResumenRedis envuelve un cliente de Redis ya abierto.
func NuevoResumenRedis(cliente *redis.Client) *ResumenRedis {
	return &ResumenRedis{cliente: cliente}
}

// clave construye la clave de Redis. Llevar el id del usuario en la clave es lo
// que impide que un usuario reciba el resumen de otro.
func clave(usuarioID int64) string {
	return fmt.Sprintf("tareas:resumen:%d", usuarioID)
}

// Obtener lee el resumen. Devuelve (_, false, nil) si no hay dato (un "fallo de
// cache", situacion normal) y un error solo si Redis no responde o el valor esta corrupto.
func (c *ResumenRedis) Obtener(ctx context.Context, usuarioID int64) (domain.ResumenTareas, bool, error) {
	bruto, err := c.cliente.Get(ctx, clave(usuarioID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return domain.ResumenTareas{}, false, nil // no hay dato: no es un error
	}
	if err != nil {
		return domain.ResumenTareas{}, false, fmt.Errorf("redis GET: %w", err)
	}

	var resumen domain.ResumenTareas
	if err := json.Unmarshal(bruto, &resumen); err != nil {
		// Valor corrupto: se informa como error para que el servicio lo trate como
		// fallo de cache y lo sobrescriba con un dato bueno.
		return domain.ResumenTareas{}, false, fmt.Errorf("valor de cache corrupto en %s: %w", clave(usuarioID), err)
	}
	return resumen, true, nil
}

// Guardar escribe el resumen con caducidad. Exige un TTL positivo: en Redis, un
// TTL de 0 significa "sin caducidad", y un resumen que nunca caduca quedaria
// desactualizado para siempre si alguna invalidacion llegara a fallar.
func (c *ResumenRedis) Guardar(ctx context.Context, usuarioID int64, r domain.ResumenTareas, ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("el TTL del resumen en cache debe ser mayor que cero")
	}
	bruto, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := c.cliente.Set(ctx, clave(usuarioID), bruto, ttl).Err(); err != nil {
		return fmt.Errorf("redis SET: %w", err)
	}
	return nil
}

// Invalidar borra la clave del usuario. Borrar una clave inexistente no es un error.
func (c *ResumenRedis) Invalidar(ctx context.Context, usuarioID int64) error {
	if err := c.cliente.Del(ctx, clave(usuarioID)).Err(); err != nil {
		return fmt.Errorf("redis DEL: %w", err)
	}
	return nil
}

// Sonda comprueba que Redis responde (PING). La usa /salud.
func (c *ResumenRedis) Sonda(ctx context.Context) error {
	return c.cliente.Ping(ctx).Err()
}
