package httpapi

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"golang.org/x/crypto/bcrypt"
)

// Ids de los dos usuarios que registra nuevoEntornoHTTP (en este orden).
const (
	e2eAnaID int64 = 1
	e2eBobID int64 = 2
)

const secretoHTTP = "secreto-de-pruebas-http-con-mas-de-32-bytes!"

// usuarioRepoHTTP es un doble en memoria del puerto UsuarioRepo.
type usuarioRepoHTTP struct {
	mu        sync.Mutex
	porCorreo map[string]domain.Usuario
	siguiente int64
}

func (r *usuarioRepoHTTP) Crear(_ context.Context, u domain.Usuario) (domain.Usuario, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, existe := r.porCorreo[u.Correo]; existe {
		return domain.Usuario{}, domain.ErrDuplicado
	}
	u.ID = r.siguiente
	r.siguiente++
	r.porCorreo[u.Correo] = u
	return u, nil
}

func (r *usuarioRepoHTTP) BuscarPorCorreo(_ context.Context, correo string) (domain.Usuario, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.porCorreo[correo]; ok {
		return u, nil
	}
	return domain.Usuario{}, domain.ErrNoEncontrado
}

func (r *usuarioRepoHTTP) ObtenerPorID(_ context.Context, id int64) (domain.Usuario, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.porCorreo {
		if u.ID == id {
			return u, nil
		}
	}
	return domain.Usuario{}, domain.ErrNoEncontrado
}

// borrar quita un usuario (simula una cuenta eliminada con un token aun vigente).
func (r *usuarioRepoHTTP) borrar(correo string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.porCorreo, correo)
}

// entornoHTTP agrupa el enrutador REAL con los servicios REALES (JWT y bcrypt
// incluidos) y solo dobles en memoria para la base de datos y la cache.
type entornoHTTP struct {
	router     http.Handler
	repoTareas *repoFalsoHTTP
	repoUsers  *usuarioRepoHTTP
	emisor     *auth.JWT
	reloj      *time.Time // se puede adelantar para probar tokens expirados
	tokenAna   string
	tokenBob   string
}

// nuevoEntornoHTTP arma la API y registra a Ana (id 1) y a Bob (id 2) con sus tokens.
// Solo bcrypt usa MinCost (inyectado por parametro) para que las pruebas sean rapidas.
func nuevoEntornoHTTP(t *testing.T) *entornoHTTP {
	t.Helper()
	return construirEntorno(t, nil)
}

func construirEntorno(t *testing.T, sondas map[string]func(context.Context) error) *entornoHTTP {
	t.Helper()
	ahora := time.Now().UTC().Truncate(time.Second)
	e := &entornoHTTP{
		repoTareas: nuevoRepoFalsoHTTP(),
		repoUsers:  &usuarioRepoHTTP{porCorreo: make(map[string]domain.Usuario), siguiente: 1},
		reloj:      &ahora,
	}
	e.emisor = nuevoEmisor(secretoHTTP, e.reloj)

	authSvc, err := service.NuevoAuthService(e.repoUsers, auth.NuevoBcrypt(bcrypt.MinCost), e.emisor)
	if err != nil {
		t.Fatalf("NuevoAuthService: %v", err)
	}
	tareasSvc := service.NuevoTareaService(e.repoTareas, nil, 0, nil)
	e.router = NuevoEnrutador(Dependencias{
		Tareas:       tareasSvc,
		Auth:         authSvc,
		CORSOrigenes: []string{"http://localhost:5173"},
		Sondas:       sondas,
	})

	registrar := func(nombre, correo string, idEsperado int64) string {
		u, err := authSvc.Registrar(context.Background(), domain.Registro{Nombre: nombre, Correo: correo, Contrasena: "clave-segura-1"})
		if err != nil || u.ID != idEsperado {
			t.Fatalf("no se pudo registrar a %s con id %d: id=%d err=%v", nombre, idEsperado, u.ID, err)
		}
		sesion, err := authSvc.IniciarSesion(context.Background(), service.EntradaLogin{Correo: correo, Contrasena: "clave-segura-1"})
		if err != nil {
			t.Fatalf("login de %s: %v", nombre, err)
		}
		return sesion.Token
	}
	e.tokenAna = registrar("Ana", "ana@ung.mx", e2eAnaID)
	e.tokenBob = registrar("Bob", "bob@ung.mx", e2eBobID)
	return e
}

// conSesion devuelve un manejador que agrega "Authorization: Bearer <token>" a
// cada peticion que no traiga ya una cabecera Authorization propia.
func (e *entornoHTTP) conSesion(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		e.router.ServeHTTP(w, r)
	})
}

// nuevoEmisor crea un emisor JWT (vigencia de 1 hora) cuyo reloj es la variable
// indicada: moviendola se "viaja en el tiempo" sin dormir la prueba.
func nuevoEmisor(secreto string, reloj *time.Time) *auth.JWT {
	return auth.NuevoJWT([]byte(secreto), time.Hour, func() time.Time { return *reloj })
}
