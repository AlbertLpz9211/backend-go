// Package config carga la configuracion de la aplicacion desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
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

	// --- Paso 4: operar la API (registro, metricas, salud, limite de tasa) ---

	// Entorno es "desarrollo" o "produccion". Decide dos cosas: el formato por
	// omision del log (texto legible vs JSON) y si /metrics puede servirse abierto.
	Entorno string
	// LogNivel es el nivel minimo que se escribe (DEBUG < INFO < WARN < ERROR).
	LogNivel slog.Level
	// LogFormato es "json" (lo que leen las herramientas de logs) o "texto" (lo que
	// lee una persona en la terminal).
	LogFormato string
	// MetricsToken protege /metrics. Vacio = sin token (ver httpapi.protegerMetricas).
	MetricsToken string
	// LoginIntentosMax es cuantos intentos FALLIDOS se toleran por correo+IP en la
	// ventana; el siguiente recibe 429.
	LoginIntentosMax int
	// LoginVentana es lo que dura la cuenta de intentos fallidos.
	LoginVentana time.Duration
	// SaludTimeout es el plazo PROPIO de cada comprobacion de /salud.
	SaludTimeout time.Duration
	// BcryptCosto es el costo de bcrypt: cada +1 DUPLICA el trabajo de cada hash.
	// Por omision 12 (la recomendacion actual); el rango valido es el de la libreria (4 a 31).
	BcryptCosto int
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

	entorno, err := leerEntorno()
	if err != nil {
		return Config{}, err
	}
	logNivel, err := leerNivelLog()
	if err != nil {
		return Config{}, err
	}
	logFormato, err := leerFormatoLog(entorno)
	if err != nil {
		return Config{}, err
	}
	loginIntentosMax, err := leerEnteroPositivo("LOGIN_INTENTOS_MAX", 5)
	if err != nil {
		return Config{}, err
	}
	loginVentana, err := leerDuracion("LOGIN_VENTANA", 15*time.Minute)
	if err != nil {
		return Config{}, err
	}
	saludTimeout, err := leerDuracion("SALUD_TIMEOUT", 2*time.Second)
	if err != nil {
		return Config{}, err
	}

	bcryptCosto, err := leerCostoBcrypt()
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

		Entorno:          entorno,
		LogNivel:         logNivel,
		LogFormato:       logFormato,
		MetricsToken:     strings.TrimSpace(os.Getenv("METRICS_TOKEN")),
		LoginIntentosMax: loginIntentosMax,
		LoginVentana:     loginVentana,
		SaludTimeout:     saludTimeout,
		BcryptCosto:      bcryptCosto,
	}, nil
}

// leerEntorno lee ENTORNO. Si falta se asume "produccion": ante la duda conviene
// el comportamiento SEGURO (/metrics cerrado), y quien desarrolla en su maquina
// declara ENTORNO=desarrollo de forma explicita (.env.example y compose.yaml lo hacen).
func leerEntorno() (string, error) {
	crudo := strings.ToLower(strings.TrimSpace(os.Getenv("ENTORNO")))
	switch crudo {
	case "":
		return "produccion", nil
	case "desarrollo", "produccion":
		return crudo, nil
	}
	return "", fmt.Errorf("ENTORNO no es valido (%q): usa desarrollo o produccion", crudo)
}

// leerNivelLog traduce LOG_NIVEL a un slog.Level. Por omision INFO.
func leerNivelLog() (slog.Level, error) {
	crudo := strings.ToLower(strings.TrimSpace(os.Getenv("LOG_NIVEL")))
	switch crudo {
	case "debug":
		return slog.LevelDebug, nil
	case "", "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	}
	return 0, fmt.Errorf("LOG_NIVEL no es valido (%q): usa debug, info, warn o error", crudo)
}

// leerFormatoLog decide texto o JSON. LOG_FORMATO manda si esta presente; si no, el
// ENTORNO decide: desarrollo = texto legible, produccion = JSON. El interruptor
// LOG_FORMATO existe porque el laboratorio corre en Docker con ENTORNO=desarrollo
// (para que /metrics abra sin token) pero queremos ver el JSON que veria produccion.
func leerFormatoLog(entorno string) (string, error) {
	crudo := strings.ToLower(strings.TrimSpace(os.Getenv("LOG_FORMATO")))
	switch crudo {
	case "json", "texto":
		return crudo, nil
	case "":
		if entorno == "desarrollo" {
			return "texto", nil
		}
		return "json", nil
	}
	return "", fmt.Errorf("LOG_FORMATO no es valido (%q): usa json o texto", crudo)
}

// leerEnteroPositivo lee un entero mayor que cero de una variable de entorno.
func leerEnteroPositivo(nombre string, porOmision int) (int, error) {
	crudo := strings.TrimSpace(os.Getenv(nombre))
	if crudo == "" {
		return porOmision, nil
	}
	n, err := strconv.Atoi(crudo)
	if err != nil {
		return 0, fmt.Errorf("%s no es un numero entero valido (%q)", nombre, crudo)
	}
	if n <= 0 {
		return 0, fmt.Errorf("%s debe ser mayor que cero (recibido %q)", nombre, crudo)
	}
	return n, nil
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

// costoBcryptPorOmision es el costo que se usa si BCRYPT_COSTO no dice otra cosa.
// bcrypt.DefaultCost de Go es 10 (fijado hace anos); hoy se recomienda 12 o mas.
const costoBcryptPorOmision = 12

// leerCostoBcrypt lee BCRYPT_COSTO y lo valida contra el rango de la libreria. Un
// valor fuera de rango (o ilegible) impide arrancar: es mejor enterarse al
// desplegar que descubrir, con el primer registro, que la libreria lo rechaza.
func leerCostoBcrypt() (int, error) {
	crudo := strings.TrimSpace(os.Getenv("BCRYPT_COSTO"))
	if crudo == "" {
		return costoBcryptPorOmision, nil
	}
	n, err := strconv.Atoi(crudo)
	if err != nil {
		return 0, fmt.Errorf("BCRYPT_COSTO no es un numero entero valido (%q)", crudo)
	}
	if n < bcrypt.MinCost || n > bcrypt.MaxCost {
		return 0, fmt.Errorf("BCRYPT_COSTO debe estar entre %d y %d (recibido %d)", bcrypt.MinCost, bcrypt.MaxCost, n)
	}
	return n, nil
}
