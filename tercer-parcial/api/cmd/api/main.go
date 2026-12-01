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

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config"
	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi"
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

	// Paso 1: todavia no hay base de datos. El enrutador solo sirve /salud.
	enrutador := httpapi.NuevoEnrutador(cfg.CORSOrigenes)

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
