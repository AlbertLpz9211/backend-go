package service

import (
	"context"

	"biblioteca/internal/domain"
)

// AutorService orquesta los casos de uso de autores.
type AutorService struct {
	repo AutorRepo // la INTERFAZ, no *repository.AutorRepo
}

func NuevoAutorService(repo AutorRepo) *AutorService {
	return &AutorService{repo: repo}
}

func (s *AutorService) Crear(ctx context.Context, a domain.Autor) (domain.Autor, error) {
	if err := a.Validar(); err != nil { // primero las reglas, después la base
		return domain.Autor{}, err
	}
	return s.repo.Crear(ctx, a)
}

func (s *AutorService) Obtener(ctx context.Context, id int64) (domain.Autor, error) {
	return s.repo.Obtener(ctx, id)
}

func (s *AutorService) Listar(ctx context.Context, texto string, pagina, tam int) (domain.Pagina[domain.Autor], error) {
	return s.repo.Listar(ctx, texto, pagina, tam)
}

func (s *AutorService) Actualizar(ctx context.Context, a domain.Autor) (domain.Autor, error) {
	if err := a.Validar(); err != nil {
		return domain.Autor{}, err
	}
	return s.repo.Actualizar(ctx, a)
}

func (s *AutorService) Eliminar(ctx context.Context, id int64) error {
	return s.repo.Eliminar(ctx, id)
}
