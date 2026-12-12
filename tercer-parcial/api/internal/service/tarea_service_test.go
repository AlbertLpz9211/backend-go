package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

type repoFalso struct {
	siguienteID  int64
	tareas       map[int64]domain.Tarea
	ultimoFiltro domain.FiltroTareas
	reloj        time.Time
}

func nuevoRepoFalso() *repoFalso {
	return &repoFalso{
		siguienteID: 1,
		tareas:      make(map[int64]domain.Tarea),
		reloj:       time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
}

func (r *repoFalso) Crear(_ context.Context, t domain.Tarea) (domain.Tarea, error) {
	t.ID = r.siguienteID
	r.siguienteID++
	if t.Creada.IsZero() {
		t.Creada = r.reloj
		r.reloj = r.reloj.Add(time.Minute)
	}
	if t.Actualizada.IsZero() {
		t.Actualizada = t.Creada
	}
	r.tareas[t.ID] = clonarTarea(t)
	return clonarTarea(t), nil
}

func (r *repoFalso) Obtener(_ context.Context, id int64) (domain.Tarea, error) {
	t, ok := r.tareas[id]
	if !ok {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	return clonarTarea(t), nil
}

func (r *repoFalso) Listar(_ context.Context, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error) {
	r.ultimoFiltro = f
	qNorm := normalizarTexto(f.Texto)

	filtradas := make([]domain.Tarea, 0, len(r.tareas))
	for _, t := range r.tareas {
		if f.Estado != nil {
			if *f.Estado == domain.EstadoPendiente && t.Completada {
				continue
			}
			if *f.Estado == domain.EstadoCompletada && !t.Completada {
				continue
			}
		}
		if qNorm != "" {
			enTitulo := strings.Contains(normalizarTexto(t.Titulo), qNorm)
			enDesc := strings.Contains(normalizarTexto(t.Descripcion), qNorm)
			if !enTitulo && !enDesc {
				continue
			}
		}
		filtradas = append(filtradas, clonarTarea(t))
	}

	sort.Slice(filtradas, func(i, j int) bool {
		a, b := filtradas[i], filtradas[j]
		switch f.Orden {
		case domain.OrdenCreadaAsc:
			if !a.Creada.Equal(b.Creada) {
				return a.Creada.Before(b.Creada)
			}
			return a.ID < b.ID
		case domain.OrdenTituloAsc:
			if a.Titulo != b.Titulo {
				return a.Titulo < b.Titulo
			}
			return a.ID < b.ID
		case domain.OrdenPrioridadDesc:
			ra, rb := rangoPrioridad(a.Prioridad), rangoPrioridad(b.Prioridad)
			if ra != rb {
				return ra > rb
			}
			return a.ID < b.ID
		case domain.OrdenVenceAsc:
			if a.Vence == nil && b.Vence != nil {
				return false
			}
			if a.Vence != nil && b.Vence == nil {
				return true
			}
			if a.Vence != nil && b.Vence != nil && *a.Vence != *b.Vence {
				return *a.Vence < *b.Vence
			}
			return a.ID < b.ID
		default:
			if !a.Creada.Equal(b.Creada) {
				return a.Creada.After(b.Creada)
			}
			return a.ID > b.ID
		}
	})

	total := len(filtradas)
	inicio := (f.Pagina - 1) * f.Limite
	if inicio > total {
		inicio = total
	}
	fin := inicio + f.Limite
	if fin > total {
		fin = total
	}
	datos := make([]domain.Tarea, 0)
	if inicio < fin {
		datos = append(datos, filtradas[inicio:fin]...)
	}

	return domain.Pagina[domain.Tarea]{
		Datos:  datos,
		Pagina: f.Pagina,
		Limite: f.Limite,
		Total:  total,
	}, nil
}

func (r *repoFalso) Actualizar(_ context.Context, t domain.Tarea) (domain.Tarea, error) {
	actual, ok := r.tareas[t.ID]
	if !ok {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	t.Creada = actual.Creada
	r.reloj = r.reloj.Add(time.Minute)
	t.Actualizada = r.reloj
	r.tareas[t.ID] = clonarTarea(t)
	return clonarTarea(t), nil
}

func (r *repoFalso) Eliminar(_ context.Context, id int64) error {
	if _, ok := r.tareas[id]; !ok {
		return domain.ErrNoEncontrado
	}
	delete(r.tareas, id)
	return nil
}

func clonarTarea(t domain.Tarea) domain.Tarea {
	if t.Vence != nil {
		v := *t.Vence
		t.Vence = &v
	}
	return t
}

func rangoPrioridad(p domain.Prioridad) int {
	switch p {
	case domain.PrioridadAlta:
		return 3
	case domain.PrioridadMedia:
		return 2
	default:
		return 1
	}
}

var reemplazoAcentos = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n",
)

func normalizarTexto(s string) string {
	return reemplazoAcentos.Replace(strings.ToLower(strings.TrimSpace(s)))
}

func punteroStr(s string) *string { return &s }
func punteroBool(b bool) *bool    { return &b }

func TestCrearPonePrioridadMediaPorDefecto(t *testing.T) {
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo)

	creada, err := svc.Crear(context.Background(), EntradaCrearTarea{
		Titulo:      "  Preparar clase  ",
		Descripcion: "Notas de Go",
		Prioridad:   "",
		Vence:       punteroStr("2026-12-15"),
	})
	if err != nil {
		t.Fatalf("no se esperaba error al crear, se obtuvo: %v", err)
	}
	if creada.ID != 1 {
		t.Fatalf("ID esperado 1, obtenido %d", creada.ID)
	}
	if creada.Titulo != "Preparar clase" {
		t.Fatalf("titulo esperado %q, obtenido %q", "Preparar clase", creada.Titulo)
	}
	if creada.Prioridad != domain.PrioridadMedia {
		t.Fatalf("prioridad por defecto esperada %q, obtenida %q", domain.PrioridadMedia, creada.Prioridad)
	}
	if creada.Completada {
		t.Fatal("una tarea recien creada no debe estar completada")
	}
	if creada.Vence == nil || *creada.Vence != "2026-12-15" {
		t.Fatalf("fecha vence inesperada: %v", creada.Vence)
	}
}

func TestCrearRechazaDatosInvalidos(t *testing.T) {
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo)

	_, err := svc.Crear(context.Background(), EntradaCrearTarea{
		Titulo:    "ab",
		Prioridad: "alta",
		Vence:     punteroStr("2026/12/01"),
	})
	if err == nil {
		t.Fatal("se esperaba error de validacion, fue nil")
	}

	var errs domain.ErroresValidacion
	if !errors.As(err, &errs) {
		t.Fatalf("se esperaba ErroresValidacion, se obtuvo %T (%v)", err, err)
	}
	campos := errs.MapaCampos()
	if campos["titulo"] == "" || campos["vence"] != "formato de fecha no válido (AAAA-MM-DD)" {
		t.Fatalf("campos de error inesperados: %+v", campos)
	}
	if len(repo.tareas) != 0 {
		t.Fatalf("no debio persistir tareas invalidas, hay %d", len(repo.tareas))
	}
}

func TestListarAplicaFiltrosOrdenYPaginacion(t *testing.T) {
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo)
	ctx := context.Background()

	_, _ = repo.Crear(ctx, domain.Tarea{Titulo: "Beta", Descripcion: "Reunión semanal", Prioridad: domain.PrioridadBaja, Completada: false, Vence: punteroStr("2026-12-10")})
	_, _ = repo.Crear(ctx, domain.Tarea{Titulo: "Alfa", Descripcion: "Sin reunion", Prioridad: domain.PrioridadAlta, Completada: false, Vence: punteroStr("2026-12-05")})
	_, _ = repo.Crear(ctx, domain.Tarea{Titulo: "Gamma", Descripcion: "Reunion de cierre", Prioridad: domain.PrioridadMedia, Completada: true, Vence: nil})
	_, _ = repo.Crear(ctx, domain.Tarea{Titulo: "Delta", Descripcion: "Reunión tecnica", Prioridad: domain.PrioridadAlta, Completada: false, Vence: punteroStr("2026-12-02")})

	// Valores por defecto: pagina=1, limite=10, orden=-creada
	pagDefecto, err := svc.Listar(ctx, domain.FiltroTareas{})
	if err != nil {
		t.Fatalf("error inesperado en listado por defecto: %v", err)
	}
	if pagDefecto.Pagina != 1 || pagDefecto.Limite != 10 || pagDefecto.Total != 4 {
		t.Fatalf("metadatos inesperados: %+v", pagDefecto)
	}
	if repo.ultimoFiltro.Orden != domain.OrdenCreadaDesc {
		t.Fatalf("orden por defecto esperado %q, obtenido %q", domain.OrdenCreadaDesc, repo.ultimoFiltro.Orden)
	}
	if len(pagDefecto.Datos) != 4 || pagDefecto.Datos[0].Titulo != "Delta" {
		t.Fatalf("primer elemento esperado Delta por -creada, obtenido %+v", pagDefecto.Datos)
	}

	// Filtro por estado=pendiente, texto sin acentos/mayusculas, orden=titulo y paginacion
	estadoPend := domain.EstadoPendiente
	pagFiltrada, err := svc.Listar(ctx, domain.FiltroTareas{
		Estado: &estadoPend,
		Texto:  "REUNION",
		Orden:  domain.OrdenTituloAsc,
		Pagina: 2,
		Limite: 2,
	})
	if err != nil {
		t.Fatalf("error inesperado en listado filtrado: %v", err)
	}
	if pagFiltrada.Pagina != 2 || pagFiltrada.Limite != 2 || pagFiltrada.Total != 3 {
		t.Fatalf("paginacion filtrada inesperada: %+v", pagFiltrada)
	}
	if len(pagFiltrada.Datos) != 1 || pagFiltrada.Datos[0].Titulo != "Delta" {
		t.Fatalf("se esperaba [Delta] en pagina 2, obtenido %+v", pagFiltrada.Datos)
	}
}

func TestObtenerNoEncontrado(t *testing.T) {
	svc := NuevoTareaService(nuevoRepoFalso())

	_, err := svc.Obtener(context.Background(), 999)
	if !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
}

func TestActualizarCompleto(t *testing.T) {
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo)
	ctx := context.Background()

	seed, _ := repo.Crear(ctx, domain.Tarea{
		Titulo:      "Original",
		Descripcion: "Desc original",
		Prioridad:   domain.PrioridadBaja,
		Completada:  false,
		Vence:       punteroStr("2026-12-20"),
	})

	actualizada, err := svc.Actualizar(ctx, seed.ID, EntradaActualizarTarea{
		Titulo:      "Actualizada",
		Descripcion: "Nueva desc",
		Prioridad:   "alta",
		Completada:  true,
		Vence:       nil,
	})
	if err != nil {
		t.Fatalf("no se esperaba error al actualizar: %v", err)
	}
	if actualizada.Titulo != "Actualizada" || actualizada.Descripcion != "Nueva desc" ||
		actualizada.Prioridad != domain.PrioridadAlta || !actualizada.Completada || actualizada.Vence != nil {
		t.Fatalf("tarea actualizada inesperada: %+v", actualizada)
	}

	_, err = svc.Actualizar(ctx, 999, EntradaActualizarTarea{
		Titulo:    "No existe",
		Prioridad: "media",
	})
	if !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado para id inexistente, se obtuvo %v", err)
	}
}

func TestActualizarParcialNoBorraCamposAusentesYDistinguirNull(t *testing.T) {
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo)
	ctx := context.Background()

	seed, _ := repo.Crear(ctx, domain.Tarea{
		Titulo:      "Titulo inicial",
		Descripcion: "Descripcion inicial",
		Prioridad:   domain.PrioridadAlta,
		Completada:  false,
		Vence:       punteroStr("2026-12-24"),
	})

	// 1. PATCH solo completada: vence ausente debe preservarse
	trasCompletar, err := svc.ActualizarParcial(ctx, seed.ID, EntradaParcialTarea{
		Completada: punteroBool(true),
	})
	if err != nil {
		t.Fatalf("error inesperado en PATCH parcial: %v", err)
	}
	if !trasCompletar.Completada {
		t.Fatal("se esperaba completada=true")
	}
	if trasCompletar.Titulo != "Titulo inicial" || trasCompletar.Descripcion != "Descripcion inicial" ||
		trasCompletar.Prioridad != domain.PrioridadAlta {
		t.Fatalf("PATCH borro o altero campos ausentes: %+v", trasCompletar)
	}
	if trasCompletar.Vence == nil || *trasCompletar.Vence != "2026-12-24" {
		t.Fatalf("PATCH borro vence ausente, obtuvo: %v", trasCompletar.Vence)
	}

	// 2. PATCH con vence explicitamente en null: debe limpiar vence
	trasNull, err := svc.ActualizarParcial(ctx, seed.ID, EntradaParcialTarea{
		Vence: domain.CampoOpcional[string]{Presente: true, Valor: nil},
	})
	if err != nil {
		t.Fatalf("error inesperado al limpiar vence en PATCH: %v", err)
	}
	if trasNull.Vence != nil {
		t.Fatalf("se esperaba vence=nil tras null explicito, obtuvo %q", *trasNull.Vence)
	}
	if trasNull.Titulo != "Titulo inicial" || !trasNull.Completada {
		t.Fatalf("se alteraron otros campos al limpiar vence: %+v", trasNull)
	}

	// 3. PATCH sobre tarea inexistente devuelve ErrNoEncontrado
	_, err = svc.ActualizarParcial(ctx, 999, EntradaParcialTarea{
		Completada: punteroBool(true),
	})
	if !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
}

func TestEliminar(t *testing.T) {
	repo := nuevoRepoFalso()
	svc := NuevoTareaService(repo)
	ctx := context.Background()

	seed, _ := repo.Crear(ctx, domain.Tarea{
		Titulo:    "Eliminarme",
		Prioridad: domain.PrioridadMedia,
	})

	if err := svc.Eliminar(ctx, seed.ID); err != nil {
		t.Fatalf("no se esperaba error al eliminar: %v", err)
	}
	if _, err := svc.Obtener(ctx, seed.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado tras eliminar, se obtuvo %v", err)
	}
	if err := svc.Eliminar(ctx, seed.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("se esperaba ErrNoEncontrado al eliminar inexistente, se obtuvo %v", err)
	}
}

