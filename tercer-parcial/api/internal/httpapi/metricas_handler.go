package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
)

// protegerMetricas decide quien puede leer /metrics.
//
// POR QUE /metrics NO PUEDE SER PUBLICO: revela el mapa completo de rutas de la API,
// cuanto trafico recibe, que tan lenta va y cuantos errores da. Es un regalo para
// quien prepara un ataque. Las reglas, de la mas a la menos estricta:
//
//   - Con METRICS_TOKEN definido: exige "Authorization: Bearer <token>" -> 401 si falta
//     o esta mal (asi Prometheus, que lo envia, entra, y un curious no).
//   - Sin token y ENTORNO=desarrollo: abierto (comodo para el laboratorio y para
//     curl en tu maquina).
//   - Sin token en cualquier otro entorno: 404, NO 403. Un 403 dice "aqui hay algo
//     y no puedes verlo"; un 404 es indistinguible de una ruta que no existe, y no se
//     anuncia lo que no se expone. Es el caso seguro por omision: si alguien olvida
//     configurar METRICS_TOKEN en la nube, la ruta simplemente no existe.
func protegerMetricas(entorno, token string, siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			if entorno == "desarrollo" {
				siguiente.ServeHTTP(w, r)
				return
			}
			responderError(w, http.StatusNotFound, "no_encontrado", "ruta no encontrada", nil)
			return
		}
		presentado, ok := extraerBearer(r.Header.Get("Authorization"))
		if !ok || !tokensIguales(presentado, token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			responderError(w, http.StatusUnauthorized, "no_autenticado", "se requiere un token válido", nil)
			return
		}
		siguiente.ServeHTTP(w, r)
	})
}

// tokensIguales compara en TIEMPO CONSTANTE. Un "==" de cadenas se detiene en la
// primera letra distinta: midiendo cuanto tarda la respuesta, un atacante podria
// adivinar el token letra por letra. Se comparan los hashes (de longitud fija)
// porque ConstantTimeCompare solo es constante entre cadenas de la misma longitud.
func tokensIguales(a, b string) bool {
	ha, hb := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}
