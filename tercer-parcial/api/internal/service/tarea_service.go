package service

import (
	"context"
	"strings"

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
type TareaService struct {
	repo TareaRepo
}

// NuevoTareaService construye un TareaService usando el repositorio indicado.
func NuevoTareaService(repo TareaRepo) *TareaService {
	return &TareaService{repo: repo}
}

// Crear valida y persiste una nueva tarea, asignando prioridad media si viene vacia.
func (s *TareaService) Crear(ctx context.Context, in EntradaCrearTarea) (domain.Tarea, error) {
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

	return s.repo.Crear(ctx, tarea)
}

// Obtener recupera una tarea por su identificador.
func (s *TareaService) Obtener(ctx context.Context, id int64) (domain.Tarea, error) {
	return s.repo.Obtener(ctx, id)
}

// Listar aplica valores por defecto al filtro y devuelve la pagina de tareas.
func (s *TareaService) Listar(ctx context.Context, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error) {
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

	return s.repo.Listar(ctx, f)
}

// Actualizar reemplaza todos los campos editables de una tarea existente.
func (s *TareaService) Actualizar(ctx context.Context, id int64, in EntradaActualizarTarea) (domain.Tarea, error) {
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

	return s.repo.Actualizar(ctx, tarea)
}

// ActualizarParcial modifica unicamente los campos presentes en la entrada.
func (s *TareaService) ActualizarParcial(ctx context.Context, id int64, in EntradaParcialTarea) (domain.Tarea, error) {
	actual, err := s.repo.Obtener(ctx, id)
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

	return s.repo.Actualizar(ctx, actual)
}

// Eliminar borra una tarea por su identificador.
func (s *TareaService) Eliminar(ctx context.Context, id int64) error {
	return s.repo.Eliminar(ctx, id)
}

