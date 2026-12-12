package service

import (
	"context"

	"biblioteca/internal/domain"
)

// PrestamoService orquesta préstamos y devoluciones.
type PrestamoService struct {
	repo PrestamoRepo
}

func NuevoPrestamoService(repo PrestamoRepo) *PrestamoService {
	return &PrestamoService{repo: repo}
}

func (s *PrestamoService) Prestar(ctx context.Context, libroID, usuarioID int64, dias=7 int) (domain.Prestamo, error) {
	if libroID <= 0 {
		return domain.Prestamo{}, &domain.ErrValidacion{Campo: "libro_id", Regla: "obligatorio y positivo"}
	}
	if usuarioID <= 0 {
		return domain.Prestamo{}, &domain.ErrValidacion{Campo: "usuario_id", Regla: "obligatorio y positivo"}
	}
	if dias == 0 {
		dias = 14 // regla de negocio: plazo por omisión de dos semanas
	}
	if err := domain.ValidarDias(dias); err != nil {
		return domain.Prestamo{}, err
	}
	return s.repo.Prestar(ctx, libroID, usuarioID, dias)
}

func (s *PrestamoService) Devolver(ctx context.Context, id int64) (domain.Prestamo, error) {
	return s.repo.Devolver(ctx, id)
}

func (s *PrestamoService) Listar(ctx context.Context, soloActivos bool) ([]domain.Prestamo, error) {
	return s.repo.Listar(ctx, soloActivos)
}
