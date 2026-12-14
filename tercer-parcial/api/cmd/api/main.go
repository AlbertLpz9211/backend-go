// Command api inicia el servidor HTTP REST de gestion de tareas.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/diagnostico"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := ejecutar(); err != nil {
		slog.Error("error fatal al ejecutar la api", "error", err)
		os.Exit(1)
	}
}

func ejecutar() error {
	cfg, err := config.Cargar()
	if err != nil {
		return fmt.Errorf("configuracion invalida: %w", err)
	}

	// --- Registro (paso 4) ---
	// El logger se arma ANTES que cualquier otra cosa para que todo lo que sigue (la
	// conexion a Postgres, Redis...) salga ya en el formato y con la redaccion
	// elegidos. SetDefault hace que tambien el paquete "log" de la biblioteca
	// estandar y cualquier slog.Info(...) suelto usen este mismo logger.
	logger := observabilidad.NuevoLogger(os.Stdout, cfg.LogFormato, cfg.LogNivel)
	slog.SetDefault(logger)
	metricas := observabilidad.NuevasMetricas()
	slog.Info("configuracion de operacion",
		"entorno", cfg.Entorno, "log_formato", cfg.LogFormato, "log_nivel", cfg.LogNivel.String(),
		"metrics", descripcionMetrics(cfg),
		"login_intentos_max", cfg.LoginIntentosMax, "login_ventana", cfg.LoginVentana.String(),
		"salud_timeout", cfg.SaludTimeout.String(), "bcrypt_costo", cfg.BcryptCosto)

	ctx, detener := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer detener()

	pool, err := pgxpool.New(ctx, cfg.BaseDatosURL)
	if err != nil {
		return fmt.Errorf("no se pudo crear el pool de conexiones a PostgreSQL: %w", err)
	}
	defer pool.Close()

	ctxPing, cancelarPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelarPing()
	if err := pool.Ping(ctxPing); err != nil {
		return fmt.Errorf("no se pudo conectar a PostgreSQL: %w", err)
	}

	// --- Cache (opcional) ---
	// cacheResumen se queda en nil si no hay REDIS_URL: el servicio entiende nil
	// como "sin cache". Es importante declararla con el tipo de la INTERFAZ: si
	// guardaramos aqui un *cache.ResumenRedis nil, la interfaz ya no seria nil.
	var cacheResumen service.CacheResumen
	sondas := map[string]func(context.Context) error{
		"bd": pool.Ping,
	}
	// limite de tasa del login: en memoria por omision; con Redis, compartido entre replicas.
	var limite service.LimitadorIntentos = limitador.NuevoMemoria(time.Now)
	var sondaCache func(context.Context) error // se completa mas abajo, cuando exista tareasSvc
	if cfg.RedisURL != "" {
		clienteRedis, err := cache.AbrirRedis(cfg.RedisURL)
		if err != nil {
			return fmt.Errorf("configuracion invalida: %w", err)
		}
		defer clienteRedis.Close()

		resumenRedis := cache.NuevoResumenRedis(clienteRedis)
		cacheResumen = resumenRedis
		sondaCache = resumenRedis.Sonda
		// Redis compartido para el limite de tasa, con la memoria como respaldo: si
		// Redis cae, el limite no desaparece (se degrada a por-replica y se avisa).
		limite = limitador.ConRespaldo(limitador.NuevoRedis(clienteRedis), limitador.NuevoMemoria(time.Now), logger)

		// Redis apagado al arrancar NO impide arrancar la API (degradacion
		// elegante): se avisa y se sigue. El cliente reconecta solo cuando vuelva.
		ctxRedis, cancelarRedis := context.WithTimeout(ctx, 2*time.Second)
		if err := resumenRedis.Sonda(ctxRedis); err != nil {
			slog.Warn("Redis no responde al arrancar; la API funciona sin cache hasta que vuelva", "error", err)
		} else {
			slog.Info("cache Redis conectada", "ttl_resumen", cfg.ResumenTTL.String())
		}
		cancelarRedis()
	} else {
		slog.Info("REDIS_URL no definida: la API corre sin cache")
		slog.Warn("limite de tasa del login EN MEMORIA: cada replica cuenta por su lado y un reinicio borra los contadores (con REDIS_URL se comparte)")
	}

	// --- Autenticacion ---
	// El coste de bcrypt sale de BCRYPT_COSTO (por omision 12). Por debajo de 12 la API
	// arranca, pero lo dice: es un valor flojo para produccion.
	if cfg.BcryptCosto < 12 {
		slog.Warn("BCRYPT_COSTO por debajo de lo recomendado (12): las contrasenas serian mas baratas de atacar",
			"bcrypt_costo", cfg.BcryptCosto, "recomendado", 12)
	}
	hasher := auth.NuevoBcrypt(cfg.BcryptCosto)
	emisor := auth.NuevoJWT([]byte(cfg.JWTSecreto), cfg.JWTDuracion, time.Now)
	authSvc, err := service.NuevoAuthService(repository.NuevoUsuarioRepoPG(pool), hasher, emisor)
	if err != nil {
		return fmt.Errorf("no se pudo crear el servicio de autenticacion: %w", err)
	}

	tareasSvc := service.NuevoTareaService(repository.NuevoTareaRepoPG(pool), cacheResumen, cfg.ResumenTTL, logger)

	// La sonda de la cache dice "error" en DOS casos: Redis no contesta, o Redis
	// contesta pero hay resumenes posiblemente obsoletos (ver TareaService.ResumenesSospechosos).
	// Asi la herencia del paso 3 SE VE en /salud y, por el cambio de estado, en el log.
	if sondaCache != nil {
		sondas["cache"] = func(ctx context.Context) error {
			if err := sondaCache(ctx); err != nil {
				return err
			}
			if n := tareasSvc.ResumenesSospechosos(); n > 0 {
				return fmt.Errorf("%d resumen(es) en cache posiblemente obsoleto(s) tras un fallo de invalidacion", n)
			}
			return nil
		}
	}

	enrutador := httpapi.NuevoEnrutador(httpapi.Dependencias{
		Tareas:           tareasSvc,
		Auth:             authSvc,
		CORSOrigenes:     cfg.CORSOrigenes,
		Sondas:           sondas,
		Log:              logger,
		Metricas:         metricas,
		Entorno:          cfg.Entorno,
		MetricsToken:     cfg.MetricsToken,
		SaludPlazo:       cfg.SaludTimeout,
		Limitador:        limite,
		LoginIntentosMax: cfg.LoginIntentosMax,
		LoginVentana:     cfg.LoginVentana,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Puerto,
		Handler:           enrutador,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// --- pprof (sesion 23) ---
	// Servidor APARTE, solo si PPROF_DIRECCION esta definida (ver diagnostico.NuevoServidorPprof
	// para el por que). Si no se define, esta variable es nil y no pasa nada. Un fallo de
	// pprof se registra pero NO tumba la API: es una herramienta de diagnostico, no el servicio.
	if srvPprof := diagnostico.NuevoServidorPprofDeEntorno(logger); srvPprof != nil {
		go func() {
			slog.Info("pprof escuchando (servidor aparte, no es la API publica)", "pprof_direccion", srvPprof.Addr)
			if err := srvPprof.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("pprof no pudo arrancar", "error", err)
			}
		}()
		defer srvPprof.Close()
	}

	errSrv := make(chan error, 1)
	go func() {
		slog.Info("servidor HTTP escuchando", "puerto", cfg.Puerto)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errSrv <- err
		}
		close(errSrv)
	}()

	select {
	case err := <-errSrv:
		return err
	case <-ctx.Done():
		slog.Info("señal de apagado recibida, cerrando servidor")
		ctxApagado, cancelarApagado := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelarApagado()
		if err := srv.Shutdown(ctxApagado); err != nil {
			return fmt.Errorf("error durante el apagado ordenado: %w", err)
		}
		slog.Info("servidor detenido correctamente")
		return nil
	}
}

// descripcionMetrics resume, para el log de arranque, quien puede leer /metrics.
// Nunca imprime el token.
func descripcionMetrics(cfg config.Config) string {
	switch {
	case cfg.MetricsToken != "":
		return "protegido con METRICS_TOKEN"
	case cfg.Entorno == "desarrollo":
		return "abierto (desarrollo, sin METRICS_TOKEN)"
	default:
		return "no expuesto (404): defina METRICS_TOKEN para activarlo"
	}
}
