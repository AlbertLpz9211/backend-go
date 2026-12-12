// Package limitador cuenta intentos fallidos (para el limite de tasa del login).
//
// Hay dos implementaciones del puerto service.LimitadorIntentos:
//   - Redis:   el contador vive en Redis, asi que TODAS las replicas de la API lo
//     comparten (con --scale api=2, un atacante no gana intentos extra por repartirlos).
//   - Memoria: el contador vive en el proceso. Sirve cuando no hay Redis, pero cada
//     replica cuenta por su lado y un reinicio lo borra.
//
// ConRespaldo las combina: usa Redis y, si Redis falla, cae a memoria AVISANDO.
package limitador

import (
	"context"
	"sync"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
)

// Memoria cuenta fallos en un mapa protegido por un cerrojo.
type Memoria struct {
	mu     sync.Mutex
	reloj  func() time.Time // inyectable: las pruebas "viajan en el tiempo" sin dormir
	cuenta map[string]*contador
}

type contador struct {
	fallos int
	vence  time.Time // cuando se cierra la ventana (fija la primera vez)
}

// umbralLimpieza: a partir de cuantas claves se barren las vencidas. Sin esto, un
// atacante que pruebe miles de correos distintos haria crecer el mapa sin limite.
const umbralLimpieza = 10_000

// NuevoMemoria crea el limitador. `reloj` suele ser time.Now.
func NuevoMemoria(reloj func() time.Time) *Memoria {
	return &Memoria{reloj: reloj, cuenta: make(map[string]*contador)}
}

var _ service.LimitadorIntentos = (*Memoria)(nil)

// Fallos devuelve cuantos fallos hay vigentes y cuanto falta para que venza la ventana.
func (m *Memoria) Fallos(_ context.Context, clave string) (int, time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, hay := m.cuenta[clave]
	if !hay {
		return 0, 0, nil
	}
	restante := c.vence.Sub(m.reloj())
	if restante <= 0 { // ventana vencida: se borra y se parte de cero
		delete(m.cuenta, clave)
		return 0, 0, nil
	}
	return c.fallos, restante, nil
}

// RegistrarFallo suma un fallo. VENTANA FIJA: el primer fallo abre la ventana y los
// siguientes NO la extienden. Si cada fallo reiniciara el plazo, quien sigue
// intentando nunca saldria del bloqueo (y el Retry-After mentiria).
func (m *Memoria) RegistrarFallo(_ context.Context, clave string, ventana time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ahora := m.reloj()
	if len(m.cuenta) >= umbralLimpieza {
		for k, c := range m.cuenta {
			if !c.vence.After(ahora) {
				delete(m.cuenta, k)
			}
		}
	}
	c, hay := m.cuenta[clave]
	if !hay || !c.vence.After(ahora) {
		m.cuenta[clave] = &contador{fallos: 1, vence: ahora.Add(ventana)}
		return nil
	}
	c.fallos++
	return nil
}

// Limpiar olvida los fallos de la clave (tras un login exitoso).
func (m *Memoria) Limpiar(_ context.Context, clave string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.cuenta, clave)
	return nil
}
