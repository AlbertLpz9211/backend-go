// Package diagnostico reune las herramientas para MIRAR por dentro la API mientras
// corre (sesion 23). Hoy solo contiene el servidor de pprof.
package diagnostico

import (
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"strings"
	"time"
)

// VariableDireccion es la variable de entorno que ENCIENDE pprof. Sin ella (o vacia),
// pprof no existe: ni se abre el puerto ni se registra nada.
const VariableDireccion = "PPROF_DIRECCION"

// NuevoServidorPprof arma un servidor HTTP APARTE que sirve /debug/pprof/.
// Devuelve nil si la direccion esta vacia (pprof apagado).
//
// POR QUE EN UN SERVIDOR APARTE Y NO EN EL ENRUTADOR PUBLICO (:8080):
//  1. FUGA DE INFORMACION: /debug/pprof/goroutine?debug=2 imprime la pila de cada
//     goroutine (nombres de funciones, rutas de archivos, a veces argumentos) y
//     /debug/pprof/cmdline imprime la linea de comandos. Es un mapa de tu aplicacion
//     regalado a cualquiera que adivine la URL.
//  2. COSTO: pedir un perfil de CPU (/debug/pprof/profile) enciende el muestreo
//     durante 30 s por omision y le cuesta rendimiento a TODAS las peticiones. Un
//     atacante (o un curiosidad) podria pedirlo en bucle: es un vector de DoS.
//  3. BLOQUEO: esa peticion tarda 30 s en responder; si el servidor publico tiene
//     un WriteTimeout de 15 s (como el nuestro), la respuesta se corta. Por eso este
//     servidor tiene sus propios plazos.
//
// Los manejadores se registran a mano en un enrutador propio que solo ve este
// servidor. OJO: el paquete "net/http/pprof" ademas registra SUS rutas en
// http.DefaultServeMux desde un init(), con solo importarlo. La API publica usa chi y
// no DefaultServeMux, asi que ahi no se expone; si un dia alguien sirviera
// DefaultServeMux, pprof quedaria abierto (lo vigila una prueba).
func NuevoServidorPprof(direccion string, log *slog.Logger) *http.Server {
	direccion = strings.TrimSpace(direccion)
	if direccion == "" {
		return nil
	}

	mux := http.NewServeMux()
	// Index sirve la lista y, por nombre, los perfiles "heap", "goroutine", "allocs",
	// "block", "mutex" y "threadcreate".
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile) // CPU: dura ?seconds=N (30 por omision)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	if log != nil && direccionAbierta(direccion) {
		log.Warn("pprof escucha en TODAS las interfaces: cualquiera que llegue a este puerto ve el interior de la API; usa 127.0.0.1 o no publiques el puerto",
			"pprof_direccion", direccion)
	}

	return &http.Server{
		Addr:              direccion,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		// Un perfil de CPU tarda "seconds" segundos en responder: el WriteTimeout debe
		// ser MAYOR (el de la API publica, 15 s, lo cortaria).
		WriteTimeout: 2 * time.Minute,
		IdleTimeout:  60 * time.Second,
	}
}

// NuevoServidorPprofDeEntorno lee PPROF_DIRECCION y arma el servidor (o nil).
func NuevoServidorPprofDeEntorno(log *slog.Logger) *http.Server {
	return NuevoServidorPprof(os.Getenv(VariableDireccion), log)
}

// direccionAbierta dice si la direccion escucha fuera de la maquina (":6060" o
// "0.0.0.0:6060" lo hacen; "127.0.0.1:6060" y "localhost:6060" no).
func direccionAbierta(direccion string) bool {
	host, _, err := net.SplitHostPort(direccion)
	if err != nil {
		return true
	}
	if host == "" {
		return true
	}
	if host == "localhost" {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback()
}
