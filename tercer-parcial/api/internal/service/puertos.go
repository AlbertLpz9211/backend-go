// Package service contiene los casos de uso de gestion de tareas.
package service

import (
	"context"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// TareaRepo define el puerto de persistencia requerido por el servicio de tareas.
type TareaRepo interface {
	Crear(ctx context.Context, t domain.Tarea) (domain.Tarea, error)
	Obtener(ctx context.Context, id int64) (domain.Tarea, error)
	Listar(ctx context.Context, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error)
	Actualizar(ctx context.Context, t domain.Tarea) (domain.Tarea, error)
	Eliminar(ctx context.Context, id int64) error
}

