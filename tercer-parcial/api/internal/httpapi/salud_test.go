package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func sondaOK(context.Context) error    { return nil }
func sondaError(context.Context) error { return errors.New("caido") }

func TestSaludConSondasTodasBien(t *testing.T) {
	e := construirEntorno(t, map[string]func(context.Context) error{"bd": sondaOK, "cache": sondaOK})
	rec := ejecutarPeticion(e.router, http.MethodGet, "/salud", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtenido %d", rec.Code)
	}
	exigirClaves(t, rec.Body.Bytes(), "estado", "bd", "cache")
	for _, fragmento := range []string{`"estado":"ok"`, `"bd":"ok"`, `"cache":"ok"`} {
		if !strings.Contains(rec.Body.String(), fragmento) {
			t.Fatalf("falta %s en %s", fragmento, rec.Body.String())
		}
	}
}

func TestSaludConRedisCaidoSigueEn200PeroLoDice(t *testing.T) {
	// Degradacion elegante: sin cache la API sigue sirviendo, asi que /salud da 200,
	// pero marca cache:"error" para que el cliente muestre "API degradada".
	e := construirEntorno(t, map[string]func(context.Context) error{"bd": sondaOK, "cache": sondaError})
	rec := ejecutarPeticion(e.router, http.MethodGet, "/salud", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtenido %d", rec.Code)
	}
	for _, fragmento := range []string{`"estado":"ok"`, `"bd":"ok"`, `"cache":"error"`} {
		if !strings.Contains(rec.Body.String(), fragmento) {
			t.Fatalf("falta %s en %s", fragmento, rec.Body.String())
		}
	}
}

func TestSaludConBaseDeDatosCaidaEs503(t *testing.T) {
	e := construirEntorno(t, map[string]func(context.Context) error{"bd": sondaError, "cache": sondaOK})
	rec := ejecutarPeticion(e.router, http.MethodGet, "/salud", "", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperado 503 con la BD caida, obtenido %d", rec.Code)
	}
	for _, fragmento := range []string{`"estado":"error"`, `"bd":"error"`, `"cache":"ok"`} {
		if !strings.Contains(rec.Body.String(), fragmento) {
			t.Fatalf("falta %s en %s", fragmento, rec.Body.String())
		}
	}
}

func TestSaludUnaSondaColgadaNoCuelgaLaRespuesta(t *testing.T) {
	colgada := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	e := construirEntorno(t, map[string]func(context.Context) error{"bd": sondaOK, "cache": colgada})

	inicio := time.Now()
	rec := ejecutarPeticion(e.router, http.MethodGet, "/salud", "", nil)
	if transcurrido := time.Since(inicio); transcurrido > 3*time.Second {
		t.Fatalf("/salud tardo %v: cada sonda debe tener su propio limite de tiempo", transcurrido)
	}
	if !strings.Contains(rec.Body.String(), `"cache":"error"`) {
		t.Fatalf("una sonda que no responde cuenta como error: %s", rec.Body.String())
	}
}
