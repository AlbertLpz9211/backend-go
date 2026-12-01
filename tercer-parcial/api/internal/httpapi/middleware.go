package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

var contadorPeticiones atomic.Uint64

// middlewareRequestID asegura que toda respuesta incluya la cabecera X-Request-ID.
func middlewareRequestID(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if reqID == "" {
			reqID = generarRequestID()
		}
		w.Header().Set("X-Request-ID", reqID)
		siguiente.ServeHTTP(w, r)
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

