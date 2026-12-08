package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"sort"
	"sync"
	"time"
)

// plazoSaludPorOmision es lo maximo que /salud espera a CADA componente si
// SALUD_TIMEOUT no dice otra cosa.
//
// POR QUE HAY PLAZO: cuando la base se cuelga (no cae: se queda sin responder), una
// consulta sin limite espera para siempre y el chequeo de salud se cuelga CON ella:
// el balanceador no recibe ni un 503, solo silencio, y no sabe que debe sacar la
// instancia. Con plazo, a los 2 s la sonda se rinde y /salud contesta "bd":"error".
const plazoSaludPorOmision = 2 * time.Second

// manejadorVivo responde "el proceso respira". NO toca ninguna dependencia, a proposito.
//
// VIVO vs. LISTO (liveness vs. readiness): son dos preguntas distintas del
// orquestador. "¿Estas vivo?" si falla, REINICIA el proceso. "¿Estas listo?" si
// falla, solo deja de enviarle trafico. Si /salud/vivo consultara la base, una base
// lenta haria que el orquestador reiniciara la API una y otra vez, que es lo
// peor que se puede hacer cuando el problema esta en OTRO sitio.
func manejadorVivo() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		responderJSON(w, http.StatusOK, map[string]string{"estado": "vivo"})
	}
}

// estadosSalud recuerda el ultimo estado de cada componente para registrar solo
// los CAMBIOS (de ok a error y de error a ok). El cliente web sondea /salud cada
// 10 s: registrar cada sondeo fallido llenaria el log con la misma noticia.
type estadosSalud struct {
	mu       sync.Mutex
	anterior map[string]string
}

// cambiar guarda el estado nuevo y devuelve el anterior ("" si es la primera vez).
func (e *estadosSalud) cambiar(componente, nuevo string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	previo := e.anterior[componente]
	e.anterior[componente] = nuevo
	return previo
}

// manejadorSalud es la comprobacion de PREPARACION ("listo"): consulta cada componente.
//
//   - Todo bien:                {"estado":"ok","bd":"ok","cache":"ok"}                 -> 200
//   - Redis caido (degradado):  {"estado":"ok","bd":"ok","cache":"error"}              -> 200
//     (la API sigue sirviendo todo desde Postgres; el cliente muestra "API degradada")
//   - Base de datos caida:      {"estado":"error","bd":"error",...}                    -> 503
//     (sin base de datos no hay API que valga)
//
// El cuerpo es PUBLICO, asi que solo dice ok o error: el motivo (host, mensaje del
// driver...) va unicamente al log.
func manejadorSalud(sondas map[string]func(context.Context) error, plazo time.Duration, log *slog.Logger) http.HandlerFunc {
	if plazo <= 0 {
		plazo = plazoSaludPorOmision
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	estados := &estadosSalud{anterior: make(map[string]string)}

	return func(w http.ResponseWriter, r *http.Request) {
		resultado := map[string]string{"estado": "ok"}
		errores := map[string]error{}
		estado := http.StatusOK

		// WithoutCancel: si el cliente cierra la conexion a medio chequeo, el estado de
		// la BASE no cambia por eso. Sin esto, un cliente impaciente marcaria
		// componentes sanos como caidos. El plazo de cada sonda lo pone WithTimeout.
		base := context.WithoutCancel(r.Context())

		// Las sondas corren en paralelo: la respuesta tarda lo que la mas lenta,
		// no la suma de todas.
		var mu sync.Mutex
		var espera sync.WaitGroup
		for nombre, sonda := range sondas {
			espera.Add(1)
			go func() {
				defer espera.Done()
				ctx, cancelar := context.WithTimeout(base, plazo)
				defer cancelar()

				valor := "ok"
				err := sonda(ctx)
				if err != nil {
					valor = "error"
				}
				mu.Lock()
				resultado[nombre] = valor
				if err != nil {
					errores[nombre] = err
				}
				mu.Unlock()
			}()
		}
		espera.Wait()

		// Se registran los cambios en orden alfabetico para que el log sea estable.
		nombres := make([]string, 0, len(sondas))
		for nombre := range sondas {
			nombres = append(nombres, nombre)
		}
		sort.Strings(nombres)
		for _, nombre := range nombres {
			previo := estados.cambiar(nombre, resultado[nombre])
			switch {
			case resultado[nombre] == "error" && previo != "error":
				log.WarnContext(r.Context(), "componente de salud en error", "componente", nombre, "error", errores[nombre])
			case resultado[nombre] == "ok" && previo == "error":
				log.InfoContext(r.Context(), "componente de salud recuperado", "componente", nombre)
			}
		}

		if resultado["bd"] == "error" {
			resultado["estado"] = "error"
			estado = http.StatusServiceUnavailable
		}
		responderJSON(w, estado, resultado)
	}
}
