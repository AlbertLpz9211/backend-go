// Package config carga la configuracion de la aplicacion desde variables de entorno.
package config

import (
	"errors"
	"os"
	"strings"
)

// Config agrupa los parametros de ejecucion del servidor.
type Config struct {
	Puerto       string
	BaseDatosURL string
	CORSOrigenes []string
}

// Cargar lee y valida las variables de entorno requeridas.
func Cargar() (Config, error) {
	puerto := strings.TrimSpace(os.Getenv("PORT"))
	if puerto == "" {
		puerto = "8080"
	}

	baseDatosURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if baseDatosURL == "" {
		return Config{}, errors.New("la variable de entorno DATABASE_URL es obligatoria")
	}

	origenes := parsearOrigenes(os.Getenv("CORS_ORIGENES"))

	return Config{
		Puerto:       puerto,
		BaseDatosURL: baseDatosURL,
		CORSOrigenes: origenes,
	}, nil
}

func parsearOrigenes(crudo string) []string {
	partes := strings.Split(crudo, ",")
	origenes := make([]string, 0, len(partes))
	for _, parte := range partes {
		limpio := strings.TrimSpace(parte)
		if limpio != "" {
			origenes = append(origenes, limpio)
		}
	}
	if len(origenes) == 0 {
		return []string{"http://localhost:5173"}
	}
	return origenes
}

