package config

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func entornoBcrypt(t *testing.T, valor string) {
	t.Helper()
	entornoPaso4(t, nil)
	t.Setenv("BCRYPT_COSTO", valor)
}

func TestBcryptCostoPorOmisionEs12(t *testing.T) {
	entornoBcrypt(t, "")
	cfg, err := Cargar()
	if err != nil {
		t.Fatal(err)
	}
	// 10 es el valor por omision de Go; la recomendacion actual (y la rubrica del curso) es 12 o mas.
	if cfg.BcryptCosto != 12 {
		t.Fatalf("BcryptCosto por omision = %d, se esperaba 12", cfg.BcryptCosto)
	}
}

func TestBcryptCostoExplicito(t *testing.T) {
	for valor, esperado := range map[string]int{"10": 10, " 14 ": 14, "4": bcrypt.MinCost, "31": bcrypt.MaxCost} {
		entornoBcrypt(t, valor)
		cfg, err := Cargar()
		if err != nil {
			t.Fatalf("BCRYPT_COSTO=%q: error inesperado %v", valor, err)
		}
		if cfg.BcryptCosto != esperado {
			t.Errorf("BCRYPT_COSTO=%q -> %d, se esperaba %d", valor, cfg.BcryptCosto, esperado)
		}
	}
}

func TestBcryptCostoFueraDeRangoImpideArrancar(t *testing.T) {
	for _, valor := range []string{"3", "32", "0", "-1", "doce", "12.5"} {
		entornoBcrypt(t, valor)
		_, err := Cargar()
		if err == nil {
			t.Errorf("BCRYPT_COSTO=%q debio impedir el arranque", valor)
			continue
		}
		if !strings.Contains(err.Error(), "BCRYPT_COSTO") {
			t.Errorf("BCRYPT_COSTO=%q: el error debe nombrar la variable: %v", valor, err)
		}
	}
}
