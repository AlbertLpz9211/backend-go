// Package repository es la ÚNICA capa que habla SQL. Conoce pgx; no conoce HTTP.
//
// Su trabajo: convertir llamadas de Go ("dame el libro 7") en SQL, y convertir
// filas y errores de PostgreSQL en structs y errores del dominio.
package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NuevoPool abre un POOL de conexiones: un estacionamiento de conexiones ya
// abiertas. Cada consulta toma una prestada y la devuelve al terminar, así no se
// paga el costo de conectarse (TCP + autenticación) en cada petición HTTP.
func NuevoPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("cadena de conexión inválida: %w", err)
	}
	cfg.MaxConns = 10                      // tope de conexiones simultáneas
	cfg.MinConns = 2                       // siempre listas, aunque no haya tráfico
	cfg.MaxConnLifetime = 30 * time.Minute // se reciclan para no envejecer
	cfg.MaxConnIdleTime = 5 * time.Minute  // si nadie las usa, se cierran

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("crear pool: %w", err)
	}

	// NewWithConfig abre las conexiones en SEGUNDO PLANO y no espera ni reporta
	// si fallan. Ping obliga a probar ya, para fallar al arrancar y no en la
	// primera petición de un usuario.
	ctxPing, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(ctxPing); err != nil {
		pool.Close()
		return nil, fmt.Errorf("la base no responde: %w", err)
	}
	return pool, nil
}
