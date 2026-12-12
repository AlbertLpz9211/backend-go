// Comando api: el PUNTO DE ENTRADA. Su único trabajo es CABLEAR las piezas
// (inyección de dependencias a mano) y arrancar el servidor. Aquí no hay
// reglas de negocio ni SQL: si ves un SELECT en main.go, algo está mal.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"biblioteca/internal/config"
	"biblioteca/internal/httpapi"
	"biblioteca/internal/repository"
	"biblioteca/internal/service"
)

func main() {
	// run devuelve error en vez de llamar os.Exit en mil lugares: así los defer
	// SÍ se ejecutan (os.Exit los salta) y main queda en tres líneas.
	if err := run(); err != nil {
		slog.Error("la API terminó con error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// 1. Configuración desde el entorno.
	cfg, err := config.Cargar()
	if err != nil {
		return err
	}

	// 2. Un contexto que se cancela con Ctrl+C (SIGINT) o con docker stop (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 3. El pool de conexiones: UNO para toda la app, compartido por todos.
	pool, err := repository.NuevoPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	slog.Info("conectado a PostgreSQL")

	// 4. Cableado de adentro hacia afuera: repo → servicio → handler.
	//    Cada pieza RECIBE lo que necesita; ninguna lo crea por su cuenta.
	autorSvc := service.NuevoAutorService(repository.NuevoAutorRepo(pool))
	libroSvc := service.NuevoLibroService(repository.NuevoLibroRepo(pool))
	prestamoSvc := service.NuevoPrestamoService(repository.NuevoPrestamoRepo(pool))

	router := httpapi.NuevoRouter(httpapi.Handlers{
		Autores:   httpapi.NuevoAutoresHandler(autorSvc),
		Libros:    httpapi.NuevoLibrosHandler(libroSvc),
		Prestamos: httpapi.NuevoPrestamosHandler(prestamoSvc),
		DB:        pool,
	})

	// 5. El servidor, con tiempos límite: sin ellos un cliente lento puede
	//    quedarse con una conexión abierta para siempre (ataque Slowloris).
	srv := &http.Server{
		Addr:              ":" + cfg.Puerto,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// 6. Arrancamos en una GORUTINA para que main pueda quedarse esperando la señal.
	errSrv := make(chan error, 1)
	go func() {
		slog.Info("servidor escuchando", "puerto", cfg.Puerto)
		errSrv <- srv.ListenAndServe()
	}()

	// 7. Esperamos lo que pase primero: que el servidor falle o que nos pidan apagar.
	select {
	case err := <-errSrv:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("apagando: termino las peticiones en curso…")
	}

	// 8. Apagado ORDENADO: deja de aceptar conexiones nuevas y espera hasta 10 s
	//    a que terminen las que están en curso. Después corre el defer pool.Close().
	ctxApagado, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctxApagado)
}
