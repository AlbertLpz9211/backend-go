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

// NuevoBcrypt crea el hasher. Con coste 0 usa el coste por defecto de la libreria
// (bcrypt.DefaultCost = 10), que es lo que debe usarse en produccion. Las pruebas
// inyectan bcrypt.MinCost para no esperar; la decision viene por parametro, el
// codigo nunca "adivina" que esta corriendo bajo prueba.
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
