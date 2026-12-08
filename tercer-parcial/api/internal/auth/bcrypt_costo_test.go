package auth

import (
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// El hash lleva su costo escrito ("$2a$12$..."): se comprueba que el costo 12 se
// aplica de verdad y que el hash resultante es verificable.
func TestBcryptCosto12ProduceUnHashVerificable(t *testing.T) {
	h := NuevoBcrypt(12)
	hash, err := h.Hashear("clave-de-produccion-1")
	if err != nil {
		t.Fatal(err)
	}
	if coste, err := bcrypt.Cost([]byte(hash)); err != nil || coste != 12 {
		t.Fatalf("costo del hash = %d (err %v), se esperaba 12", coste, err)
	}
	if err := h.Comparar(hash, "clave-de-produccion-1"); err != nil {
		t.Fatalf("el hash debe verificar la contrasena correcta: %v", err)
	}
	if err := h.Comparar(hash, "otra-clave"); err == nil {
		t.Fatal("el hash no debe verificar una contrasena distinta")
	}
}

// Un hash hecho con costo 10 (paso 3) sigue verificandose con un hasher de costo 12:
// subir el costo no invalida las cuentas existentes.
func TestBcryptHashesAntiguosSiguenVigentes(t *testing.T) {
	viejo, err := NuevoBcrypt(10).Hashear("clave-vieja-123")
	if err != nil {
		t.Fatal(err)
	}
	if err := NuevoBcrypt(12).Comparar(viejo, "clave-vieja-123"); err != nil {
		t.Fatalf("un hash de costo 10 debe seguir valiendo: %v", err)
	}
}

// TestMedirCostoBcrypt imprime cuanto tarda un hash con costo 10 y 12 (3 corridas
// de cada uno). Solo corre con -v y el tiempo es informativo, no una asercion sobre
// la velocidad de la maquina; lo unico que se afirma es que subir el costo
// SIEMPRE tarda mas (cada +1 duplica el trabajo).
func TestMedirCostoBcrypt(t *testing.T) {
	medias := map[int]time.Duration{}
	for _, coste := range []int{10, 12} {
		h := NuevoBcrypt(coste)
		var total time.Duration
		for i := 1; i <= 3; i++ {
			inicio := time.Now()
			if _, err := h.Hashear("clave-para-medir-123"); err != nil {
				t.Fatal(err)
			}
			d := time.Since(inicio)
			total += d
			t.Logf("MEDICION bcrypt costo=%d corrida=%d tiempo=%v", coste, i, d)
		}
		medias[coste] = total / 3
		t.Logf("MEDICION bcrypt costo=%d media=%v", coste, medias[coste])
	}
	if medias[12] <= medias[10] {
		t.Fatalf("costo 12 (%v) debe tardar mas que costo 10 (%v)", medias[12], medias[10])
	}
}
