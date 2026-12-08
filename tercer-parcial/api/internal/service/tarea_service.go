package service

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

const (
	paginaPorDefecto = 1
	limitePorDefecto = 10
	limiteMaximo     = 100
)

// EntradaCrearTarea representa los datos de entrada para crear una tarea.
type EntradaCrearTarea struct {
	Titulo      string  `json:"titulo"`
	Descripcion string  `json:"descripcion"`
	Prioridad   string  `json:"prioridad"`
	Vence       *string `json:"vence"`
}

// EntradaActualizarTarea representa el reemplazo completo de una tarea (PUT).
type EntradaActualizarTarea struct {
	Titulo      string  `json:"titulo"`
	Descripcion string  `json:"descripcion"`
	Prioridad   string  `json:"prioridad"`
	Completada  bool    `json:"completada"`
	Vence       *string `json:"vence"`
}

// EntradaParcialTarea representa la actualizacion parcial de una tarea (PATCH).
type EntradaParcialTarea struct {
	Titulo      *string                      `json:"titulo"`
	Descripcion *string                      `json:"descripcion"`
	Prioridad   *string                      `json:"prioridad"`
	Completada  *bool                        `json:"completada"`
	Vence       domain.CampoOpcional[string] `json:"vence"`
}

// TareaService implementa los casos de uso sobre tareas.
//
// Todas las operaciones reciben el id del usuario (que sale del token, nunca del
// cuerpo ni de la URL) y se lo pasan al repositorio: asi cada usuario solo puede
// ver y tocar SUS tareas.
type TareaService struct {
	repo  TareaRepo
	cache CacheResumen // nil = la API corre sin cache (no hay REDIS_URL)
	ttl   time.Duration
	log   *slog.Logger
	ahora func() time.Time // reloj inyectable (las pruebas lo adelantan)

	// sospechosos guarda, por usuario, HASTA CUANDO su resumen en cache es dudoso.
	// Un usuario entra aqui cuando fallo la invalidacion de su resumen (Redis caido
	// al escribir): la clave vieja puede seguir en Redis y reaparecer al volver.
	// Es memoria del PROCESO (ver ResumenesSospechosos para sus limites).
	sospechosos   map[int64]time.Time
	muSospechosos sync.Mutex
}

// NuevoTareaService construye el servicio.
//   - cache puede ser nil: entonces el resumen se calcula siempre en la base.
//   - ttl es cuanto vive un resumen en cache.
//   - log puede ser nil: los avisos se descartan (util en pruebas).
func NuevoTareaService(repo TareaRepo, cache CacheResumen, ttl time.Duration, log *slog.Logger) *TareaService {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &TareaService{repo: repo, cache: cache, ttl: ttl, log: log, ahora: time.Now, sospechosos: make(map[int64]time.Time)}
}

// Resumen devuelve los contadores del tablero del usuario usando el patron
// "cache-aside": primero se pregunta a la cache; si no esta (o la cache falla)
// se calcula en Postgres y se guarda en la cache para las siguientes peticiones.
//
// DEGRADACION ELEGANTE: Redis es una optimizacion, no una dependencia. Si falla,
// se registra un aviso y se sigue con Postgres; el usuario solo nota que tarda un
// poco mas. Por eso aqui ningun error de la cache se devuelve al cliente.
func (s *TareaService) Resumen(ctx context.Context, usuarioID int64) (domain.ResumenTareas, error) {
	// Si la invalidacion de ESTE usuario fallo antes (Redis caido al escribir), la
	// clave que haya en Redis puede ser vieja: no se lee de la cache, se va directo a
	// Postgres y, mas abajo, se SOBRESCRIBE la clave con el dato bueno.
	sospechoso := s.esSospechoso(usuarioID)

	if s.cache != nil && !sospechoso {
		resumen, hay, err := s.cache.Obtener(ctx, usuarioID)
		if err != nil {
			s.log.WarnContext(ctx, "cache del resumen no disponible al leer; se usa Postgres", "usuario_id", usuarioID, "error", err)
		} else if hay {
			return resumen, nil
		}
	}

	resumen, err := s.repo.Resumen(ctx, usuarioID)
	if err != nil {
		return domain.ResumenTareas{}, err
	}

	if s.cache != nil {
		if err := s.cache.Guardar(ctx, usuarioID, resumen, s.ttl); err != nil {
			s.log.WarnContext(ctx, "cache del resumen no disponible al guardar", "usuario_id", usuarioID, "error", err)
		} else if sospechoso {
			// La clave vieja ya no existe: Guardar la piso con el dato de Postgres.
			s.levantarSospecha(usuarioID)
			s.log.InfoContext(ctx, "cache del resumen reparada desde Postgres: se sobrescribio el dato posiblemente obsoleto", "usuario_id", usuarioID)
		}
	}
	return resumen, nil
}

// --- cache sospechosa (herencia del paso 3) ---------------------------------
//
// EL PROBLEMA: con Redis caido, una escritura guarda la tarea en Postgres pero no
// puede borrar el resumen cacheado. Al volver Redis (que recarga su copia en disco)
// reaparece el resumen VIEJO y se sirve hasta que venza el TTL.
//
// LA MITIGACION (sencilla y con limites honestos): cuando la invalidacion falla,
// el servicio anota "el resumen de este usuario es sospechoso". Mientras la marca
// viva, ese usuario NO lee de la cache: lee de Postgres y reescribe la clave.
//
// LIMITES: (1) la marca vive en la memoria de ESTA replica: otra replica que no vio
// el fallo no la conoce; (2) se pierde si el proceso se reinicia; (3) solo cubre
// escrituras hechas CON Redis caido, no todas las causas posibles de dato viejo.
// El TTL sigue siendo la red de seguridad final.

// marcarSospechoso anota que el resumen del usuario es dudoso. La marca caduca al
// cabo de un TTL: una clave vieja solo puede vivir en Redis un TTL como maximo, asi
// que pasado ese plazo ya no existe y seguir desconfiando serviria de nada.
func (s *TareaService) marcarSospechoso(usuarioID int64) {
	s.muSospechosos.Lock()
	defer s.muSospechosos.Unlock()
	s.sospechosos[usuarioID] = s.ahora().Add(s.ttl)
}

func (s *TareaService) esSospechoso(usuarioID int64) bool {
	s.muSospechosos.Lock()
	defer s.muSospechosos.Unlock()
	hasta, hay := s.sospechosos[usuarioID]
	if hay && !s.ahora().Before(hasta) {
		delete(s.sospechosos, usuarioID)
		return false
	}
	return hay
}

func (s *TareaService) levantarSospecha(usuarioID int64) {
	s.muSospechosos.Lock()
	defer s.muSospechosos.Unlock()
	delete(s.sospechosos, usuarioID)
}

// ResumenesSospechosos dice cuantos usuarios tienen hoy un resumen en cache
// dudoso. /salud lo usa para marcar la cache como degradada mientras haya alguno:
// asi la situacion SE VE desde fuera, no solo en el log.
func (s *TareaService) ResumenesSospechosos() int {
	s.muSospechosos.Lock()
	defer s.muSospechosos.Unlock()
	ahora := s.ahora()
	for id, hasta := range s.sospechosos {
		if !ahora.Before(hasta) {
			delete(s.sospechosos, id)
		}
	}
	return len(s.sospechosos)
}

// invalidarResumen borra el resumen en cache del usuario. Se llama DESPUES de una
// escritura exitosa en la base: el dato guardado ya cambio, asi que el resumen
// cacheado quedo viejo.
//
// Si Redis falla aqui no se devuelve error: la tarea YA se guardo y fallarle al
// usuario seria enganoso. El dato viejo desaparecera solo cuando venza el TTL;
// por eso el TTL es la red de seguridad de toda cache con invalidacion.
func (s *TareaService) invalidarResumen(ctx context.Context, usuarioID int64) {
	if s.cache == nil {
		return
	}
	// WithoutCancel: si el cliente cierra la conexion justo ahora, la invalidacion
	// debe completarse igual (con su propio limite de tiempo).
	ctxInv, cancelar := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancelar()
	if err := s.cache.Invalidar(ctxInv, usuarioID); err != nil {
		// Ademas de avisar, se MARCA el resumen de este usuario como sospechoso (ver
		// "cache sospechosa" arriba): la proxima lectura ira a Postgres.
		s.marcarSospechoso(usuarioID)
		s.log.WarnContext(ctx, "no se pudo invalidar el resumen en cache; se marca sospechoso y se leera de Postgres hasta repararlo",
			"usuario_id", usuarioID, "cache_sospechosa", true, "error", err)
	}
}

// Crear valida y persiste una nueva tarea, asignando prioridad media si viene vacia.
func (s *TareaService) Crear(ctx context.Context, usuarioID int64, in EntradaCrearTarea) (domain.Tarea, error) {
	prioridad := strings.TrimSpace(in.Prioridad)
	if prioridad == "" {
		prioridad = string(domain.PrioridadMedia)
	}

	tarea := domain.Tarea{
		Titulo:      strings.TrimSpace(in.Titulo),
		Descripcion: in.Descripcion,
		Prioridad:   domain.Prioridad(prioridad),
		Completada:  false,
		Vence:       in.Vence,
	}
	if err := tarea.Validar(); err != nil {
		return domain.Tarea{}, err
	}

	creada, err := s.repo.Crear(ctx, usuarioID, tarea)
	if err != nil {
		return domain.Tarea{}, err
	}
	s.invalidarResumen(ctx, usuarioID)
	return creada, nil
}

// Obtener recupera una tarea por su identificador.
func (s *TareaService) Obtener(ctx context.Context, usuarioID, id int64) (domain.Tarea, error) {
	return s.repo.Obtener(ctx, usuarioID, id)
}

// Listar aplica valores por defecto al filtro y devuelve la pagina de tareas.
func (s *TareaService) Listar(ctx context.Context, usuarioID int64, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error) {
	if f.Pagina <= 0 {
		f.Pagina = paginaPorDefecto
	}
	if f.Limite <= 0 {
		f.Limite = limitePorDefecto
	} else if f.Limite > limiteMaximo {
		f.Limite = limiteMaximo
	}
	if f.Orden == "" {
		f.Orden = domain.OrdenCreadaDesc
	}
	f.Texto = strings.TrimSpace(f.Texto)

	return s.repo.Listar(ctx, usuarioID, f)
}

// Actualizar reemplaza todos los campos editables de una tarea existente.
func (s *TareaService) Actualizar(ctx context.Context, usuarioID, id int64, in EntradaActualizarTarea) (domain.Tarea, error) {
	tarea := domain.Tarea{
		ID:          id,
		Titulo:      strings.TrimSpace(in.Titulo),
		Descripcion: in.Descripcion,
		Prioridad:   domain.Prioridad(strings.TrimSpace(in.Prioridad)),
		Completada:  in.Completada,
		Vence:       in.Vence,
	}
	if err := tarea.Validar(); err != nil {
		return domain.Tarea{}, err
	}

	actualizada, err := s.repo.Actualizar(ctx, usuarioID, tarea)
	if err != nil {
		return domain.Tarea{}, err
	}
	s.invalidarResumen(ctx, usuarioID)
	return actualizada, nil
}

// ActualizarParcial modifica unicamente los campos presentes en la entrada.
func (s *TareaService) ActualizarParcial(ctx context.Context, usuarioID, id int64, in EntradaParcialTarea) (domain.Tarea, error) {
	actual, err := s.repo.Obtener(ctx, usuarioID, id)
	if err != nil {
		return domain.Tarea{}, err
	}

	if in.Titulo != nil {
		actual.Titulo = strings.TrimSpace(*in.Titulo)
	}
	if in.Descripcion != nil {
		actual.Descripcion = *in.Descripcion
	}
	if in.Prioridad != nil {
		actual.Prioridad = domain.Prioridad(strings.TrimSpace(*in.Prioridad))
	}
	if in.Completada != nil {
		actual.Completada = *in.Completada
	}
	if in.Vence.Presente {
		actual.Vence = in.Vence.Valor
	}

	if err := actual.Validar(); err != nil {
		return domain.Tarea{}, err
	}

	actualizada, err := s.repo.Actualizar(ctx, usuarioID, actual)
	if err != nil {
		return domain.Tarea{}, err
	}
	s.invalidarResumen(ctx, usuarioID)
	return actualizada, nil
}

// Eliminar borra una tarea por su identificador.
func (s *TareaService) Eliminar(ctx context.Context, usuarioID, id int64) error {
	if err := s.repo.Eliminar(ctx, usuarioID, id); err != nil {
		return err
	}
	s.invalidarResumen(ctx, usuarioID)
	return nil
}
