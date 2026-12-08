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
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi"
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
	if cfg.RedisURL != "" {
		clienteRedis, err := cache.AbrirRedis(cfg.RedisURL)
		if err != nil {
			return fmt.Errorf("configuracion invalida: %w", err)
		}
		defer clienteRedis.Close()

		resumenRedis := cache.NuevoResumenRedis(clienteRedis)
		cacheResumen = resumenRedis
		sondas["cache"] = resumenRedis.Sonda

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
	}

	// --- Autenticacion ---
	// bcrypt con coste 0 = el coste por defecto de la libreria (el de produccion).
	hasher := auth.NuevoBcrypt(0)
	emisor := auth.NuevoJWT([]byte(cfg.JWTSecreto), cfg.JWTDuracion, time.Now)
	authSvc, err := service.NuevoAuthService(repository.NuevoUsuarioRepoPG(pool), hasher, emisor)
	if err != nil {
		return fmt.Errorf("no se pudo crear el servicio de autenticacion: %w", err)
	}

	tareasSvc := service.NuevoTareaService(repository.NuevoTareaRepoPG(pool), cacheResumen, cfg.ResumenTTL, slog.Default())
	enrutador := httpapi.NuevoEnrutador(httpapi.Dependencias{
		Tareas:       tareasSvc,
		Auth:         authSvc,
		CORSOrigenes: cfg.CORSOrigenes,
		Sondas:       sondas,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Puerto,
		Handler:           enrutador,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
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
