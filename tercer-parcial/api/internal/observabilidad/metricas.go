package observabilidad

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// cubetasLatencia son los limites (en segundos) del histograma de latencia.
//
// POR QUE ESTAS: una cubeta responde "cuantas peticiones tardaron menos de X", y
// el percentil se estima entre cubetas, asi que la precision es mayor donde hay mas
// cubetas. Esta API lee/escribe en Postgres local o cercano: lo normal es de 1 a 50 ms,
// con el login (bcrypt, lento A PROPOSITO) en unos 50-100 ms. Por eso la escala es
// casi exponencial (cada limite es 2 a 2.5 veces el anterior) y mas fina abajo:
//
//	5 ms, 10 ms, 25 ms  -> lecturas rapidas, con cache
//	50 ms, 100 ms       -> consultas normales y login
//	250 ms, 500 ms, 1 s -> algo va lento: de aqui para arriba hay que investigar
//	2.5 s, 5 s, 10 s    -> plazos de espera; el servidor corta a los 15 s (WriteTimeout)
//
// Son 11 cubetas por serie, no 50: CADA cubeta de CADA combinacion de etiquetas es
// una serie de tiempo que alguien tiene que almacenar. Las cubetas por omision de
// la libreria (prometheus.DefBuckets) serian casi iguales; se declaran aqui para
// que sea una DECISION visible y no un valor heredado sin mirar.
var cubetasLatencia = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}

// metodosConocidos limita los valores de la etiqueta "metodo". Go acepta CUALQUIER
// palabra como metodo HTTP ("FOO", "AAAA..."): si cada una creara una serie nueva,
// cualquiera podria inflar la memoria del servidor de metricas (explosion de cardinalidad).
var metodosConocidos = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true, "HEAD": true,
}

func etiquetaMetodo(metodo string) string {
	if metodosConocidos[metodo] {
		return metodo
	}
	return "OTRO"
}

// Metricas agrupa las cuatro senales doradas de Google SRE (el libro "Site
// Reliability Engineering", cap. 6) para la API:
//
//	LATENCIA   http_duracion_segundos  (histograma)  cuanto tardan las peticiones
//	TRAFICO    http_peticiones_total   (contador)    cuantas llegan
//	ERRORES    http_errores_5xx_total  (contador)    cuantas fallan POR CULPA DEL SERVIDOR
//	           (y se pueden derivar tambien del contador de trafico por la etiqueta "codigo")
//	SATURACION http_en_vuelo           (gauge)       cuantas se atienden AHORA MISMO
//	           + go_goroutines, go_memstats_*...      que el colector de Go trae de serie
//
// Las etiquetas son el PATRON de ruta ("/api/tareas/{id}"), nunca la ruta concreta:
// con mil tareas, la ruta concreta serian mil series de tiempo por metrica.
type Metricas struct {
	registro   *prometheus.Registry
	duracion   *prometheus.HistogramVec
	peticiones *prometheus.CounterVec
	errores5xx *prometheus.CounterVec
	enVuelo    prometheus.Gauge
}

// NuevasMetricas crea las metricas con un registro PROPIO (no el global de la
// libreria). Con el global, crear dos instancias (por ejemplo, dos pruebas) falla
// con "duplicate metrics collector registration", y los contadores se compartirian.
func NuevasMetricas() *Metricas {
	m := &Metricas{
		registro: prometheus.NewRegistry(),
		duracion: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_duracion_segundos",
			Help:    "Duracion de las peticiones HTTP en segundos, por patron de ruta y metodo.",
			Buckets: cubetasLatencia,
		}, []string{"ruta", "metodo"}),
		peticiones: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_peticiones_total",
			Help: "Peticiones HTTP atendidas, por patron de ruta, metodo y codigo de estado.",
		}, []string{"ruta", "metodo", "codigo"}),
		errores5xx: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_errores_5xx_total",
			Help: "Peticiones que terminaron en error del servidor (5xx), por patron de ruta y metodo.",
		}, []string{"ruta", "metodo"}),
		enVuelo: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "http_en_vuelo",
			Help: "Peticiones HTTP que se estan atendiendo en este instante.",
		}),
	}
	m.registro.MustRegister(
		m.duracion, m.peticiones, m.errores5xx, m.enVuelo,
		// Metricas del runtime de Go (goroutines, memoria, GC) y del proceso
		// (descriptores de archivo, CPU): la parte de "saturacion" que sale gratis.
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return m
}

// Manejador devuelve el http.Handler que publica el texto en formato Prometheus.
func (m *Metricas) Manejador() http.Handler {
	return promhttp.HandlerFor(m.registro, promhttp.HandlerOpts{})
}

// Observar anota una peticion TERMINADA.
func (m *Metricas) Observar(ruta, metodo string, codigo int, duracion time.Duration) {
	metodo = etiquetaMetodo(metodo)
	m.peticiones.WithLabelValues(ruta, metodo, strconv.Itoa(codigo)).Inc()
	m.duracion.WithLabelValues(ruta, metodo).Observe(duracion.Seconds())
	if codigo >= 500 {
		m.errores5xx.WithLabelValues(ruta, metodo).Inc()
	}
}

// EnVueloMas y EnVueloMenos suben y bajan el gauge de peticiones en curso.
func (m *Metricas) EnVueloMas()   { m.enVuelo.Inc() }
func (m *Metricas) EnVueloMenos() { m.enVuelo.Dec() }
