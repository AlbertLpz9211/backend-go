package httpapi

import (
	"context"
	"net/http"
	"strings"
)

// claveUsuarioID es la clave con la que se guarda el id del usuario en el
// context.Context. Es un TIPO PROPIO (una estructura vacia) y no un string a
// proposito: las claves de contexto se comparan por tipo Y valor, asi que ningun
// otro paquete (ni un middleware de terceros que use el texto "usuarioID") puede
// leer ni pisar este valor por accidente. Es la recomendacion oficial de Go.
type claveUsuarioID struct{}

// UsuarioIDDesdeContexto devuelve el id del usuario autenticado que puso el
// middleware de autenticacion. El segundo valor es false si la peticion no pasó
// por el middleware (no hay usuario).
func UsuarioIDDesdeContexto(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(claveUsuarioID{}).(int64)
	return id, ok
}

// ValidadorToken es lo unico que el middleware necesita saber del sistema de
// tokens: dado un token, ¿de quien es? (service.AuthService lo cumple).
type ValidadorToken interface {
	ValidarToken(token string) (int64, error)
}

// middlewareAutenticacion exige "Authorization: Bearer <token>" valido. Si lo es,
// pone el id del usuario en el contexto y continua; si no, responde 401 y la
// peticion NO llega al handler.
//
// La identidad sale unicamente del token firmado: cabeceras como X-Usuario-ID o
// parametros como ?usuario_id= se ignoran por completo, porque el cliente podria
// mentir en ellos.
func middlewareAutenticacion(validador ValidadorToken) func(http.Handler) http.Handler {
	return func(siguiente http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := extraerBearer(r.Header.Get("Authorization"))
			if !ok {
				responderNoAutenticado(w)
				return
			}
			usuarioID, err := validador.ValidarToken(token)
			if err != nil {
				// No se cuenta POR QUE fallo (firma, expirado, mal formado): para el
				// cliente todos son "inicia sesion de nuevo".
				responderNoAutenticado(w)
				return
			}
			// Se apunta tambien en la "libreta" de observabilidad para que la linea de log
			// de la peticion (que se arma DESPUES, en un eslabon de afuera) sepa quien fue.
			anotarUsuario(r.Context(), usuarioID)
			ctx := context.WithValue(r.Context(), claveUsuarioID{}, usuarioID)
			siguiente.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// extraerBearer separa el token de una cabecera "Bearer <token>". El nombre del
// esquema no distingue mayusculas (RFC 7235), asi que "bearer" tambien sirve.
func extraerBearer(cabecera string) (string, bool) {
	esquema, token, haySeparador := strings.Cut(cabecera, " ")
	token = strings.TrimSpace(token)
	if !haySeparador || !strings.EqualFold(esquema, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

// responderNoAutenticado envia el 401. WWW-Authenticate es obligatorio en un 401
// segun el RFC 9110 e indica con que esquema autenticarse.
func responderNoAutenticado(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	responderError(w, http.StatusUnauthorized, "no_autenticado", "se requiere un token válido: inicia sesión", nil)
}

// usuarioAutenticado lee el id del contexto. Si no esta (un error de programacion:
// una ruta protegida sin middleware) responde 401 en vez de seguir con id 0, que
// seria el camino a mostrar datos de nadie... o de todos.
func usuarioAutenticado(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := UsuarioIDDesdeContexto(r.Context())
	if !ok {
		responderNoAutenticado(w)
	}
	return id, ok
}
