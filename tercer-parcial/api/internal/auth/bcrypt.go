package auth

import "golang.org/x/crypto/bcrypt"

// Bcrypt guarda y comprueba contrasenas con bcrypt.
//
// Por que bcrypt y no SHA-256: SHA-256 es RAPIDO (miles de millones de intentos
// por segundo en una GPU), justo lo contrario de lo que se quiere para
// contrasenas. bcrypt es deliberadamente LENTO, lleva una sal aleatoria dentro del
// hash (dos usuarios con la misma contrasena tienen hashes distintos) y su coste
// se puede subir con los años.
type Bcrypt struct {
	coste int
}

// NuevoBcrypt crea el hasher con el coste indicado. El coste es un exponente: cada
// +1 DUPLICA el trabajo (coste 12 tarda cuatro veces lo que el 10).
//
// Con coste 0 se usa bcrypt.DefaultCost, que vale 10: es el valor por omision de
// Go, fijado hace muchos anos, NO una recomendacion para produccion. La
// recomendacion actual es 12 o mas, y la API lo pide asi (BCRYPT_COSTO, por
// omision 12; ver internal/config). El coste correcto se ELIGE MIDIENDO: el mas alto
// que tu servidor aguante sin que el login se sienta lento (ver la tabla de
// VERIFICACION_PASO4.md). Un hash guarda su propio coste, asi que subirlo no
// invalida las cuentas existentes: solo los hashes nuevos usan el coste nuevo.
//
// Las pruebas inyectan bcrypt.MinCost para no esperar; la decision viene por
// parametro, el codigo nunca "adivina" que esta corriendo bajo prueba.
func NuevoBcrypt(coste int) *Bcrypt {
	if coste == 0 {
		coste = bcrypt.DefaultCost
	}
	return &Bcrypt{coste: coste}
}

// Hashear devuelve el hash bcrypt de la contrasena. Falla si pasa de 72 bytes
// (bcrypt no puede procesarla) en vez de recortarla en silencio.
func (b *Bcrypt) Hashear(contrasena string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(contrasena), b.coste)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// Comparar devuelve nil solo si la contrasena corresponde al hash. Usa una
// comparacion de tiempo constante (la hace la propia libreria).
func (b *Bcrypt) Comparar(hash, contrasena string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(contrasena))
}
