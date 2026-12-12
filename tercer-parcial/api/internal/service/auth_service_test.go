package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// usuarioRepoFalso es un doble en memoria del PUERTO UsuarioRepo.
type usuarioRepoFalso struct {
	porCorreo map[string]domain.Usuario
	siguiente int64
	err       error // si no es nil, todas las operaciones fallan con este error
}

func nuevoUsuarioRepoFalso() *usuarioRepoFalso {
	return &usuarioRepoFalso{porCorreo: make(map[string]domain.Usuario), siguiente: 1}
}

func (r *usuarioRepoFalso) Crear(_ context.Context, u domain.Usuario) (domain.Usuario, error) {
	if r.err != nil {
		return domain.Usuario{}, r.err
	}
	if _, existe := r.porCorreo[u.Correo]; existe {
		return domain.Usuario{}, domain.ErrDuplicado
	}
	u.ID = r.siguiente
	r.siguiente++
	r.porCorreo[u.Correo] = u
	return u, nil
}

func (r *usuarioRepoFalso) BuscarPorCorreo(_ context.Context, correo string) (domain.Usuario, error) {
	if r.err != nil {
		return domain.Usuario{}, r.err
	}
	u, ok := r.porCorreo[correo]
	if !ok {
		return domain.Usuario{}, domain.ErrNoEncontrado
	}
	return u, nil
}

func (r *usuarioRepoFalso) ObtenerPorID(_ context.Context, id int64) (domain.Usuario, error) {
	for _, u := range r.porCorreo {
		if u.ID == id {
			return u, nil
		}
	}
	return domain.Usuario{}, domain.ErrNoEncontrado
}

// hasherEspia usa bcrypt REAL (con MinCost para que la prueba sea rapida) y
// cuenta las comparaciones: sirve para demostrar que el login con un correo
// inexistente tarda lo mismo que uno existente.
type hasherEspia struct {
	HasherContrasena
	comparaciones int
}

func (h *hasherEspia) Comparar(hash, contrasena string) error {
	h.comparaciones++
	return h.HasherContrasena.Comparar(hash, contrasena)
}

type entornoAuth struct {
	svc    *AuthService
	repo   *usuarioRepoFalso
	hasher *hasherEspia
	emisor *auth.JWT
	ahora  time.Time
}

func nuevoEntornoAuth(t *testing.T) entornoAuth {
	t.Helper()
	ahora := time.Date(2026, 12, 8, 9, 30, 0, 0, time.UTC)
	repo := nuevoUsuarioRepoFalso()
	hasher := &hasherEspia{HasherContrasena: auth.NuevoBcrypt(bcrypt.MinCost)}
	emisor := auth.NuevoJWT([]byte("secreto-de-pruebas-que-tiene-mas-de-32-bytes"), 2*time.Hour, func() time.Time { return ahora })
	svc, err := NuevoAuthService(repo, hasher, emisor)
	if err != nil {
		t.Fatalf("NuevoAuthService fallo: %v", err)
	}
	hasher.comparaciones = 0 // por si el constructor comparo algo al prepararse
	return entornoAuth{svc: svc, repo: repo, hasher: hasher, emisor: emisor, ahora: ahora}
}

func registroAna() domain.Registro {
	return domain.Registro{Nombre: "  Ana Pérez ", Correo: "  Ana@UNG.mx ", Contrasena: "clave-segura-1"}
}

func TestRegistrarCreaUsuarioConHashBcrypt(t *testing.T) {
	e := nuevoEntornoAuth(t)

	u, err := e.svc.Registrar(context.Background(), registroAna())
	if err != nil {
		t.Fatalf("Registrar fallo: %v", err)
	}
	if u.ID != 1 || u.Nombre != "Ana Pérez" || u.Correo != "ana@ung.mx" {
		t.Fatalf("usuario devuelto inesperado (nombre recortado, correo en minusculas): %+v", u)
	}
	if u.HashContrasena != "" {
		t.Fatal("el usuario devuelto NO debe arrastrar el hash")
	}

	guardado := e.repo.porCorreo["ana@ung.mx"]
	if guardado.HashContrasena == "" || guardado.HashContrasena == "clave-segura-1" {
		t.Fatalf("en la base se guarda un hash, no la contrasena: %q", guardado.HashContrasena)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(guardado.HashContrasena), []byte("clave-segura-1")); err != nil {
		t.Fatalf("lo guardado debe ser un hash bcrypt valido de la contrasena: %v", err)
	}
}

func TestRegistrarValidaYNoGuarda(t *testing.T) {
	e := nuevoEntornoAuth(t)

	_, err := e.svc.Registrar(context.Background(), domain.Registro{Nombre: "", Correo: "no-es-correo", Contrasena: "corta"})
	var errs domain.ErroresValidacion
	if !errors.As(err, &errs) {
		t.Fatalf("se esperaba ErroresValidacion, se obtuvo %T (%v)", err, err)
	}
	campos := errs.MapaCampos()
	if campos["nombre"] == "" || campos["correo"] == "" || campos["contrasena"] == "" {
		t.Fatalf("faltan errores por campo: %v", campos)
	}
	if len(e.repo.porCorreo) != 0 {
		t.Fatal("un registro invalido no debe llegar al repositorio")
	}
}

func TestRegistrarCorreoRepetidoEsDuplicado(t *testing.T) {
	e := nuevoEntornoAuth(t)
	if _, err := e.svc.Registrar(context.Background(), registroAna()); err != nil {
		t.Fatal(err)
	}

	// Mismo correo con otras mayusculas: para el sistema es el MISMO correo.
	otro := domain.Registro{Nombre: "Otra Ana", Correo: "ANA@ung.MX", Contrasena: "otra-clave-123"}
	if _, err := e.svc.Registrar(context.Background(), otro); !errors.Is(err, domain.ErrDuplicado) {
		t.Fatalf("se esperaba ErrDuplicado, se obtuvo %v", err)
	}
}

func TestRegistrarPropagaErroresInesperadosDelRepositorio(t *testing.T) {
	e := nuevoEntornoAuth(t)
	e.repo.err = errors.New("bd caida")

	_, err := e.svc.Registrar(context.Background(), registroAna())
	if err == nil || errors.Is(err, domain.ErrDuplicado) {
		t.Fatalf("un fallo de la BD debe propagarse como error interno, no como duplicado: %v", err)
	}
}

func TestIniciarSesionCorrecto(t *testing.T) {
	e := nuevoEntornoAuth(t)
	registrada, _ := e.svc.Registrar(context.Background(), registroAna())

	// El correo se normaliza tambien al entrar: mayusculas y espacios no estorban.
	sesion, err := e.svc.IniciarSesion(context.Background(), EntradaLogin{Correo: " ANA@ung.mx ", Contrasena: "clave-segura-1"})
	if err != nil {
		t.Fatalf("IniciarSesion fallo: %v", err)
	}
	if sesion.Usuario.ID != registrada.ID || sesion.Usuario.Correo != "ana@ung.mx" || sesion.Usuario.HashContrasena != "" {
		t.Fatalf("usuario de la sesion inesperado: %+v", sesion.Usuario)
	}
	if esperada := e.ahora.Add(2 * time.Hour); !sesion.ExpiraEn.Equal(esperada) {
		t.Fatalf("expira_en esperado %v, obtenido %v", esperada, sesion.ExpiraEn)
	}
	id, err := e.emisor.Validar(sesion.Token)
	if err != nil || id != registrada.ID {
		t.Fatalf("el token debe ser valido y pertenecer al usuario %d: id=%d err=%v", registrada.ID, id, err)
	}
}

func TestIniciarSesionCredencialesMalasNoRevelanQueFallo(t *testing.T) {
	e := nuevoEntornoAuth(t)
	_, _ = e.svc.Registrar(context.Background(), registroAna())

	_, errContrasena := e.svc.IniciarSesion(context.Background(), EntradaLogin{Correo: "ana@ung.mx", Contrasena: "equivocada-123"})
	_, errCorreo := e.svc.IniciarSesion(context.Background(), EntradaLogin{Correo: "nadie@ung.mx", Contrasena: "clave-segura-1"})

	if !errors.Is(errContrasena, domain.ErrCredencialesInvalidas) {
		t.Fatalf("contrasena mala: se esperaba ErrCredencialesInvalidas, se obtuvo %v", errContrasena)
	}
	if !errors.Is(errCorreo, domain.ErrCredencialesInvalidas) {
		t.Fatalf("correo inexistente: se esperaba ErrCredencialesInvalidas, se obtuvo %v", errCorreo)
	}
	if errContrasena.Error() != errCorreo.Error() {
		t.Fatalf("los mensajes deben ser identicos: %q vs %q", errContrasena, errCorreo)
	}
}

func TestIniciarSesionSiempreHaceUnaComparacionBcrypt(t *testing.T) {
	// Si el correo inexistente respondiera al instante (sin bcrypt), midiendo el
	// tiempo se podria descubrir que correos estan registrados.
	e := nuevoEntornoAuth(t)
	_, _ = e.svc.Registrar(context.Background(), registroAna())
	ctx := context.Background()

	casos := map[string]EntradaLogin{
		"correo inexistente": {Correo: "nadie@ung.mx", Contrasena: "clave-segura-1"},
		"contrasena mala":    {Correo: "ana@ung.mx", Contrasena: "equivocada-123"},
		"credenciales ok":    {Correo: "ana@ung.mx", Contrasena: "clave-segura-1"},
	}
	for nombre, entrada := range casos {
		e.hasher.comparaciones = 0
		_, _ = e.svc.IniciarSesion(ctx, entrada)
		if e.hasher.comparaciones != 1 {
			t.Errorf("%s: se esperaba exactamente 1 comparacion bcrypt, hubo %d", nombre, e.hasher.comparaciones)
		}
	}
}

func TestIniciarSesionUsuarioSinHashValidoNoEntra(t *testing.T) {
	e := nuevoEntornoAuth(t)
	e.repo.porCorreo["huerfanas@invalido.local"] = domain.Usuario{ID: 9, Nombre: "Huerfanas", Correo: "huerfanas@invalido.local", HashContrasena: "!"}

	_, err := e.svc.IniciarSesion(context.Background(), EntradaLogin{Correo: "huerfanas@invalido.local", Contrasena: "!"})
	if !errors.Is(err, domain.ErrCredencialesInvalidas) {
		t.Fatalf("se esperaba ErrCredencialesInvalidas, se obtuvo %v", err)
	}
}

func TestIniciarSesionErrorDeBaseDeDatosNoSeDisfrazaDeCredencialesMalas(t *testing.T) {
	e := nuevoEntornoAuth(t)
	e.repo.err = errors.New("bd caida")

	_, err := e.svc.IniciarSesion(context.Background(), EntradaLogin{Correo: "ana@ung.mx", Contrasena: "clave-segura-1"})
	if err == nil || errors.Is(err, domain.ErrCredencialesInvalidas) {
		t.Fatalf("una BD caida es un 500, no un 401: %v", err)
	}
}

func TestIniciarSesionCamposVaciosSonCredencialesInvalidas(t *testing.T) {
	e := nuevoEntornoAuth(t)
	for _, entrada := range []EntradaLogin{{}, {Correo: "ana@ung.mx"}, {Contrasena: "x"}} {
		if _, err := e.svc.IniciarSesion(context.Background(), entrada); !errors.Is(err, domain.ErrCredencialesInvalidas) {
			t.Errorf("%+v: se esperaba ErrCredencialesInvalidas, se obtuvo %v", entrada, err)
		}
	}
}

func TestUsuarioActual(t *testing.T) {
	e := nuevoEntornoAuth(t)
	registrada, _ := e.svc.Registrar(context.Background(), registroAna())

	u, err := e.svc.UsuarioActual(context.Background(), registrada.ID)
	if err != nil || u.Correo != "ana@ung.mx" || u.Nombre != "Ana Pérez" || u.HashContrasena != "" {
		t.Fatalf("usuario actual inesperado: %+v err=%v", u, err)
	}
	if _, err := e.svc.UsuarioActual(context.Background(), 12345); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("un id inexistente (usuario borrado) debe dar ErrNoEncontrado, se obtuvo %v", err)
	}
}

func TestValidarToken(t *testing.T) {
	e := nuevoEntornoAuth(t)
	_, _ = e.svc.Registrar(context.Background(), registroAna())
	sesion, _ := e.svc.IniciarSesion(context.Background(), EntradaLogin{Correo: "ana@ung.mx", Contrasena: "clave-segura-1"})

	id, err := e.svc.ValidarToken(sesion.Token)
	if err != nil || id != 1 {
		t.Fatalf("ValidarToken: id=%d err=%v", id, err)
	}
	if _, err := e.svc.ValidarToken("basura"); !errors.Is(err, domain.ErrTokenInvalido) {
		t.Fatalf("se esperaba ErrTokenInvalido, se obtuvo %v", err)
	}
}

func TestNuevoAuthServicePropagaFalloDelHasher(t *testing.T) {
	fallido := hasherQueFalla{}
	if _, err := NuevoAuthService(nuevoUsuarioRepoFalso(), fallido, auth.NuevoJWT([]byte(strings.Repeat("s", 40)), time.Hour, time.Now)); err == nil {
		t.Fatal("si el hasher no puede preparar el hash ficticio, el constructor debe devolver el error")
	}
}

type hasherQueFalla struct{}

func (hasherQueFalla) Hashear(string) (string, error) { return "", errors.New("sin entropia") }
func (hasherQueFalla) Comparar(string, string) error  { return errors.New("no") }
