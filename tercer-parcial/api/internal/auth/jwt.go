// Package auth contiene los adaptadores de seguridad: JWT (tokens de sesion) y
// bcrypt (contrasenas). Implementan los puertos EmisorTokens y HasherContrasena
// de internal/service, que no sabe nada de estas librerias.
package auth

import (
	"fmt"
	"strconv"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/golang-jwt/jwt/v5"
)

// JWT emite y valida tokens firmados con HS256 (HMAC-SHA256).
//
// Por que un JWT permite escalar: el token lleva dentro quien es el usuario (sub)
// y hasta cuando vale (exp), firmado con el secreto. CUALQUIER replica de la API
// que conozca el secreto puede validarlo sin consultar a nadie. No hay "tabla de
// sesiones" en memoria que compartir entre replicas: eso es "sin estado".
type JWT struct {
	secreto  []byte
	duracion time.Duration
	reloj    func() time.Time // se inyecta para probar la expiracion sin dormir
	parser   *jwt.Parser
}

// NuevoJWT crea el emisor. reloj es la fuente de la hora actual (en produccion, time.Now).
func NuevoJWT(secreto []byte, duracion time.Duration, reloj func() time.Time) *JWT {
	return &JWT{
		secreto:  secreto,
		duracion: duracion,
		reloj:    reloj,
		parser: jwt.NewParser(
			// SOLO HS256. Sin esta lista, un atacante podria mandar un token con
			// "alg":"none" (sin firma) o con otro algoritmo y engañar al validador.
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			// El token DEBE traer exp: sin el, valdria para siempre.
			jwt.WithExpirationRequired(),
			// La libreria compara exp contra ESTE reloj, no contra time.Now().
			jwt.WithTimeFunc(reloj),
		),
	}
}

// Emitir crea un token para el usuario y devuelve tambien cuando expira (UTC, sin fracciones de segundo).
func (j *JWT) Emitir(usuarioID int64) (string, time.Time, error) {
	// exp e iat del JWT son segundos enteros; se trunca aqui para que el "expira_en"
	// que ve el cliente coincida exactamente con el exp que va dentro del token.
	ahora := j.reloj().UTC().Truncate(time.Second)
	expira := ahora.Add(j.duracion)

	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(usuarioID, 10), // sub: por especificacion es una cadena
		IssuedAt:  jwt.NewNumericDate(ahora),
		ExpiresAt: jwt.NewNumericDate(expira),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(j.secreto)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("no se pudo firmar el token: %w", err)
	}
	return token, expira, nil
}

// Validar comprueba firma, algoritmo y vigencia, y devuelve el id del usuario.
// Cualquier problema se reporta como domain.ErrTokenInvalido: el llamador no
// necesita (ni debe contarle al cliente) POR QUE fallo.
func (j *JWT) Validar(token string) (int64, error) {
	var claims jwt.RegisteredClaims
	_, err := j.parser.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) {
		return j.secreto, nil
	})
	if err != nil {
		return 0, fmt.Errorf("%w: %v", domain.ErrTokenInvalido, err)
	}

	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: el claim sub no es un id de usuario", domain.ErrTokenInvalido)
	}
	return id, nil
}
