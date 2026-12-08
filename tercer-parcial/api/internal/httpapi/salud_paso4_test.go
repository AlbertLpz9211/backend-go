package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// --- vivo vs. listo -----------------------------------------------------------

func TestSaludVivoNoTocaLasDependencias(t *testing.T) {
	var llamadas atomic.Int32
	espia := func(context.Context) error { llamadas.Add(1); return errors.New("caido") }
	e := nuevoEntornoObs(t, func(d *Dependencias) {
		d.Sondas = map[string]func(context.Context) error{"bd": espia, "cache": espia}
	})
	rec := e.peticion(http.MethodGet, "/salud/vivo", "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("/salud/vivo debe dar 200 aunque la base y Redis esten caidos, fue %d", rec.Code)
	}
	exigirClaves(t, rec.Body.Bytes(), "estado")
	if !strings.Contains(rec.Body.String(), `"estado":"vivo"`) {
		t.Errorf("cuerpo inesperado: %s", rec.Body.String())
	}
	if llamadas.Load() != 0 {
		t.Fatalf("/salud/vivo NO debe consultar dependencias: se llamo a las sondas %d veces", llamadas.Load())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("falta X-Request-ID")
	}
}

func TestSaludListoSigueDandoElContratoDelCliente(t *testing.T) {
	e := nuevoEntornoObs(t, func(d *Dependencias) {
		d.Sondas = map[string]func(context.Context) error{"bd": sondaOK, "cache": sondaOK}
	})
	rec := e.peticion(http.MethodGet, "/salud", "", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, fue %d", rec.Code)
	}
	exigirClaves(t, rec.Body.Bytes(), "estado", "bd", "cache")
	for _, f := range []string{`"estado":"ok"`, `"bd":"ok"`, `"cache":"ok"`} {
		if !strings.Contains(rec.Body.String(), f) {
			t.Errorf("falta %s en %s", f, rec.Body.String())
		}
	}
}

func TestSaludBaseCaidaEs503ConElComponenteMarcado(t *testing.T) {
	e := nuevoEntornoObs(t, func(d *Dependencias) {
		d.Sondas = map[string]func(context.Context) error{"bd": sondaError, "cache": sondaOK}
	})
	rec := e.peticion(http.MethodGet, "/salud", "", "", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperado 503, fue %d", rec.Code)
	}
	for _, f := range []string{`"estado":"error"`, `"bd":"error"`, `"cache":"ok"`} {
		if !strings.Contains(rec.Body.String(), f) {
			t.Errorf("falta %s en %s", f, rec.Body.String())
		}
	}
	// El cuerpo es publico: no debe contar POR QUE fallo la base (host, usuario, mensaje del driver).
	if strings.Contains(rec.Body.String(), "caido") {
		t.Errorf("el cuerpo de /salud no debe filtrar el texto del error: %s", rec.Body.String())
	}
}

// --- plazo propio por componente --------------------------------------------

func TestSaludRespetaElPlazoConfiguradoCuandoLaBaseSeCuelga(t *testing.T) {
	colgada := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	e := nuevoEntornoObs(t, func(d *Dependencias) {
		d.Sondas = map[string]func(context.Context) error{"bd": colgada, "cache": sondaOK}
		d.SaludPlazo = 150 * time.Millisecond
	})
	inicio := time.Now()
	rec := e.peticion(http.MethodGet, "/salud", "", "", nil)
	transcurrido := time.Since(inicio)
	if transcurrido < 140*time.Millisecond {
		t.Errorf("se respondio en %v, antes del plazo de 150ms: la sonda colgada no pudo agotarse", transcurrido)
	}
	if transcurrido > time.Second {
		t.Fatalf("/salud tardo %v con un plazo de 150ms: se colgo con la base", transcurrido)
	}
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"bd":"error"`) {
		t.Errorf("una base que no responde a tiempo es 503 con bd=error: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSaludSinPlazoConfiguradoUsaDosSegundos(t *testing.T) {
	colgada := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	e := nuevoEntornoObs(t, func(d *Dependencias) {
		d.Sondas = map[string]func(context.Context) error{"bd": colgada}
	})
	inicio := time.Now()
	e.peticion(http.MethodGet, "/salud", "", "", nil)
	transcurrido := time.Since(inicio)
	if transcurrido < 1900*time.Millisecond || transcurrido > 2600*time.Millisecond {
		t.Fatalf("el plazo por omision es 2 s; /salud tardo %v", transcurrido)
	}
}

func TestSaludUnaSondaLentaNoHaceEsperarALasDemasPeroSiSeMarca(t *testing.T) {
	lenta := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	e := nuevoEntornoObs(t, func(d *Dependencias) {
		d.Sondas = map[string]func(context.Context) error{"bd": sondaOK, "cache": lenta}
		d.SaludPlazo = 200 * time.Millisecond
	})
	rec := e.peticion(http.MethodGet, "/salud", "", "", nil)
	// Cache caida = degradado: sigue siendo 200 (decision del paso 3, el cliente la pinta de amarillo).
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"cache":"error"`) || !strings.Contains(rec.Body.String(), `"bd":"ok"`) {
		t.Errorf("200 con cache=error y bd=ok esperado: %d %s", rec.Code, rec.Body.String())
	}
}

// --- el cambio de estado se registra (y no cada sondeo) ----------------------

func TestSaludRegistraLosCambiosDeEstadoUnaSolaVez(t *testing.T) {
	var cacheRota atomic.Bool
	cacheRota.Store(true)
	e := nuevoEntornoObs(t, func(d *Dependencias) {
		d.Sondas = map[string]func(context.Context) error{
			"bd": sondaOK,
			"cache": func(context.Context) error {
				if cacheRota.Load() {
					return errors.New("3 resumenes posiblemente obsoletos tras fallo de invalidacion")
				}
				return nil
			},
		}
	})
	// Tres sondeos con la cache rota: UN solo aviso (el cliente sondea cada 10 s; sin esto el log se llena).
	for i := 0; i < 3; i++ {
		e.peticion(http.MethodGet, "/salud", "", "", nil)
	}
	avisos := e.log.lineasConMsg(t, "componente de salud en error")
	if len(avisos) != 1 {
		t.Fatalf("se esperaba 1 aviso, hay %d:\n%s", len(avisos), e.log.String())
	}
	a := avisos[0]
	if a["level"] != "WARN" || a["componente"] != "cache" {
		t.Errorf("aviso inesperado: %v", a)
	}
	if !strings.Contains(a["error"].(string), "obsoletos") {
		t.Errorf("el motivo SI va al log (no al cuerpo publico): %v", a["error"])
	}
	if a["request_id"] == nil || a["request_id"] == "" {
		t.Errorf("el aviso debe llevar request_id: %v", a)
	}

	cacheRota.Store(false)
	e.peticion(http.MethodGet, "/salud", "", "", nil)
	e.peticion(http.MethodGet, "/salud", "", "", nil)
	recuperadas := e.log.lineasConMsg(t, "componente de salud recuperado")
	if len(recuperadas) != 1 || recuperadas[0]["level"] != "INFO" || recuperadas[0]["componente"] != "cache" {
		t.Fatalf("se esperaba 1 aviso INFO de recuperacion: %v", recuperadas)
	}
}
