package service

import (
	"context"

	"biblioteca/internal/domain"
)

// LibroService orquesta los casos de uso de libros.
type LibroService struct {
	repo LibroRepo
}

func NuevoLibroService(repo LibroRepo) *LibroService {
	return &LibroService{repo: repo}
}

// Crear valida, inserta y devuelve el libro COMPLETO (con el nombre del autor y
// las fechas que puso la base), releyéndolo.
func (s *LibroService) Crear(ctx context.Context, l domain.Libro) (domain.Libro, error) {
	if err := l.Validar(); err != nil {
		return domain.Libro{}, err
	}
	id, err := s.repo.Crear(ctx, l)
	if err != nil {
		return domain.Libro{}, err
	}
	return s.repo.Obtener(ctx, id)
}

func (s *LibroService) Obtener(ctx context.Context, id int64) (domain.Libro, error) {
	return s.repo.Obtener(ctx, id)
}

func (s *LibroService) Listar(ctx context.Context, f domain.FiltroLibros) (domain.Pagina[domain.Libro], error) {
	return s.repo.Listar(ctx, f)
}

// Reemplazar es el PUT: el cliente manda el libro ENTERO.
func (s *LibroService) Reemplazar(ctx context.Context, l domain.Libro) (domain.Libro, error) {
	if err := l.Validar(); err != nil {
		return domain.Libro{}, err
	}
	if err := s.repo.Actualizar(ctx, l); err != nil {
		return domain.Libro{}, err
	}
	return s.repo.Obtener(ctx, l.ID)
}

// CambiosLibro es el PATCH: solo los campos que vienen (no nil) se cambian.
// Puntero nil = "no lo mandaste"; puntero a 0 = "lo mandaste y vale 0".
type CambiosLibro struct {
	Titulo  *string
	AutorID *int64
	ISBN    *string
	Anio    *int
	Copias  *int
}

// Modificar = leer → mezclar → validar → guardar. Así el PATCH reutiliza la
// MISMA validación y el MISMO UPDATE que el PUT, en vez de duplicar reglas.
//
// Ojo (tema del 3 de noviembre): entre el Obtener y el Actualizar otro cliente
// podría cambiar el libro y su cambio se perdería ("actualización perdida").
// Se resuelve con bloqueo optimista usando la columna actualizado_en.
func (s *LibroService) Modificar(ctx context.Context, id int64, c CambiosLibro) (domain.Libro, error) {
	l, err := s.repo.Obtener(ctx, id)
	if err != nil {
		return domain.Libro{}, err
	}
	if c.Titulo != nil {
		l.Titulo = *c.Titulo
	}
	if c.AutorID != nil {
		l.AutorID = *c.AutorID
	}
	if c.ISBN != nil {
		l.ISBN = *c.ISBN
	}
	if c.Anio != nil {
		l.Anio = *c.Anio
	}
	if c.Copias != nil {
		l.Copias = *c.Copias
	}
	return s.Reemplazar(ctx, l)
}

func (s *LibroService) Eliminar(ctx context.Context, id int64) error {
	return s.repo.Eliminar(ctx, id)
}
