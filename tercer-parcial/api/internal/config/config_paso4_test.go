package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

// entornoPaso4 fija las variables base (paso 3) Y las nuevas del paso 4. Fijarlas
// TODAS (las ausentes quedan vacias) evita que una variable del terminal de quien
// corre las pruebas se cuele y cambie el resultado.
func entornoPaso4(t *testing.T, extra map[string]string) {
	t.Helper()
	entorno(t, map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": secretoValido})
	for _, nombre := range []string{"ENTORNO", "LOG_NIVEL", "LOG_FORMATO", "METRICS_TOKEN", "LOGIN_INTENTOS_MAX", "LOGIN_VENTANA", "SALUD_TIMEOUT"} {
		t.Setenv(nombre, extra[nombre])
	}
}

func TestPaso4ValoresPorOmision(t *testing.T) {
	entornoPaso4(t, nil)
	cfg, err := Cargar()
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	// Sin ENTORNO se asume "produccion": ante la duda, el comportamiento seguro
	// (/metrics cerrado, log en JSON). Quien desarrolla lo declara de forma explicita.
	if cfg.Entorno != "produccion" {
		t.Errorf("Entorno por omision = %q, se esperaba produccion", cfg.Entorno)
	}
	if cfg.LogFormato != "json" {
		t.Errorf("LogFormato por omision = %q, se esperaba json", cfg.LogFormato)
	}
	if cfg.LogNivel != slog.LevelInfo {
		t.Errorf("LogNivel por omision = %v, se esperaba INFO", cfg.LogNivel)
	}
	if cfg.MetricsToken != "" {
		t.Errorf("MetricsToken por omision debe ser vacio, es %q", cfg.MetricsToken)
	}
	if cfg.LoginIntentosMax != 5 {
		t.Errorf("LoginIntentosMax por omision = %d, se esperaba 5 (el sexto intento es el bloqueado)", cfg.LoginIntentosMax)
	}
	if cfg.LoginVentana != 15*time.Minute {
		t.Errorf("LoginVentana por omision = %v, se esperaba 15m", cfg.LoginVentana)
	}
	if cfg.SaludTimeout != 2*time.Second {
		t.Errorf("SaludTimeout por omision = %v, se esperaba 2s", cfg.SaludTimeout)
	}
}

func TestPaso4ValoresExplicitos(t *testing.T) {
	entornoPaso4(t, map[string]string{
		"ENTORNO":            " Desarrollo ",
		"LOG_NIVEL":          "debug",
		"METRICS_TOKEN":      "  mi-token-de-metricas  ",
		"LOGIN_INTENTOS_MAX": "3",
		"LOGIN_VENTANA":      "30s",
		"SALUD_TIMEOUT":      "500ms",
	})
	cfg, err := Cargar()
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if cfg.Entorno != "desarrollo" {
		t.Errorf("Entorno = %q (se normaliza a minusculas y sin espacios)", cfg.Entorno)
	}
	// En desarrollo el log es texto legible, salvo que se pida otra cosa.
	if cfg.LogFormato != "texto" {
		t.Errorf("LogFormato en desarrollo = %q, se esperaba texto", cfg.LogFormato)
	}
	if cfg.LogNivel != slog.LevelDebug {
		t.Errorf("LogNivel = %v, se esperaba DEBUG", cfg.LogNivel)
	}
	if cfg.MetricsToken != "mi-token-de-metricas" {
		t.Errorf("MetricsToken = %q", cfg.MetricsToken)
	}
	if cfg.LoginIntentosMax != 3 || cfg.LoginVentana != 30*time.Second || cfg.SaludTimeout != 500*time.Millisecond {
		t.Errorf("limites mal leidos: %d %v %v", cfg.LoginIntentosMax, cfg.LoginVentana, cfg.SaludTimeout)
	}
}

func TestPaso4LogFormatoSobreescribeAlEntorno(t *testing.T) {
	casos := []struct{ entorno, formato, esperado string }{
		{"desarrollo", "json", "json"},
		{"produccion", "texto", "texto"},
		{"produccion", "", "json"},
		{"desarrollo", "", "texto"},
	}
	for _, c := range casos {
		entornoPaso4(t, map[string]string{"ENTORNO": c.entorno, "LOG_FORMATO": c.formato})
		cfg, err := Cargar()
		if err != nil {
			t.Fatalf("%+v: error inesperado: %v", c, err)
		}
		if cfg.LogFormato != c.esperado {
			t.Errorf("ENTORNO=%q LOG_FORMATO=%q: LogFormato = %q, se esperaba %q", c.entorno, c.formato, cfg.LogFormato, c.esperado)
		}
	}
}

func TestPaso4NivelesDeLog(t *testing.T) {
	casos := map[string]slog.Level{
		"debug": slog.LevelDebug, "INFO": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError,
	}
	for texto, esperado := range casos {
		entornoPaso4(t, map[string]string{"LOG_NIVEL": texto})
		cfg, err := Cargar()
		if err != nil {
			t.Fatalf("LOG_NIVEL=%s: error inesperado: %v", texto, err)
		}
		if cfg.LogNivel != esperado {
			t.Errorf("LOG_NIVEL=%s -> %v, se esperaba %v", texto, cfg.LogNivel, esperado)
		}
	}
}

func TestPaso4ValoresInvalidosNombranLaVariable(t *testing.T) {
	casos := []struct {
		variable, valor string
	}{
		{"ENTORNO", "staging"},
		{"LOG_NIVEL", "ruidoso"},
		{"LOG_FORMATO", "xml"},
		{"LOGIN_INTENTOS_MAX", "0"},
		{"LOGIN_INTENTOS_MAX", "-2"},
		{"LOGIN_INTENTOS_MAX", "tres"},
		{"LOGIN_VENTANA", "0s"},
		{"LOGIN_VENTANA", "-5m"},
		{"LOGIN_VENTANA", "quince minutos"},
		{"SALUD_TIMEOUT", "0"},
		{"SALUD_TIMEOUT", "rapido"},
	}
	for _, c := range casos {
		entornoPaso4(t, map[string]string{c.variable: c.valor})
		_, err := Cargar()
		if err == nil {
			t.Errorf("%s=%q debio dar error", c.variable, c.valor)
			continue
		}
		if !strings.Contains(err.Error(), c.variable) {
			t.Errorf("%s=%q: el error debe nombrar la variable: %v", c.variable, c.valor, err)
		}
	}
}
