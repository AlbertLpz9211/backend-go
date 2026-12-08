package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// bearer arma la cabecera Authorization.
func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// crearComo crea una tarea con el token dado y devuelve su id (tomado de la cabecera Location).
func crearComo(t *testing.T, e *entornoHTTP, token, titulo string) int64 {
	t.Helper()
	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/tareas",
		fmt.Sprintf(`{"titulo":%q,"descripcion":"d","prioridad":"alta"}`, titulo), bearer(token))
	if rec.Code != http.StatusCreated {
		t.Fatalf("no se pudo crear %q: %d %s", titulo, rec.Code, rec.Body.String())
	}
	var tarea domain.Tarea
	_ = json.Unmarshal(rec.Body.Bytes(), &tarea)
	return tarea.ID
}

// --- Todas las rutas de tareas exigen sesion ---

func TestTodasLasRutasDeTareasExigenToken(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	rutas := []struct{ metodo, ruta, cuerpo string }{
		{http.MethodGet, "/api/tareas", ""},
		{http.MethodPost, "/api/tareas", `{"titulo":"Sin sesion","prioridad":"alta"}`},
		{http.MethodGet, "/api/tareas/resumen", ""},
		{http.MethodGet, "/api/tareas/1", ""},
		{http.MethodPut, "/api/tareas/1", `{"titulo":"Sin sesion","prioridad":"alta","completada":false}`},
		{http.MethodPatch, "/api/tareas/1", `{"completada":true}`},
		{http.MethodDelete, "/api/tareas/1", ""},
	}
	for _, r := range rutas {
		for nombre, cabeceras := range cabecerasInvalidas(e) {
			t.Run(r.metodo+" "+r.ruta+" / "+nombre, func(t *testing.T) {
				rec := ejecutarPeticion(e.router, r.metodo, r.ruta, r.cuerpo, cabeceras)
				verificarErrorSobre(t, rec, http.StatusUnauthorized, "no_autenticado", false)
			})
		}
	}
	// Y nada se creo por el camino: las peticiones sin token no llegaron al servicio.
	if len(e.repoTareas.tareas) != 0 {
		t.Fatalf("ninguna peticion sin token debio crear tareas; hay %d", len(e.repoTareas.tareas))
	}
}

func TestSaludYAuthPublicasNoExigenToken(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	for _, ruta := range []string{"/salud"} {
		if rec := ejecutarPeticion(e.router, http.MethodGet, ruta, "", nil); rec.Code != http.StatusOK {
			t.Errorf("%s debe ser publica, obtuvo %d", ruta, rec.Code)
		}
	}
}

// --- IDOR / BOLA: la tarea de otro usuario "no existe" (404, NO 403) ---

func TestAislamientoPorUsuarioHTTP(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	idDeAna := crearComo(t, e, e.tokenAna, "Secreta de Ana")
	ruta := fmt.Sprintf("/api/tareas/%d", idDeAna)

	intentos := []struct{ nombre, metodo, cuerpo string }{
		{"GET", http.MethodGet, ""},
		{"PUT", http.MethodPut, `{"titulo":"Hackeada por Bob","descripcion":"","prioridad":"baja","completada":true,"vence":null}`},
		{"PATCH", http.MethodPatch, `{"completada":true}`},
		{"DELETE", http.MethodDelete, ""},
	}
	for _, in := range intentos {
		t.Run(in.nombre, func(t *testing.T) {
			rec := ejecutarPeticion(e.router, in.metodo, ruta, in.cuerpo, bearer(e.tokenBob))
			// 404 y no 403: un 403 confirmaria que ese id EXISTE (fuga de informacion).
			verificarErrorSobre(t, rec, http.StatusNotFound, "no_encontrado", false)
		})
	}

	// La respuesta para una tarea ajena es idéntica a la de una inexistente.
	ajena := ejecutarPeticion(e.router, http.MethodGet, ruta, "", bearer(e.tokenBob))
	inexistente := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas/99999", "", bearer(e.tokenBob))
	if ajena.Body.String() != inexistente.Body.String() {
		t.Fatalf("ajena e inexistente deben ser indistinguibles:\n%s\n%s", ajena.Body.String(), inexistente.Body.String())
	}

	// La tarea de Ana sigue intacta tras los ataques de Bob.
	rec := ejecutarPeticion(e.router, http.MethodGet, ruta, "", bearer(e.tokenAna))
	if rec.Code != http.StatusOK {
		t.Fatalf("Ana debe seguir viendo su tarea: %d", rec.Code)
	}
	var tarea domain.Tarea
	_ = json.Unmarshal(rec.Body.Bytes(), &tarea)
	if tarea.Titulo != "Secreta de Ana" || tarea.Completada {
		t.Fatalf("la tarea de Ana fue alterada: %+v", tarea)
	}
}

func TestListaYResumenSoloMuestranLoPropio(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	crearComo(t, e, e.tokenAna, "Ana 1")
	crearComo(t, e, e.tokenAna, "Ana 2")
	crearComo(t, e, e.tokenBob, "Bob 1")

	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas", "", bearer(e.tokenBob))
	var pagina domain.Pagina[domain.Tarea]
	_ = json.Unmarshal(rec.Body.Bytes(), &pagina)
	if pagina.Total != 1 || len(pagina.Datos) != 1 || pagina.Datos[0].Titulo != "Bob 1" {
		t.Fatalf("Bob solo debe ver su tarea: %+v", pagina)
	}

	res := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas/resumen", "", bearer(e.tokenBob))
	if !strings.Contains(res.Body.String(), `"total":1`) {
		t.Fatalf("el resumen de Bob debe contar solo sus tareas: %s", res.Body.String())
	}
}

func TestSuplantarAlUsuarioPorCabeceraOParametroNoFunciona(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	crearComo(t, e, e.tokenAna, "Ana privada")

	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas?usuario_id=1", "", map[string]string{
		"Authorization": "Bearer " + e.tokenBob,
		"X-Usuario-ID":  "1",
	})
	var pagina domain.Pagina[domain.Tarea]
	_ = json.Unmarshal(rec.Body.Bytes(), &pagina)
	if pagina.Total != 0 {
		t.Fatalf("Bob no debe ver tareas de Ana por mas que lo pida: %+v", pagina)
	}
}

func TestCrearAsignaLaTareaAlUsuarioDelTokenIgnorandoElCuerpo(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	// Bob intenta "regalar" o crear una tarea a nombre de Ana metiendo usuario_id en el cuerpo.
	rec := ejecutarPeticion(e.router, http.MethodPost, "/api/tareas",
		`{"titulo":"Con dueño falso","prioridad":"alta","usuario_id":1}`, bearer(e.tokenBob))
	var tarea domain.Tarea
	_ = json.Unmarshal(rec.Body.Bytes(), &tarea)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperado 201, obtenido %d (%s)", rec.Code, rec.Body.String())
	}
	if dueno := e.repoTareas.duenos[tarea.ID]; dueno != e2eBobID {
		t.Fatalf("la tarea debe ser de Bob (%d), el dueño registrado es %d", e2eBobID, dueno)
	}
	if strings.Contains(rec.Body.String(), "usuario_id") {
		t.Fatalf("la respuesta de tarea no debe exponer usuario_id: %s", rec.Body.String())
	}
}

// --- GET /api/tareas/resumen ---

func TestResumenContadoresYForma(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	crearComo(t, e, e.tokenAna, "Pendiente sin fecha")
	// Pendiente vencida (fecha del pasado) y pendiente a futuro.
	ejecutarPeticion(e.router, http.MethodPost, "/api/tareas", `{"titulo":"Vencida","prioridad":"alta","vence":"2000-01-01"}`, bearer(e.tokenAna))
	ejecutarPeticion(e.router, http.MethodPost, "/api/tareas", `{"titulo":"Futura","prioridad":"alta","vence":"2999-12-31"}`, bearer(e.tokenAna))
	// Una completada.
	id := crearComo(t, e, e.tokenAna, "Completada")
	ejecutarPeticion(e.router, http.MethodPatch, fmt.Sprintf("/api/tareas/%d", id), `{"completada":true}`, bearer(e.tokenAna))

	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas/resumen", "", bearer(e.tokenAna))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtenido %d (%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type inesperado %q", ct)
	}
	exigirClaves(t, rec.Body.Bytes(), "total", "pendientes", "completadas", "vencidas")
	var res domain.ResumenTareas
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if res != (domain.ResumenTareas{Total: 4, Pendientes: 3, Completadas: 1, Vencidas: 1}) {
		t.Fatalf("resumen inesperado: %+v", res)
	}
}

func TestResumenDeUsuarioSinTareasEsCeros(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas/resumen", "", bearer(e.tokenBob))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"total":0,"pendientes":0,"completadas":0,"vencidas":0}` {
		t.Fatalf("esperado 200 con todo en cero: %d %s", rec.Code, rec.Body.String())
	}
}

// TRAMPA DIAGNOSTICADA: si "/resumen" cayera en la ruta "/{id}", el servidor
// intentaria leer "resumen" como un entero y responderia 400. Esta prueba fija
// que "resumen" es una ruta propia y que "/{id}" sigue validando enteros.
func TestResumenNoSeConfundeConLaRutaConId(t *testing.T) {
	e := nuevoEntornoHTTP(t)

	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas/resumen", "", bearer(e.tokenAna))
	if rec.Code == http.StatusBadRequest {
		t.Fatalf("/api/tareas/resumen cayo en la ruta /{id} (400): %s", rec.Body.String())
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtenido %d", rec.Code)
	}

	// La ruta con id sigue siendo estricta con lo que no es un entero.
	otra := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas/resumenes", "", bearer(e.tokenAna))
	verificarErrorSobre(t, otra, http.StatusBadRequest, "parametro_invalido", false)
}

func TestExpirarElTokenCortaElAccesoATareas(t *testing.T) {
	e := nuevoEntornoHTTP(t)
	crearComo(t, e, e.tokenAna, "Antes de expirar")

	*e.reloj = e.reloj.Add(time.Hour + time.Second) // pasa la vigencia del token
	rec := ejecutarPeticion(e.router, http.MethodGet, "/api/tareas", "", bearer(e.tokenAna))
	verificarErrorSobre(t, rec, http.StatusUnauthorized, "no_autenticado", false)
}
