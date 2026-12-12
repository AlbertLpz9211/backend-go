// Package config lee la configuración de la aplicación desde variables de entorno.
//
// Regla de "12-factor app" (factor III): el código es el mismo en tu laptop, en
// el contenedor y en producción; lo único que cambia es el ENTORNO. Por eso la
// cadena de conexión NO se escribe en el código.
package config

import (
	"errors"
	"os"
)

// Config agrupa todo lo que la app necesita saber del mundo exterior.
type Config struct {
	DatabaseURL string // postgres://usuario:clave@host:5432/base?sslmode=disable
	Puerto      string // "8080"
}

// Cargar lee las variables y falla temprano si falta algo obligatorio.
// "Fallar temprano" = mejor que la app no arranque a que arranque rota.
func Cargar() (Config, error) {
	c := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Puerto:      os.Getenv("PUERTO"),
	}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("falta la variable de entorno DATABASE_URL")
	}
	if c.Puerto == "" {
		c.Puerto = "8080" // valor por omisión razonable
	}
	return c, nil
}
