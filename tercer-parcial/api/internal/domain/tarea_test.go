package domain

import (
	"errors"
	"strings"
	"testing"
)

func punteroTexto(s string) *string {
	return &s
}

func TestTareaValidar(t *testing.T) {
	casos := []struct {
		nombre        string
		tarea         Tarea
		quiereError   bool
		campoEsperado string
		reglaEsperada string
	}{
		{
			nombre: "valida minima con vence nulo",
			tarea: Tarea{
				Titulo:    "abc",
				Prioridad: PrioridadMedia,
				Vence:     nil,
			},
			quiereError: false,
		},
		{
			nombre: "valida titulo de 3 caracteres tras recortar espacios",
			tarea: Tarea{
				Titulo:    "  abc  ",
				Prioridad: PrioridadBaja,
				Vence:     nil,
			},
			quiereError: false,
		},
		{
			nombre: "valida titulo de exactamente 120 caracteres",
			tarea: Tarea{
				Titulo:    strings.Repeat("a", 120),
				Prioridad: PrioridadAlta,
				Vence:     punteroTexto("2026-12-31"),
			},
			quiereError: false,
		},
		{
			nombre: "valida titulo de 120 runas con acentos",
			tarea: Tarea{
				Titulo:    strings.Repeat("á", 120),
				Prioridad: PrioridadMedia,
				Vence:     nil,
			},
			quiereError: false,
		},
		{
			nombre: "valida descripcion de exactamente 2000 caracteres",
			tarea: Tarea{
				Titulo:      "Tarea valida",
				Descripcion: strings.Repeat("x", 2000),
				Prioridad:   PrioridadMedia,
				Vence:       nil,
			},
			quiereError: false,
		},
		{
			nombre: "invalida titulo vacio",
			tarea: Tarea{
				Titulo:    "",
				Prioridad: PrioridadMedia,
			},
			quiereError:   true,
			campoEsperado: "titulo",
			reglaEsperada: "es obligatorio",
		},
		{
			nombre: "invalida titulo solo espacios",
			tarea: Tarea{
				Titulo:    "     ",
				Prioridad: PrioridadMedia,
			},
			quiereError:   true,
			campoEsperado: "titulo",
			reglaEsperada: "es obligatorio",
		},
		{
			nombre: "invalida titulo de 2 caracteres",
			tarea: Tarea{
				Titulo:    "ab",
				Prioridad: PrioridadMedia,
			},
			quiereError:   true,
			campoEsperado: "titulo",
		},
		{
			nombre: "invalida titulo de 2 caracteres tras recortar espacios",
			tarea: Tarea{
				Titulo:    "  ab  ",
				Prioridad: PrioridadMedia,
			},
			quiereError:   true,
			campoEsperado: "titulo",
		},
		{
			nombre: "invalida titulo de 121 caracteres",
			tarea: Tarea{
				Titulo:    strings.Repeat("a", 121),
				Prioridad: PrioridadMedia,
			},
			quiereError:   true,
			campoEsperado: "titulo",
		},
		{
			nombre: "invalida descripcion de 2001 caracteres",
			tarea: Tarea{
				Titulo:      "Tarea valida",
				Descripcion: strings.Repeat("x", 2001),
				Prioridad:   PrioridadMedia,
			},
			quiereError:   true,
			campoEsperado: "descripcion",
		},
		{
			nombre: "invalida prioridad desconocida",
			tarea: Tarea{
				Titulo:    "Tarea valida",
				Prioridad: Prioridad("urgente"),
			},
			quiereError:   true,
			campoEsperado: "prioridad",
		},
		{
			nombre: "invalida prioridad vacia",
			tarea: Tarea{
				Titulo:    "Tarea valida",
				Prioridad: Prioridad(""),
			},
			quiereError:   true,
			campoEsperado: "prioridad",
		},
		{
			nombre: "invalida fecha con formato incorrecto",
			tarea: Tarea{
				Titulo:    "Tarea valida",
				Prioridad: PrioridadMedia,
				Vence:     punteroTexto("31-12-2026"),
			},
			quiereError:   true,
			campoEsperado: "vence",
			reglaEsperada: "formato de fecha no válido (AAAA-MM-DD)",
		},
		{
			nombre: "invalida fecha inexistente en calendario",
			tarea: Tarea{
				Titulo:    "Tarea valida",
				Prioridad: PrioridadMedia,
				Vence:     punteroTexto("2026-02-30"),
			},
			quiereError:   true,
			campoEsperado: "vence",
			reglaEsperada: "formato de fecha no válido (AAAA-MM-DD)",
		},
		{
			nombre: "invalida fecha cadena vacia",
			tarea: Tarea{
				Titulo:    "Tarea valida",
				Prioridad: PrioridadMedia,
				Vence:     punteroTexto(""),
			},
			quiereError:   true,
			campoEsperado: "vence",
			reglaEsperada: "formato de fecha no válido (AAAA-MM-DD)",
		},
	}

	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			err := tc.tarea.Validar()
			if !tc.quiereError {
				if err != nil {
					t.Fatalf("no se esperaba error, se obtuvo: %v", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("se esperaba error de validacion en campo %q, pero fue nil", tc.campoEsperado)
			}

			var errVal *ErrValidacion
			if !errors.As(err, &errVal) {
				t.Fatalf("se esperaba *ErrValidacion, se obtuvo %T (%v)", err, err)
			}
			if errVal.Campo != tc.campoEsperado {
				t.Fatalf("campo esperado %q, obtenido %q", tc.campoEsperado, errVal.Campo)
			}
			if errVal.Regla == "" {
				t.Fatalf("la regla de error no debe estar vacia")
			}
			if tc.reglaEsperada != "" && errVal.Regla != tc.reglaEsperada {
				t.Fatalf("regla esperada %q, obtenida %q", tc.reglaEsperada, errVal.Regla)
			}
		})
	}
}

func TestTareaValidarMultiplesCampos(t *testing.T) {
	tarea := Tarea{
		Titulo:    "",
		Prioridad: Prioridad("invalida"),
		Vence:     punteroTexto("mal"),
	}

	err := tarea.Validar()
	if err == nil {
		t.Fatal("se esperaba error de validacion para multiples campos, fue nil")
	}

	var errs ErroresValidacion
	if !errors.As(err, &errs) {
		t.Fatalf("se esperaba ErroresValidacion, se obtuvo %T (%v)", err, err)
	}

	campos := errs.MapaCampos()
	if campos["titulo"] != "es obligatorio" {
		t.Fatalf("campo titulo esperado %q, obtenido %q", "es obligatorio", campos["titulo"])
	}
	if campos["prioridad"] == "" {
		t.Fatal("se esperaba error en campo prioridad")
	}
	if campos["vence"] != "formato de fecha no válido (AAAA-MM-DD)" {
		t.Fatalf("campo vence esperado %q, obtenido %q", "formato de fecha no válido (AAAA-MM-DD)", campos["vence"])
	}
}

