package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
)

var contadorPeticiones atomic.Uint64

// reRequestIDSeguro define que X-Request-ID se acepta tal cual: letras, digitos,
// punto, guion y guion bajo, de 1 a 128 caracteres. Cubre los UUID y los ids que
// escribe un humano ("prueba-de-clase-123").
//
// POR QUE NO ACEPTAR CUALQUIER COSA: el id lo manda el CLIENTE y termina escrito en
// cada linea del log. Un id de 10 MB inflaria el log; uno con saltos de linea o
// comillas podria falsificar lineas ("log injection"). Si el id no cumple, no se
// discute: se genera uno propio y el cliente lo lee en la respuesta.
var reRequestIDSeguro = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// middlewareRequestID asegura que toda respuesta incluya la cabecera X-Request-ID
// y que el mismo id viaje en el contexto (para que el log lo ponga en CADA linea
// de la peticion, tambien las de la capa de servicio).
func middlewareRequestID(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if !reRequestIDSeguro.MatchString(reqID) {
			reqID = generarRequestID()
		}
		w.Header().Set("X-Request-ID", reqID)
		siguiente.ServeHTTP(w, r.WithContext(observabilidad.ConRequestID(r.Context(), reqID)))
	})
}

func generarRequestID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return hex.EncodeToString(buf[:])
	}
	n := contadorPeticiones.Add(1)
	return fmt.Sprintf("req-%d-%d", time.Now().UnixNano(), n)
}
