package config

import (
	"strings"
	"testing"
	"time"
)

const secretoValido = "un-secreto-de-laboratorio-con-mas-de-32-caracteres"

// entorno fija TODAS las variables que lee Cargar (las ausentes quedan vacias).
// t.Setenv restaura el valor original al terminar la prueba.
func entorno(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, nombre := range []string{"PORT", "DATABASE_URL", "CORS_ORIGENES", "JWT_SECRETO", "JWT_DURACION", "REDIS_URL", "RESUMEN_TTL"} {
		t.Setenv(nombre, vars[nombre])
	}
}

func TestCargarValoresPorOmision(t *testing.T) {
	entorno(t, map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": secretoValido})

	cfg, err := Cargar()
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if cfg.JWTSecreto != secretoValido {
		t.Errorf("JWTSecreto = %q", cfg.JWTSecreto)
	}
	if cfg.JWTDuracion != 24*time.Hour {
		t.Errorf("JWTDuracion por omision esperada 24h, obtenida %v", cfg.JWTDuracion)
	}
	if cfg.ResumenTTL != 60*time.Second {
		t.Errorf("ResumenTTL por omision esperado 60s, obtenido %v", cfg.ResumenTTL)
	}
	if cfg.RedisURL != "" {
		t.Errorf("sin REDIS_URL la API corre sin cache; RedisURL = %q", cfg.RedisURL)
	}
}

func TestCargarValoresExplicitos(t *testing.T) {
	entorno(t, map[string]string{
		"DATABASE_URL": "postgres://x",
		"JWT_SECRETO":  "  " + secretoValido + "  ",
		"JWT_DURACION": "30m",
		"REDIS_URL":    " redis://localhost:6379/0 ",
		"RESUMEN_TTL":  "5s",
	})

	cfg, err := Cargar()
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if cfg.JWTDuracion != 30*time.Minute {
		t.Errorf("JWTDuracion = %v, se esperaba 30m", cfg.JWTDuracion)
	}
	if cfg.ResumenTTL != 5*time.Second {
		t.Errorf("ResumenTTL = %v, se esperaba 5s", cfg.ResumenTTL)
	}
	if cfg.RedisURL != "redis://localhost:6379/0" {
		t.Errorf("RedisURL = %q (debe recortarse)", cfg.RedisURL)
	}
	if cfg.JWTSecreto != secretoValido {
		t.Errorf("JWTSecreto debe recortarse; obtenido %q", cfg.JWTSecreto)
	}
}

func TestCargarErroresClaros(t *testing.T) {
	casos := []struct {
		nombre   string
		vars     map[string]string
		contiene string
	}{
		{"falta JWT_SECRETO", map[string]string{"DATABASE_URL": "postgres://x"}, "JWT_SECRETO"},
		{"JWT_SECRETO demasiado corto", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": "corto"}, "al menos 32"},
		{"falta DATABASE_URL", map[string]string{"JWT_SECRETO": secretoValido}, "DATABASE_URL"},
		{"JWT_DURACION ilegible", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": secretoValido, "JWT_DURACION": "mucho"}, "JWT_DURACION"},
		{"JWT_DURACION cero", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": secretoValido, "JWT_DURACION": "0s"}, "JWT_DURACION"},
		{"JWT_DURACION negativa", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": secretoValido, "JWT_DURACION": "-1h"}, "JWT_DURACION"},
		{"RESUMEN_TTL ilegible", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": secretoValido, "RESUMEN_TTL": "xyz"}, "RESUMEN_TTL"},
		{"RESUMEN_TTL cero", map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRETO": secretoValido, "RESUMEN_TTL": "0s"}, "RESUMEN_TTL"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			entorno(t, c.vars)
			_, err := Cargar()
			if err == nil {
				t.Fatal("se esperaba un error")
			}
			if !strings.Contains(err.Error(), c.contiene) {
				t.Fatalf("el error debe mencionar %q, obtenido: %v", c.contiene, err)
			}
		})
	}
}
