// Package config carga la configuracion de la aplicacion desde variables de entorno.
package config

import (
	"os"
	"strings"
)

// Config agrupa los parametros de ejecucion del servidor.
//
// Paso 1: la API todavia no habla con PostgreSQL, asi que solo necesita el
// puerto y los origenes permitidos por CORS. DATABASE_URL llega en el paso 2.
type Config struct {
	Puerto       string
	CORSOrigenes []string
}

// Cargar lee las variables de entorno y aplica los valores por defecto.
func Cargar() (Config, error) {
	puerto := strings.TrimSpace(os.Getenv("PORT"))
	if puerto == "" {
		puerto = "8080"
	}

	return Config{
		Puerto:       puerto,
		CORSOrigenes: parsearOrigenes(os.Getenv("CORS_ORIGENES")),
	}, nil
}

func parsearOrigenes(crudo string) []string {
	partes := strings.Split(crudo, ",")
	origenes := make([]string, 0, len(partes))
	for _, parte := range partes {
		if limpio := strings.TrimSpace(parte); limpio != "" {
			origenes = append(origenes, limpio)
		}
	}
	if len(origenes) == 0 {
		return []string{"http://localhost:5173"}
	}
	return origenes
}
