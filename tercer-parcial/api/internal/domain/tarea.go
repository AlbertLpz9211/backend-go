package domain

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

// Prioridad representa los niveles validos de prioridad de una tarea.
type Prioridad string

const (
	PrioridadBaja  Prioridad = "baja"
	PrioridadMedia Prioridad = "media"
	PrioridadAlta  Prioridad = "alta"
)

// EstadoFiltro representa los valores permitidos para filtrar por estado.
type EstadoFiltro string

const (
	EstadoPendiente  EstadoFiltro = "pendiente"
	EstadoCompletada EstadoFiltro = "completada"
)

// OrdenTareas representa los criterios de ordenamiento permitidos en el listado.
type OrdenTareas string

const (
	OrdenCreadaDesc    OrdenTareas = "-creada"
	OrdenCreadaAsc     OrdenTareas = "creada"
	OrdenTituloAsc     OrdenTareas = "titulo"
	OrdenPrioridadDesc OrdenTareas = "-prioridad"
	OrdenVenceAsc      OrdenTareas = "vence"
)

// CampoOpcional distingue entre campo ausente, null explicito y valor presente en PATCH.
type CampoOpcional[T any] struct {
	Presente bool
	Valor    *T
}

// UnmarshalJSON registra la presencia del campo y distingue null de un valor concreto.
func (c *CampoOpcional[T]) UnmarshalJSON(datos []byte) error {
	c.Presente = true
	if bytes.Equal(bytes.TrimSpace(datos), []byte("null")) {
		c.Valor = nil
		return nil
	}
	var valor T
	if err := json.Unmarshal(datos, &valor); err != nil {
		return err
	}
	c.Valor = &valor
	return nil
}

// Tarea representa una tarea del sistema.
type Tarea struct {
	ID          int64     `json:"id"`
	Titulo      string    `json:"titulo"`
	Descripcion string    `json:"descripcion"`
	Prioridad   Prioridad `json:"prioridad"`
	Completada  bool      `json:"completada"`
	Vence       *string   `json:"vence"`
	Creada      time.Time `json:"creada"`
	Actualizada time.Time `json:"actualizada"`
}

// FiltroTareas agrupa filtros, ordenamiento y paginacion para listar tareas.
type FiltroTareas struct {
	Estado *EstadoFiltro
	Texto  string
	Orden  OrdenTareas
	Pagina int
	Limite int
}

// Pagina envuelve una coleccion paginada de resultados.
type Pagina[T any] struct {
	Datos  []T `json:"datos"`
	Pagina int `json:"pagina"`
	Limite int `json:"limite"`
	Total  int `json:"total"`
}

// Validar comprueba las reglas de dominio de la tarea acumulando todos los errores.
func (t Tarea) Validar() error {
	var errores ErroresValidacion

	titulo := strings.TrimSpace(t.Titulo)
	largoTitulo := utf8.RuneCountInString(titulo)
	if largoTitulo == 0 {
		errores = append(errores, ErrValidacion{
			Campo: "titulo",
			Regla: "es obligatorio",
		})
	} else if largoTitulo < 3 || largoTitulo > 120 {
		errores = append(errores, ErrValidacion{
			Campo: "titulo",
			Regla: "debe tener entre 3 y 120 caracteres",
		})
	}

	if utf8.RuneCountInString(t.Descripcion) > 2000 {
		errores = append(errores, ErrValidacion{
			Campo: "descripcion",
			Regla: "no puede superar los 2000 caracteres",
		})
	}

	switch t.Prioridad {
	case PrioridadBaja, PrioridadMedia, PrioridadAlta:
	default:
		errores = append(errores, ErrValidacion{
			Campo: "prioridad",
			Regla: "debe ser baja, media o alta",
		})
	}

	if t.Vence != nil {
		if !esFechaValida(*t.Vence) {
			errores = append(errores, ErrValidacion{
				Campo: "vence",
				Regla: "formato de fecha no válido (AAAA-MM-DD)",
			})
		}
	}

	if len(errores) > 0 {
		return errores
	}
	return nil
}

func esFechaValida(valor string) bool {
	if len(valor) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", valor)
	return err == nil
}

