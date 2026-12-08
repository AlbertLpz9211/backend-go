package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// contrasenaFicticia sirve solo para fabricar el hash "de relleno" (ver IniciarSesion).
const contrasenaFicticia = "contraseña-ficticia-que-nadie-usa"

// EntradaLogin son las credenciales que llegan al iniciar sesion.
type EntradaLogin struct {
	Correo     string `json:"correo"`
	Contrasena string `json:"contrasena"`
}

// Sesion es el resultado de un inicio de sesion correcto. Sus claves JSON son
// justo las que espera el cliente: token, expira_en y usuario.
type Sesion struct {
	Token    string         `json:"token"`
	ExpiraEn time.Time      `json:"expira_en"`
	Usuario  domain.Usuario `json:"usuario"`
}

// AuthService implementa el registro, el inicio de sesion y la validacion de tokens.
type AuthService struct {
	usuarios UsuarioRepo
	hasher   HasherContrasena
	tokens   EmisorTokens
	// hashFicticio es un hash bcrypt valido de una contrasena que nadie conoce; se
	// calcula UNA vez al arrancar. Ver IniciarSesion para que sirve.
	hashFicticio string
}

// NuevoAuthService construye el servicio. Falla si no puede preparar el hash ficticio.
func NuevoAuthService(usuarios UsuarioRepo, hasher HasherContrasena, tokens EmisorTokens) (*AuthService, error) {
	hashFicticio, err := hasher.Hashear(contrasenaFicticia)
	if err != nil {
		return nil, fmt.Errorf("no se pudo preparar el hash ficticio: %w", err)
	}
	return &AuthService{usuarios: usuarios, hasher: hasher, tokens: tokens, hashFicticio: hashFicticio}, nil
}

// Registrar valida los datos, guarda el HASH de la contrasena y crea el usuario.
// Devuelve domain.ErrDuplicado si el correo ya esta registrado.
func (s *AuthService) Registrar(ctx context.Context, in domain.Registro) (domain.Usuario, error) {
	if err := in.Validar(); err != nil {
		return domain.Usuario{}, err
	}

	hash, err := s.hasher.Hashear(in.Contrasena)
	if err != nil {
		return domain.Usuario{}, fmt.Errorf("no se pudo proteger la contraseña: %w", err)
	}

	// No se hace "primero buscar si existe y luego crear": entre una y otra
	// consulta otro registro podria colarse. La unicidad la impone el indice UNIQUE
	// de la base y el repositorio la traduce a domain.ErrDuplicado.
	creado, err := s.usuarios.Crear(ctx, domain.Usuario{
		Nombre:         strings.TrimSpace(in.Nombre),
		Correo:         domain.NormalizarCorreo(in.Correo),
		HashContrasena: hash,
	})
	if err != nil {
		return domain.Usuario{}, err
	}
	creado.HashContrasena = "" // el hash no sale de esta capa
	return creado, nil
}

// IniciarSesion comprueba las credenciales y, si son correctas, emite un token.
func (s *AuthService) IniciarSesion(ctx context.Context, in EntradaLogin) (Sesion, error) {
	usuario, err := s.usuarios.BuscarPorCorreo(ctx, domain.NormalizarCorreo(in.Correo))

	// Se compara contra el hash del usuario; si el correo NO existe, contra el hash
	// ficticio. Asi SIEMPRE se ejecuta un bcrypt (que es lento a proposito) y la
	// respuesta tarda lo mismo exista o no el correo. Sin esto, un atacante mediria
	// los tiempos para descubrir que correos estan registrados (enumeracion de usuarios).
	hash := s.hashFicticio
	existe := err == nil
	switch {
	case existe:
		hash = usuario.HashContrasena
	case errors.Is(err, domain.ErrNoEncontrado):
		// correo desconocido: sigue con el hash ficticio
	default:
		return Sesion{}, err // la base de datos fallo: es un error nuestro (500), no del usuario (401)
	}
	errComparacion := s.hasher.Comparar(hash, in.Contrasena)

	// Un solo error para "correo inexistente" y "contrasena incorrecta".
	if !existe || errComparacion != nil {
		return Sesion{}, domain.ErrCredencialesInvalidas
	}

	token, expira, err := s.tokens.Emitir(usuario.ID)
	if err != nil {
		return Sesion{}, fmt.Errorf("no se pudo emitir el token: %w", err)
	}
	usuario.HashContrasena = ""
	return Sesion{Token: token, ExpiraEn: expira, Usuario: usuario}, nil
}

// UsuarioActual devuelve los datos del usuario dueño del token. Devuelve
// domain.ErrNoEncontrado si la cuenta ya no existe aunque el token siga vigente.
func (s *AuthService) UsuarioActual(ctx context.Context, usuarioID int64) (domain.Usuario, error) {
	usuario, err := s.usuarios.ObtenerPorID(ctx, usuarioID)
	if err != nil {
		return domain.Usuario{}, err
	}
	usuario.HashContrasena = ""
	return usuario, nil
}

// ValidarToken devuelve el id de usuario de un token valido (lo usa el middleware HTTP).
func (s *AuthService) ValidarToken(token string) (int64, error) {
	return s.tokens.Validar(token)
}
