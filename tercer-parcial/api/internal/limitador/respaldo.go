package limitador

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
)

// conRespaldo usa un limitador principal (Redis) y, si falla, uno de respaldo (memoria).
type conRespaldo struct {
	principal service.LimitadorIntentos
	respaldo  service.LimitadorIntentos
	log       *slog.Logger
	degradado atomic.Bool // true mientras se esta usando el respaldo
}

// ConRespaldo combina dos limitadores: el principal manda; si da error se usa el
// respaldo y SE DICE en el log (una sola vez al degradar y una al recuperar, no en
// cada intento: un Redis caido llenaria el log de ruido).
//
// Por que degradar a memoria en lugar de dejar de limitar: sin limite, Redis caido
// seria la puerta abierta para adivinar contrasenas. En memoria el limite sigue
// vivo, aunque mas flojo: cada replica cuenta por su lado.
func ConRespaldo(principal, respaldo service.LimitadorIntentos, log *slog.Logger) service.LimitadorIntentos {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &conRespaldo{principal: principal, respaldo: respaldo, log: log}
}

// alFallar y alRecuperar anotan el cambio de estado y lo registran solo al cambiar.
func (c *conRespaldo) alFallar(ctx context.Context, err error) {
	if c.degradado.CompareAndSwap(false, true) {
		c.log.WarnContext(ctx, "limite de tasa del login degradado a memoria local: el contador deja de compartirse entre replicas y se pierde al reiniciar",
			"error", err)
	}
}

func (c *conRespaldo) alRecuperar(ctx context.Context) {
	if c.degradado.CompareAndSwap(true, false) {
		c.log.InfoContext(ctx, "limite de tasa del login recuperado: vuelve a usarse el contador compartido")
	}
}

func (c *conRespaldo) Fallos(ctx context.Context, clave string) (int, time.Duration, error) {
	n, restante, err := c.principal.Fallos(ctx, clave)
	if err != nil {
		c.alFallar(ctx, err)
		return c.respaldo.Fallos(ctx, clave)
	}
	c.alRecuperar(ctx)
	return n, restante, nil
}

func (c *conRespaldo) RegistrarFallo(ctx context.Context, clave string, ventana time.Duration) error {
	if err := c.principal.RegistrarFallo(ctx, clave, ventana); err != nil {
		c.alFallar(ctx, err)
		return c.respaldo.RegistrarFallo(ctx, clave, ventana)
	}
	c.alRecuperar(ctx)
	return nil
}

// Limpiar actua sobre AMBOS: si hubo un periodo degradado, parte de los fallos
// quedaron en memoria y un login exitoso debe borrarlos tambien.
func (c *conRespaldo) Limpiar(ctx context.Context, clave string) error {
	_ = c.respaldo.Limpiar(ctx, clave)
	if err := c.principal.Limpiar(ctx, clave); err != nil {
		c.alFallar(ctx, err)
		return nil // el respaldo ya se limpio: el usuario no debe ver un error por esto
	}
	c.alRecuperar(ctx)
	return nil
}
