// Package service contiene los casos de uso: tareas, autenticacion y resumen.
//
// Regla de dependencias: este paquete NO conoce SQL, HTTP, Redis ni JWT. Solo
// conoce las interfaces ("puertos") de este archivo; los paquetes repository,
// cache y auth las implementan ("adaptadores"). Gracias a eso las pruebas del
// servicio usan dobles en memoria y el servicio no cambia si cambia la tecnologia.
package service

import (
	"context"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// TareaRepo es el puerto de persistencia de tareas.
//
// OJO (aislamiento por usuario): TODOS los metodos reciben el id del usuario.
// Una tarea ajena es indistinguible de una inexistente: ambas dan ErrNoEncontrado.
type TareaRepo interface {
	Crear(ctx context.Context, usuarioID int64, t domain.Tarea) (domain.Tarea, error)
	Obtener(ctx context.Context, usuarioID, id int64) (domain.Tarea, error)
	Listar(ctx context.Context, usuarioID int64, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error)
	Actualizar(ctx context.Context, usuarioID int64, t domain.Tarea) (domain.Tarea, error)
	Eliminar(ctx context.Context, usuarioID, id int64) error
	Resumen(ctx context.Context, usuarioID int64) (domain.ResumenTareas, error)
}

// UsuarioRepo es el puerto de persistencia de usuarios.
type UsuarioRepo interface {
	// Crear devuelve domain.ErrDuplicado si el correo ya existe.
	Crear(ctx context.Context, u domain.Usuario) (domain.Usuario, error)
	// BuscarPorCorreo devuelve domain.ErrNoEncontrado si no hay tal correo.
	BuscarPorCorreo(ctx context.Context, correo string) (domain.Usuario, error)
	ObtenerPorID(ctx context.Context, id int64) (domain.Usuario, error)
}

// CacheResumen es el puerto de la cache del resumen (por usuario).
// Un error de la cache NUNCA debe tumbar una peticion: el servicio lo registra y
// sigue leyendo de la base de datos.
type CacheResumen interface {
	// Obtener devuelve (resumen, true, nil) si hay dato; (_, false, nil) si no hay.
	Obtener(ctx context.Context, usuarioID int64) (domain.ResumenTareas, bool, error)
	Guardar(ctx context.Context, usuarioID int64, r domain.ResumenTareas, ttl time.Duration) error
	Invalidar(ctx context.Context, usuarioID int64) error
}

// HasherContrasena es el puerto para guardar y comprobar contrasenas.
type HasherContrasena interface {
	Hashear(contrasena string) (string, error)
	// Comparar devuelve nil solo si la contrasena corresponde al hash.
	Comparar(hash, contrasena string) error
}

// EmisorTokens es el puerto para crear y validar tokens de sesion.
type EmisorTokens interface {
	Emitir(usuarioID int64) (token string, expira time.Time, err error)
	// Validar devuelve el id de usuario o un error que envuelve domain.ErrTokenInvalido.
	Validar(token string) (usuarioID int64, err error)
}

// LimitadorIntentos es el puerto del limite de tasa del login: cuenta intentos
// FALLIDOS por clave (correo + IP) dentro de una ventana fija.
type LimitadorIntentos interface {
	// Fallos devuelve cuantos fallos hay vigentes y cuanto falta para que la
	// ventana se cierre (y el contador vuelva a cero).
	Fallos(ctx context.Context, clave string) (int, time.Duration, error)
	// RegistrarFallo suma un fallo. El primero de una ventana la abre.
	RegistrarFallo(ctx context.Context, clave string, ventana time.Duration) error
	// Limpiar borra el contador (se llama tras un login exitoso).
	Limpiar(ctx context.Context, clave string) error
}
