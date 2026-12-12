package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/golang-jwt/jwt/v5"
)

var secretoPrueba = []byte("secreto-de-pruebas-que-tiene-mas-de-32-bytes")

// relojControlable permite "viajar en el tiempo" sin dormir la prueba.
type relojControlable struct{ ahora time.Time }

func (r *relojControlable) Ahora() time.Time { return r.ahora }

func nuevoEmisorPrueba(duracion time.Duration) (*JWT, *relojControlable) {
	reloj := &relojControlable{ahora: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	return NuevoJWT(secretoPrueba, duracion, reloj.Ahora), reloj
}

// decodificarPartes devuelve cabecera y cuerpo (claims) de un JWT como mapas.
func decodificarPartes(t *testing.T, token string) (cabecera, claims map[string]any) {
	t.Helper()
	partes := strings.Split(token, ".")
	if len(partes) != 3 {
		t.Fatalf("un JWT tiene 3 partes separadas por punto, este tiene %d: %q", len(partes), token)
	}
	decodificar := func(parte string) map[string]any {
		bruto, err := base64.RawURLEncoding.DecodeString(parte)
		if err != nil {
			t.Fatalf("base64url invalido: %v", err)
		}
		var m map[string]any
		if err := json.Unmarshal(bruto, &m); err != nil {
			t.Fatalf("JSON invalido: %v", err)
		}
		return m
	}
	return decodificar(partes[0]), decodificar(partes[1])
}

func TestEmitirYValidarIdaYVuelta(t *testing.T) {
	emisor, reloj := nuevoEmisorPrueba(time.Hour)

	token, expira, err := emisor.Emitir(42)
	if err != nil {
		t.Fatalf("Emitir fallo: %v", err)
	}
	if esperada := reloj.ahora.Add(time.Hour); !expira.Equal(esperada) {
		t.Fatalf("expira esperado %v, obtenido %v", esperada, expira)
	}
	if expira.Location() != time.UTC {
		t.Fatalf("expira debe estar en UTC, estaba en %v", expira.Location())
	}

	id, err := emisor.Validar(token)
	if err != nil {
		t.Fatalf("Validar fallo con un token recien emitido: %v", err)
	}
	if id != 42 {
		t.Fatalf("id esperado 42, obtenido %d", id)
	}
}

func TestEmitirClaimsYAlgoritmo(t *testing.T) {
	emisor, reloj := nuevoEmisorPrueba(90 * time.Minute)
	token, _, err := emisor.Emitir(7)
	if err != nil {
		t.Fatal(err)
	}

	cabecera, claims := decodificarPartes(t, token)
	if cabecera["alg"] != "HS256" {
		t.Errorf("alg esperado HS256, obtenido %v", cabecera["alg"])
	}
	if claims["sub"] != "7" {
		t.Errorf("sub debe ser el id como cadena %q, obtenido %v", "7", claims["sub"])
	}
	if iat, _ := claims["iat"].(float64); int64(iat) != reloj.ahora.Unix() {
		t.Errorf("iat esperado %d, obtenido %v", reloj.ahora.Unix(), claims["iat"])
	}
	if exp, _ := claims["exp"].(float64); int64(exp) != reloj.ahora.Add(90*time.Minute).Unix() {
		t.Errorf("exp esperado %d, obtenido %v", reloj.ahora.Add(90*time.Minute).Unix(), claims["exp"])
	}
}

func TestValidarTokenExpirado(t *testing.T) {
	emisor, reloj := nuevoEmisorPrueba(time.Hour)
	token, _, _ := emisor.Emitir(1)

	reloj.ahora = reloj.ahora.Add(time.Hour - time.Second)
	if _, err := emisor.Validar(token); err != nil {
		t.Fatalf("un segundo antes de expirar sigue siendo valido, se obtuvo %v", err)
	}

	reloj.ahora = reloj.ahora.Add(2 * time.Second) // ya paso la hora exacta
	_, err := emisor.Validar(token)
	if !errors.Is(err, domain.ErrTokenInvalido) {
		t.Fatalf("un token expirado debe dar ErrTokenInvalido, se obtuvo %v", err)
	}
}

func TestValidarRechazaTokensMalos(t *testing.T) {
	emisor, reloj := nuevoEmisorPrueba(time.Hour)
	valido, _, err := emisor.Emitir(5)
	if err != nil {
		t.Fatalf("Emitir fallo: %v", err)
	}
	partes := strings.Split(valido, ".")
	if len(partes) != 3 {
		t.Fatalf("el token emitido debe tener 3 partes, tiene %d", len(partes))
	}

	otroEmisor := NuevoJWT([]byte("otro-secreto-distinto-de-mas-de-32-bytes!!"), time.Hour, reloj.Ahora)
	firmaFalsa, _, _ := otroEmisor.Emitir(5)

	// Mismo secreto y mismos datos pero con OTRO algoritmo (HS512): debe rechazarse.
	hs512, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{
		"sub": "5", "iat": reloj.ahora.Unix(), "exp": reloj.ahora.Add(time.Hour).Unix(),
	}).SignedString(secretoPrueba)

	// Ataque clasico "alg: none": un token sin firma que dice ser del usuario 5.
	sinFirma, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "5", "iat": reloj.ahora.Unix(), "exp": reloj.ahora.Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	firmar := func(claims jwt.MapClaims) string {
		s, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secretoPrueba)
		return s
	}
	exp := reloj.ahora.Add(time.Hour).Unix()

	// Cuerpo manipulado: se cambia el sub a 1 conservando la firma original.
	cuerpoFalso := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"1","iat":1,"exp":99999999999}`))
	manipulado := partes[0] + "." + cuerpoFalso + "." + partes[2]

	casos := map[string]string{
		"cadena vacia":          "",
		"basura":                "esto-no-es-un-jwt",
		"dos partes":            partes[0] + "." + partes[1],
		"firma de otro secreto": firmaFalsa,
		"algoritmo HS512":       hs512,
		"alg none sin firma":    sinFirma,
		"cuerpo manipulado":     manipulado,
		"sin exp":               firmar(jwt.MapClaims{"sub": "5", "iat": reloj.ahora.Unix()}),
		"sub no numerico":       firmar(jwt.MapClaims{"sub": "abc", "iat": reloj.ahora.Unix(), "exp": exp}),
		"sub cero":              firmar(jwt.MapClaims{"sub": "0", "iat": reloj.ahora.Unix(), "exp": exp}),
		"sub negativo":          firmar(jwt.MapClaims{"sub": "-3", "iat": reloj.ahora.Unix(), "exp": exp}),
		"sin sub":               firmar(jwt.MapClaims{"iat": reloj.ahora.Unix(), "exp": exp}),
	}
	for nombre, token := range casos {
		t.Run(nombre, func(t *testing.T) {
			id, err := emisor.Validar(token)
			if !errors.Is(err, domain.ErrTokenInvalido) {
				t.Fatalf("se esperaba ErrTokenInvalido, se obtuvo id=%d err=%v", id, err)
			}
		})
	}
}
