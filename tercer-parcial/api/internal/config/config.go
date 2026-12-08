// Package config carga la configuracion de la aplicacion desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// longitudMinSecreto: HS256 usa una clave de 256 bits = 32 bytes.
const longitudMinSecreto = 32

// Config agrupa los parametros de ejecucion del servidor.
type Config struct {
	Puerto       string
	BaseDatosURL string
	CORSOrigenes []string
	JWTSecreto   string        // clave con la que se firman los tokens
	JWTDuracion  time.Duration // cuanto dura un token
	RedisURL     string        // vacia = sin cache
	ResumenTTL   time.Duration // cuanto vive el resumen en cache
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

	// El secreto NO tiene valor por omision: un secreto conocido (publicado en el
	// repositorio) permitiria a cualquiera fabricar tokens validos. Si falta, la
	// API se niega a arrancar y dice por que.
	jwtSecreto := strings.TrimSpace(os.Getenv("JWT_SECRETO"))
	if jwtSecreto == "" {
		return Config{}, errors.New("la variable de entorno JWT_SECRETO es obligatoria (genera una con: openssl rand -base64 48)")
	}
	if len(jwtSecreto) < longitudMinSecreto {
		return Config{}, fmt.Errorf("JWT_SECRETO debe tener al menos %d caracteres (HS256 pide una clave de 256 bits)", longitudMinSecreto)
	}

	jwtDuracion, err := leerDuracion("JWT_DURACION", 24*time.Hour)
	if err != nil {
		return Config{}, err
	}
	resumenTTL, err := leerDuracion("RESUMEN_TTL", 60*time.Second)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Puerto:       puerto,
		BaseDatosURL: baseDatosURL,
		CORSOrigenes: origenes,
		JWTSecreto:   jwtSecreto,
		JWTDuracion:  jwtDuracion,
		// REDIS_URL es opcional: vacia significa "sin cache" y la API funciona igual.
		RedisURL:   strings.TrimSpace(os.Getenv("REDIS_URL")),
		ResumenTTL: resumenTTL,
	}, nil
}

// leerDuracion lee una duracion en formato de Go ("30m", "24h", "60s") de una
// variable de entorno. Si esta vacia usa el valor por omision; si es ilegible,
// cero o negativa, devuelve un error que nombra la variable.
func leerDuracion(nombre string, porOmision time.Duration) (time.Duration, error) {
	crudo := strings.TrimSpace(os.Getenv(nombre))
	if crudo == "" {
		return porOmision, nil
	}
	d, err := time.ParseDuration(crudo)
	if err != nil {
		return 0, fmt.Errorf("%s no es una duracion valida (%q): usa formatos como 30m, 24h o 60s", nombre, crudo)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s debe ser mayor que cero (recibido %q)", nombre, crudo)
	}
	return d, nil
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
