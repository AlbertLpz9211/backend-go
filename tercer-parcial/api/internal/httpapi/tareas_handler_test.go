package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// repoFalsoHTTP es un doble en memoria del puerto TareaRepo. Recuerda el dueño de
// cada tarea para que las pruebas de aislamiento tengan algo que comprobar.
type repoFalsoHTTP struct {
	siguienteID int64
	tareas      map[int64]domain.Tarea
	duenos      map[int64]int64
	reloj       time.Time
}

func nuevoRepoFalsoHTTP() *repoFalsoHTTP {
	return &repoFalsoHTTP{
		siguienteID: 1,
		tareas:      make(map[int64]domain.Tarea),
		duenos:      make(map[int64]int64),
		reloj:       time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
	}
}

func (r *repoFalsoHTTP) Crear(_ context.Context, usuarioID int64, t domain.Tarea) (domain.Tarea, error) {
	t.ID = r.siguienteID
	r.siguienteID++
	if t.Creada.IsZero() {
		t.Creada = r.reloj
		r.reloj = r.reloj.Add(time.Minute)
	}
	if t.Actualizada.IsZero() {
		t.Actualizada = t.Creada
	}
	r.tareas[t.ID] = clonarTareaHTTP(t)
	r.duenos[t.ID] = usuarioID
	return clonarTareaHTTP(t), nil
}

func (r *repoFalsoHTTP) Obtener(_ context.Context, usuarioID, id int64) (domain.Tarea, error) {
	t, ok := r.tareas[id]
	if !ok || r.duenos[id] != usuarioID {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	return clonarTareaHTTP(t), nil
}

func (r *repoFalsoHTTP) Listar(_ context.Context, usuarioID int64, f domain.FiltroTareas) (domain.Pagina[domain.Tarea], error) {
	qNorm := normalizarHTTP(f.Texto)
	filtradas := make([]domain.Tarea, 0, len(r.tareas))
	for _, t := range r.tareas {
		if r.duenos[t.ID] != usuarioID {
			continue
		}
		if f.Estado != nil {
			if *f.Estado == domain.EstadoPendiente && t.Completada {
				continue
			}
			if *f.Estado == domain.EstadoCompletada && !t.Completada {
				continue
			}
		}
		if qNorm != "" {
			if !strings.Contains(normalizarHTTP(t.Titulo), qNorm) &&
				!strings.Contains(normalizarHTTP(t.Descripcion), qNorm) {
				continue
			}
		}
		filtradas = append(filtradas, clonarTareaHTTP(t))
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
			ra, rb := pesoPrioridadHTTP(a.Prioridad), pesoPrioridadHTTP(b.Prioridad)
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

func (r *repoFalsoHTTP) Actualizar(_ context.Context, usuarioID int64, t domain.Tarea) (domain.Tarea, error) {
	actual, ok := r.tareas[t.ID]
	if !ok || r.duenos[t.ID] != usuarioID {
		return domain.Tarea{}, domain.ErrNoEncontrado
	}
	t.Creada = actual.Creada
	r.reloj = r.reloj.Add(time.Minute)
	t.Actualizada = r.reloj
	r.tareas[t.ID] = clonarTareaHTTP(t)
	return clonarTareaHTTP(t), nil
}

func (r *repoFalsoHTTP) Eliminar(_ context.Context, usuarioID, id int64) error {
	if _, ok := r.tareas[id]; !ok || r.duenos[id] != usuarioID {
		return domain.ErrNoEncontrado
	}
	delete(r.tareas, id)
	delete(r.duenos, id)
	return nil
}

// Resumen calcula los contadores de las tareas del usuario con la fecha de hoy (UTC).
func (r *repoFalsoHTTP) Resumen(_ context.Context, usuarioID int64) (domain.ResumenTareas, error) {
	hoy := time.Now().UTC().Format("2006-01-02")
	var res domain.ResumenTareas
	for id, t := range r.tareas {
		if r.duenos[id] != usuarioID {
			continue
		}
		res.Total++
		if t.Completada {
			res.Completadas++
			continue
		}
		res.Pendientes++
		if t.Vence != nil && *t.Vence < hoy {
			res.Vencidas++
		}
	}
	return res, nil
}

func clonarTareaHTTP(t domain.Tarea) domain.Tarea {
	if t.Vence != nil {
		v := *t.Vence
		t.Vence = &v
	}
	return t
}

func pesoPrioridadHTTP(p domain.Prioridad) int {
	switch p {
	case domain.PrioridadAlta:
		return 3
	case domain.PrioridadMedia:
		return 2
	default:
		return 1
	}
}

var acentosHTTP = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n",
)

func normalizarHTTP(s string) string {
	return acentosHTTP.Replace(strings.ToLower(strings.TrimSpace(s)))
}

type sobreErrorResp struct {
	Error struct {
		Codigo  string            `json:"codigo"`
		Mensaje string            `json:"mensaje"`
		Campos  map[string]string `json:"campos"`
	} `json:"error"`
}

// nuevoServidorPrueba devuelve el enrutador completo con la sesion de Ana YA
// iniciada: cada peticion lleva su cabecera Authorization sin que cada prueba la
// repita. Las pruebas que hablan de autenticacion usan nuevoEntornoHTTP, que
// entrega el enrutador "crudo" y permite elegir el token a mano.
func nuevoServidorPrueba(t *testing.T) (http.Handler, *repoFalsoHTTP) {
	t.Helper()
	e := nuevoEntornoHTTP(t)
	return e.conSesion(e.tokenAna), e.repoTareas
}

func ejecutarPeticion(h http.Handler, metodo, ruta, cuerpo string, cabeceras map[string]string) *httptest.ResponseRecorder {
	var lector io.Reader
	if cuerpo != "" {
		lector = bytes.NewBufferString(cuerpo)
	}
	req := httptest.NewRequest(metodo, ruta, lector)
	if cuerpo != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range cabeceras {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func verificarErrorSobre(t *testing.T, rec *httptest.ResponseRecorder, codigoHTTP int, codigoErr string, debeTenerCampos bool) sobreErrorResp {
	t.Helper()
	if rec.Code != codigoHTTP {
		t.Fatalf("codigo HTTP esperado %d, obtenido %d (cuerpo: %s)", codigoHTTP, rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("se esperaba cabecera X-Request-ID en la respuesta de error")
	}

	var bruto map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &bruto); err != nil {
		t.Fatalf("error decodificando sobre de error: %v (cuerpo: %s)", err, rec.Body.String())
	}
	var errMap map[string]json.RawMessage
	if err := json.Unmarshal(bruto["error"], &errMap); err != nil {
		t.Fatalf("clave error invalida en sobre: %v", err)
	}
	_, tieneCampos := errMap["campos"]
	if debeTenerCampos && !tieneCampos {
		t.Fatalf("se esperaba clave campos en 422, cuerpo: %s", rec.Body.String())
	}
	if !debeTenerCampos && tieneCampos {
		t.Fatalf("no debe incluirse clave campos fuera de 422, cuerpo: %s", rec.Body.String())
	}

	var sobre sobreErrorResp
	if err := json.Unmarshal(rec.Body.Bytes(), &sobre); err != nil {
		t.Fatalf("error decodificando sobreErrorResp: %v", err)
	}
	if sobre.Error.Codigo != codigoErr {
		t.Fatalf("error.codigo esperado %q, obtenido %q", codigoErr, sobre.Error.Codigo)
	}
	if sobre.Error.Mensaje == "" {
		t.Fatal("error.mensaje no debe estar vacio")
	}
	return sobre
}

func TestSalud(t *testing.T) {
	srv, _ := nuevoServidorPrueba(t)
	rec := ejecutarPeticion(srv, http.MethodGet, "/salud", "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("se esperaba cabecera X-Request-ID en /salud")
	}

	var cuerpo map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &cuerpo); err != nil {
		t.Fatalf("JSON invalido en /salud: %v", err)
	}
	if cuerpo["estado"] != "ok" {
		t.Fatalf("estado esperado %q, obtenido %q", "ok", cuerpo["estado"])
	}
}

func TestMiddlewareRequestID(t *testing.T) {
	srv, _ := nuevoServidorPrueba(t)

	recGenerado := ejecutarPeticion(srv, http.MethodGet, "/salud", "", nil)
	if recGenerado.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", recGenerado.Code)
	}
	if recGenerado.Header().Get("X-Request-ID") == "" {
		t.Fatal("se esperaba X-Request-ID generado automaticamente")
	}

	recRespetado := ejecutarPeticion(srv, http.MethodGet, "/salud", "", map[string]string{
		"X-Request-ID": "traza-docente-42",
	})
	if recRespetado.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", recRespetado.Code)
	}
	if got := recRespetado.Header().Get("X-Request-ID"); got != "traza-docente-42" {
		t.Fatalf("X-Request-ID esperado %q, obtenido %q", "traza-docente-42", got)
	}
}

func TestCORSYPreflight(t *testing.T) {
	srv, _ := nuevoServidorPrueba(t)

	preflight := ejecutarPeticion(srv, http.MethodOptions, "/api/tareas", "", map[string]string{
		"Origin":                         "http://localhost:5173",
		"Access-Control-Request-Method":  http.MethodPost,
		"Access-Control-Request-Headers": "Content-Type",
	})
	if preflight.Code != http.StatusOK && preflight.Code != http.StatusNoContent {
		t.Fatalf("preflight esperado 200 o 204, obtenido %d", preflight.Code)
	}
	if got := preflight.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin esperado %q, obtenido %q", "http://localhost:5173", got)
	}
	metodos := preflight.Header().Get("Access-Control-Allow-Methods")
	if !strings.Contains(metodos, http.MethodPost) {
		t.Fatalf("Access-Control-Allow-Methods debe permitir POST, obtenido %q", metodos)
	}

	real := ejecutarPeticion(srv, http.MethodGet, "/api/tareas", "", map[string]string{
		"Origin": "http://localhost:5173",
	})
	if real.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", real.Code)
	}
	if got := real.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin esperado %q, obtenido %q", "http://localhost:5173", got)
	}

	expuestas := strings.ToLower(real.Header().Get("Access-Control-Expose-Headers"))
	for _, necesaria := range []string{"location", "x-request-id", "retry-after"} {
		if !strings.Contains(expuestas, necesaria) {
			t.Fatalf("Access-Control-Expose-Headers debe incluir %q, obtenido %q", necesaria, real.Header().Get("Access-Control-Expose-Headers"))
		}
	}
}

func TestCrearTareaPOST(t *testing.T) {
	srv, _ := nuevoServidorPrueba(t)

	// Creacion valida con prioridad vacia (debe tomar "media") y fecha valida
	rec := ejecutarPeticion(srv, http.MethodPost, "/api/tareas",
		`{"titulo":"Preparar examen","descripcion":"Repasar capas","prioridad":"","vence":"2026-12-20"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("codigo esperado 201, obtenido %d (cuerpo: %s)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("se esperaba X-Request-ID en respuesta 201")
	}

	var tarea domain.Tarea
	if err := json.Unmarshal(rec.Body.Bytes(), &tarea); err != nil {
		t.Fatalf("JSON invalido en 201: %v", err)
	}
	if tarea.ID != 1 {
		t.Fatalf("ID esperado 1, obtenido %d", tarea.ID)
	}
	if loc := rec.Header().Get("Location"); loc != fmt.Sprintf("/api/tareas/%d", tarea.ID) {
		t.Fatalf("Location esperada %q, obtenida %q", "/api/tareas/1", loc)
	}
	if tarea.Titulo != "Preparar examen" || tarea.Descripcion != "Repasar capas" {
		t.Fatalf("datos inesperados en tarea creada: %+v", tarea)
	}
	if tarea.Prioridad != domain.PrioridadMedia {
		t.Fatalf("prioridad por defecto esperada %q, obtenida %q", domain.PrioridadMedia, tarea.Prioridad)
	}
	if tarea.Completada {
		t.Fatal("completada debe ser false al crear")
	}
	if tarea.Vence == nil || *tarea.Vence != "2026-12-20" {
		t.Fatalf("vence esperado 2026-12-20, obtenido %v", tarea.Vence)
	}
	if tarea.Creada.IsZero() || tarea.Actualizada.IsZero() {
		t.Fatal("creada y actualizada deben tener marcas de tiempo RFC 3339")
	}

	// Creacion con vence: null
	recNulo := ejecutarPeticion(srv, http.MethodPost, "/api/tareas",
		`{"titulo":"Sin fecha limite","descripcion":"","prioridad":"alta","vence":null}`, nil)
	if recNulo.Code != http.StatusCreated {
		t.Fatalf("codigo esperado 201, obtenido %d", recNulo.Code)
	}
	var tareaNula domain.Tarea
	if err := json.Unmarshal(recNulo.Body.Bytes(), &tareaNula); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if tareaNula.Vence != nil {
		t.Fatalf("se esperaba vence=nil, obtenido %v", tareaNula.Vence)
	}

	// JSON mal formado -> 400 json_invalido
	recJSONMalo := ejecutarPeticion(srv, http.MethodPost, "/api/tareas", `{"titulo":`, nil)
	verificarErrorSobre(t, recJSONMalo, http.StatusBadRequest, "json_invalido", false)

	// Error de validacion -> 422 validacion con campos
	rec422 := ejecutarPeticion(srv, http.MethodPost, "/api/tareas",
		`{"titulo":"ab","prioridad":"extrema","vence":"20-12-2026"}`, nil)
	sobre := verificarErrorSobre(t, rec422, http.StatusUnprocessableEntity, "validacion", true)
	if sobre.Error.Campos["titulo"] == "" || sobre.Error.Campos["prioridad"] == "" {
		t.Fatalf("faltan campos esperados en 422: %+v", sobre.Error.Campos)
	}
	if sobre.Error.Campos["vence"] != "formato de fecha no válido (AAAA-MM-DD)" {
		t.Fatalf("mensaje de vence esperado %q, obtenido %q", "formato de fecha no válido (AAAA-MM-DD)", sobre.Error.Campos["vence"])
	}
}

func TestObtenerTareaGET(t *testing.T) {
	srv, repo := nuevoServidorPrueba(t)
	creada, _ := repo.Crear(context.Background(), e2eAnaID, domain.Tarea{
		Titulo:      "Leer enunciado",
		Descripcion: "Detalles",
		Prioridad:   domain.PrioridadAlta,
	})

	recOK := ejecutarPeticion(srv, http.MethodGet, fmt.Sprintf("/api/tareas/%d", creada.ID), "", nil)
	if recOK.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", recOK.Code)
	}
	var tarea domain.Tarea
	if err := json.Unmarshal(recOK.Body.Bytes(), &tarea); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if tarea.ID != creada.ID || tarea.Titulo != "Leer enunciado" || tarea.Prioridad != domain.PrioridadAlta {
		t.Fatalf("tarea devuelta inesperada: %+v", tarea)
	}

	rec404 := ejecutarPeticion(srv, http.MethodGet, "/api/tareas/999", "", nil)
	verificarErrorSobre(t, rec404, http.StatusNotFound, "no_encontrado", false)

	rec400 := ejecutarPeticion(srv, http.MethodGet, "/api/tareas/abc", "", nil)
	verificarErrorSobre(t, rec400, http.StatusBadRequest, "parametro_invalido", false)
}

func TestListarTareasFiltrosOrdenPaginacion(t *testing.T) {
	srv, repo := nuevoServidorPrueba(t)
	ctx := context.Background()

	// Lista vacia debe serializar "datos": [] (nunca null)
	recVacia := ejecutarPeticion(srv, http.MethodGet, "/api/tareas", "", nil)
	if recVacia.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200 en listado vacio, obtenido %d", recVacia.Code)
	}
	var bruto map[string]json.RawMessage
	if err := json.Unmarshal(recVacia.Body.Bytes(), &bruto); err != nil {
		t.Fatalf("JSON invalido en listado vacio: %v", err)
	}
	if strings.TrimSpace(string(bruto["datos"])) != "[]" {
		t.Fatalf("datos vacios esperados [], obtenidos %s", string(bruto["datos"]))
	}

	v1, v2 := "2026-12-20", "2026-12-05"
	_, _ = repo.Crear(ctx, e2eAnaID, domain.Tarea{Titulo: "Revisión de código", Descripcion: "Modulo auth", Prioridad: domain.PrioridadBaja, Completada: false, Vence: &v1})
	_, _ = repo.Crear(ctx, e2eAnaID, domain.Tarea{Titulo: "Diseñar API", Descripcion: "Rutas REST", Prioridad: domain.PrioridadAlta, Completada: false, Vence: &v2})
	_, _ = repo.Crear(ctx, e2eAnaID, domain.Tarea{Titulo: "Escribir guia", Descripcion: "Revision final", Prioridad: domain.PrioridadMedia, Completada: true, Vence: nil})
	_, _ = repo.Crear(ctx, e2eAnaID, domain.Tarea{Titulo: "Cerrar acta", Descripcion: "Notas", Prioridad: domain.PrioridadAlta, Completada: true, Vence: nil})

	// Busqueda sin acentos ni mayusculas en titulo y descripcion
	recQ := ejecutarPeticion(srv, http.MethodGet, "/api/tareas?q=revision&orden=titulo", "", nil)
	if recQ.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", recQ.Code)
	}
	var pagQ domain.Pagina[domain.Tarea]
	if err := json.Unmarshal(recQ.Body.Bytes(), &pagQ); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if pagQ.Total != 2 || len(pagQ.Datos) != 2 {
		t.Fatalf("se esperaban 2 coincidencias para q=revision, obtenido %+v", pagQ)
	}
	if pagQ.Datos[0].Titulo != "Escribir guia" || pagQ.Datos[1].Titulo != "Revisión de código" {
		t.Fatalf("orden titulo inesperado: %+v", pagQ.Datos)
	}

	// Filtro por estado=pendiente y orden=vence
	recPend := ejecutarPeticion(srv, http.MethodGet, "/api/tareas?estado=pendiente&orden=vence", "", nil)
	if recPend.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", recPend.Code)
	}
	var pagPend domain.Pagina[domain.Tarea]
	if err := json.Unmarshal(recPend.Body.Bytes(), &pagPend); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if pagPend.Total != 2 || pagPend.Datos[0].Titulo != "Diseñar API" || pagPend.Datos[1].Titulo != "Revisión de código" {
		t.Fatalf("pendientes ordenados por vence inesperados: %+v", pagPend)
	}

	// Paginacion y orden=-prioridad
	recPag := ejecutarPeticion(srv, http.MethodGet, "/api/tareas?orden=-prioridad&pagina=2&limite=2", "", nil)
	if recPag.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", recPag.Code)
	}
	var pag2 domain.Pagina[domain.Tarea]
	if err := json.Unmarshal(recPag.Body.Bytes(), &pag2); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if pag2.Pagina != 2 || pag2.Limite != 2 || pag2.Total != 4 || len(pag2.Datos) != 2 {
		t.Fatalf("paginacion pagina=2&limite=2 inesperada: %+v", pag2)
	}
	if pag2.Datos[0].Prioridad != domain.PrioridadMedia || pag2.Datos[1].Prioridad != domain.PrioridadBaja {
		t.Fatalf("orden -prioridad inesperado en pagina 2: %+v", pag2.Datos)
	}

	// Parametros invalidos -> 400 parametro_invalido
	rutasInvalidas := []string{
		"/api/tareas?estado=archivada",
		"/api/tareas?orden=desconocido",
		"/api/tareas?pagina=0",
		"/api/tareas?pagina=abc",
		"/api/tareas?limite=0",
		"/api/tareas?limite=101",
		"/api/tareas?limite=xyz",
	}
	for _, ruta := range rutasInvalidas {
		recInv := ejecutarPeticion(srv, http.MethodGet, ruta, "", nil)
		verificarErrorSobre(t, recInv, http.StatusBadRequest, "parametro_invalido", false)
	}
}

func TestActualizarPUT(t *testing.T) {
	srv, repo := nuevoServidorPrueba(t)
	v := "2026-12-10"
	seed, _ := repo.Crear(context.Background(), e2eAnaID, domain.Tarea{
		Titulo:      "Inicial",
		Descripcion: "Desc inicial",
		Prioridad:   domain.PrioridadBaja,
		Completada:  false,
		Vence:       &v,
	})

	recOK := ejecutarPeticion(srv, http.MethodPut, fmt.Sprintf("/api/tareas/%d", seed.ID),
		`{"titulo":"Reemplazada","descripcion":"Desc nueva","prioridad":"alta","vence":null,"completada":true}`, nil)
	if recOK.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d (cuerpo: %s)", recOK.Code, recOK.Body.String())
	}
	var act domain.Tarea
	if err := json.Unmarshal(recOK.Body.Bytes(), &act); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if act.Titulo != "Reemplazada" || act.Descripcion != "Desc nueva" ||
		act.Prioridad != domain.PrioridadAlta || !act.Completada || act.Vence != nil {
		t.Fatalf("PUT no actualizo todos los campos como se esperaba: %+v", act)
	}

	rec404 := ejecutarPeticion(srv, http.MethodPut, "/api/tareas/999",
		`{"titulo":"Valido","descripcion":"","prioridad":"media","vence":null,"completada":false}`, nil)
	verificarErrorSobre(t, rec404, http.StatusNotFound, "no_encontrado", false)

	rec400ID := ejecutarPeticion(srv, http.MethodPut, "/api/tareas/abc",
		`{"titulo":"Valido","descripcion":"","prioridad":"media","vence":null,"completada":false}`, nil)
	verificarErrorSobre(t, rec400ID, http.StatusBadRequest, "parametro_invalido", false)

	rec400JSON := ejecutarPeticion(srv, http.MethodPut, fmt.Sprintf("/api/tareas/%d", seed.ID), `{mal`, nil)
	verificarErrorSobre(t, rec400JSON, http.StatusBadRequest, "json_invalido", false)

	rec422 := ejecutarPeticion(srv, http.MethodPut, fmt.Sprintf("/api/tareas/%d", seed.ID),
		`{"titulo":"","descripcion":"","prioridad":"","vence":null,"completada":false}`, nil)
	sobre := verificarErrorSobre(t, rec422, http.StatusUnprocessableEntity, "validacion", true)
	if sobre.Error.Campos["titulo"] != "es obligatorio" || sobre.Error.Campos["prioridad"] == "" {
		t.Fatalf("errores 422 inesperados en PUT: %+v", sobre.Error.Campos)
	}
}

func TestActualizarParcialPATCH(t *testing.T) {
	srv, repo := nuevoServidorPrueba(t)
	v := "2026-11-30"
	seed, _ := repo.Crear(context.Background(), e2eAnaID, domain.Tarea{
		Titulo:      "Titulo estable",
		Descripcion: "Desc estable",
		Prioridad:   domain.PrioridadAlta,
		Completada:  false,
		Vence:       &v,
	})
	ruta := fmt.Sprintf("/api/tareas/%d", seed.ID)

	// 1. Campo vence ausente: debe conservar "2026-11-30"
	rec1 := ejecutarPeticion(srv, http.MethodPatch, ruta, `{"completada":true}`, nil)
	if rec1.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d (cuerpo: %s)", rec1.Code, rec1.Body.String())
	}
	var t1 domain.Tarea
	if err := json.Unmarshal(rec1.Body.Bytes(), &t1); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if !t1.Completada || t1.Titulo != "Titulo estable" || t1.Descripcion != "Desc estable" || t1.Prioridad != domain.PrioridadAlta {
		t.Fatalf("PATCH modifico campos no enviados: %+v", t1)
	}
	if t1.Vence == nil || *t1.Vence != "2026-11-30" {
		t.Fatalf("vence ausente debio conservar 2026-11-30, obtuvo %v", t1.Vence)
	}

	// 2. Campo vence explicitamente null: debe borrarse
	rec2 := ejecutarPeticion(srv, http.MethodPatch, ruta, `{"vence":null}`, nil)
	if rec2.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", rec2.Code)
	}
	var t2 domain.Tarea
	if err := json.Unmarshal(rec2.Body.Bytes(), &t2); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if t2.Vence != nil {
		t.Fatalf("vence con null explicito debio quedar nil, obtuvo %q", *t2.Vence)
	}

	// 3. Campo vence con nueva fecha
	rec3 := ejecutarPeticion(srv, http.MethodPatch, ruta, `{"vence":"2026-12-25"}`, nil)
	if rec3.Code != http.StatusOK {
		t.Fatalf("codigo esperado 200, obtenido %d", rec3.Code)
	}
	var t3 domain.Tarea
	if err := json.Unmarshal(rec3.Body.Bytes(), &t3); err != nil {
		t.Fatalf("JSON invalido: %v", err)
	}
	if t3.Vence == nil || *t3.Vence != "2026-12-25" {
		t.Fatalf("vence esperado 2026-12-25, obtenido %v", t3.Vence)
	}

	rec404 := ejecutarPeticion(srv, http.MethodPatch, "/api/tareas/999", `{"completada":true}`, nil)
	verificarErrorSobre(t, rec404, http.StatusNotFound, "no_encontrado", false)

	rec400ID := ejecutarPeticion(srv, http.MethodPatch, "/api/tareas/abc", `{"completada":true}`, nil)
	verificarErrorSobre(t, rec400ID, http.StatusBadRequest, "parametro_invalido", false)

	rec400JSON := ejecutarPeticion(srv, http.MethodPatch, ruta, `{mal`, nil)
	verificarErrorSobre(t, rec400JSON, http.StatusBadRequest, "json_invalido", false)

	rec422 := ejecutarPeticion(srv, http.MethodPatch, ruta, `{"titulo":"a"}`, nil)
	sobre := verificarErrorSobre(t, rec422, http.StatusUnprocessableEntity, "validacion", true)
	if sobre.Error.Campos["titulo"] == "" {
		t.Fatalf("se esperaba error en campo titulo, obtenido: %+v", sobre.Error.Campos)
	}
}

func TestEliminarDELETE(t *testing.T) {
	srv, repo := nuevoServidorPrueba(t)
	seed, _ := repo.Crear(context.Background(), e2eAnaID, domain.Tarea{
		Titulo:    "Por borrar",
		Prioridad: domain.PrioridadMedia,
	})
	ruta := fmt.Sprintf("/api/tareas/%d", seed.ID)

	rec := ejecutarPeticion(srv, http.MethodDelete, ruta, "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("codigo esperado 204, obtenido %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("204 no debe llevar cuerpo, obtuvo: %q", rec.Body.String())
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("se esperaba cabecera X-Request-ID en 204")
	}

	rec404 := ejecutarPeticion(srv, http.MethodDelete, ruta, "", nil)
	verificarErrorSobre(t, rec404, http.StatusNotFound, "no_encontrado", false)

	rec400 := ejecutarPeticion(srv, http.MethodDelete, "/api/tareas/abc", "", nil)
	verificarErrorSobre(t, rec400, http.StatusBadRequest, "parametro_invalido", false)
}
