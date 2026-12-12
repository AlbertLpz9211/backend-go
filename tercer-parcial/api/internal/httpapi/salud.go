package httpapi

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// limiteSonda es lo maximo que /salud espera a CADA componente. Si Redis o la base
// se cuelgan, /salud debe seguir contestando (con "error"), no colgarse tambien:
// los balanceadores y el cliente web lo sondean continuamente.
const limiteSonda = time.Second

// manejadorSalud responde el estado de la API y de sus componentes.
//
//   - Todo bien:                {"estado":"ok","bd":"ok","cache":"ok"}                 -> 200
//   - Redis caido (degradado):  {"estado":"ok","bd":"ok","cache":"error"}              -> 200
//     (la API sigue sirviendo todo desde Postgres; el cliente muestra "API degradada")
//   - Base de datos caida:      {"estado":"error","bd":"error",...}                    -> 503
//     (sin base de datos no hay API que valga)
func manejadorSalud(sondas map[string]func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resultado := map[string]string{"estado": "ok"}
		estado := http.StatusOK

		// Las sondas corren en paralelo: la respuesta tarda lo que la mas lenta,
		// no la suma de todas.
		var mu sync.Mutex
		var espera sync.WaitGroup
		for nombre, sonda := range sondas {
			espera.Add(1)
			go func() {
				defer espera.Done()
				ctx, cancelar := context.WithTimeout(r.Context(), limiteSonda)
				defer cancelar()

				valor := "ok"
				if err := sonda(ctx); err != nil {
					valor = "error"
				}
				mu.Lock()
				resultado[nombre] = valor
				mu.Unlock()
			}()
		}
		espera.Wait()

		if resultado["bd"] == "error" {
			resultado["estado"] = "error"
			estado = http.StatusServiceUnavailable
		}
		responderJSON(w, estado, resultado)
	}
}
