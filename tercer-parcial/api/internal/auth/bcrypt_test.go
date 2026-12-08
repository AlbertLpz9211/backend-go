package auth

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// En pruebas se inyecta bcrypt.MinCost para que no sean lentas. En produccion
// main.go usa NuevoBcrypt(0), que significa "el coste por defecto de la libreria".

func TestBcryptHashearYComparar(t *testing.T) {
	h := NuevoBcrypt(bcrypt.MinCost)

	hash, err := h.Hashear("demo1234")
	if err != nil {
		t.Fatalf("Hashear fallo: %v", err)
	}
	if hash == "demo1234" || strings.Contains(hash, "demo1234") {
		t.Fatal("el hash no debe contener la contrasena en claro")
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("se esperaba un hash bcrypt ($2a$/$2b$), obtenido %q", hash)
	}
	if err := h.Comparar(hash, "demo1234"); err != nil {
		t.Fatalf("la contrasena correcta debe coincidir: %v", err)
	}
	if err := h.Comparar(hash, "demo12345"); err == nil {
		t.Fatal("una contrasena distinta NO debe coincidir")
	}
	if err := h.Comparar(hash, ""); err == nil {
		t.Fatal("una contrasena vacia NO debe coincidir")
	}
}

func TestBcryptUsaSalDistintaCadaVez(t *testing.T) {
	h := NuevoBcrypt(bcrypt.MinCost)
	a, _ := h.Hashear("misma-clave-1")
	b, _ := h.Hashear("misma-clave-1")
	if a == b {
		t.Fatal("dos hashes de la misma contrasena deben diferir (sal aleatoria)")
	}
}

func TestBcryptRespetaElCosteInyectado(t *testing.T) {
	hash, err := NuevoBcrypt(bcrypt.MinCost).Hashear("clave-de-prueba")
	if err != nil {
		t.Fatal(err)
	}
	if coste, _ := bcrypt.Cost([]byte(hash)); coste != bcrypt.MinCost {
		t.Fatalf("coste esperado %d, obtenido %d", bcrypt.MinCost, coste)
	}

	hashDefecto, err := NuevoBcrypt(0).Hashear("clave-de-prueba")
	if err != nil {
		t.Fatal(err)
	}
	if coste, _ := bcrypt.Cost([]byte(hashDefecto)); coste != bcrypt.DefaultCost {
		t.Fatalf("con coste 0 se esperaba el coste por defecto %d, obtenido %d", bcrypt.DefaultCost, coste)
	}
}

func TestBcryptContrasenaDemasiadoLargaDaError(t *testing.T) {
	if _, err := NuevoBcrypt(bcrypt.MinCost).Hashear(strings.Repeat("a", 73)); err == nil {
		t.Fatal("bcrypt solo admite 72 bytes; 73 deben dar error en vez de truncarse en silencio")
	}
}

func TestBcryptCompararConHashInvalido(t *testing.T) {
	// '!' es el "hash" del usuario de las tareas huerfanas: nadie puede entrar con el.
	if err := NuevoBcrypt(bcrypt.MinCost).Comparar("!", "cualquiera"); err == nil {
		t.Fatal("un hash que no es bcrypt nunca debe coincidir")
	}
}
