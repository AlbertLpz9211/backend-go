package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

// Estas pruebas corren contra PostgreSQL REAL (DATABASE_URL_PRUEBAS) y prueban lo
// importante del paso 3: cada consulta lleva `usuario_id` en el WHERE.

func tareaSimple(titulo string) domain.Tarea {
	return domain.Tarea{Titulo: titulo, Descripcion: "d", Prioridad: domain.PrioridadMedia}
}

func TestAislamientoPorUsuarioEnTodasLasOperaciones(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoTareaRepoPG(pool)
	ctx := context.Background()
	idA := crearUsuarioDirecto(t, pool, "a@ung.mx")
	idB := crearUsuarioDirecto(t, pool, "b@ung.mx")

	deA, err := repo.Crear(ctx, idA, tareaSimple("Tarea de A"))
	if err != nil {
		t.Fatal(err)
	}

	// B intenta de todo con el id de la tarea de A: siempre "no encontrada" (404), nunca "prohibido".
	if _, err := repo.Obtener(ctx, idB, deA.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Errorf("Obtener ajena: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
	if _, err := repo.Actualizar(ctx, idB, domain.Tarea{ID: deA.ID, Titulo: "Hackeada", Prioridad: domain.PrioridadAlta, Completada: true}); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Errorf("Actualizar ajena: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
	if err := repo.Eliminar(ctx, idB, deA.ID); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Errorf("Eliminar ajena: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}

	// La tarea de A sigue exactamente igual.
	intacta, err := repo.Obtener(ctx, idA, deA.ID)
	if err != nil {
		t.Fatalf("la tarea de A debe seguir existiendo: %v", err)
	}
	if intacta.Titulo != "Tarea de A" || intacta.Completada || intacta.Prioridad != domain.PrioridadMedia {
		t.Fatalf("la tarea de A cambio por el ataque de B: %+v", intacta)
	}
}

func TestListarYContarSoloTareasDelUsuario(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoTareaRepoPG(pool)
	ctx := context.Background()
	idA := crearUsuarioDirecto(t, pool, "a@ung.mx")
	idB := crearUsuarioDirecto(t, pool, "b@ung.mx")

	for _, titulo := range []string{"A uno", "A dos", "A tres"} {
		if _, err := repo.Crear(ctx, idA, tareaSimple(titulo)); err != nil {
			t.Fatal(err)
		}
	}
	for _, titulo := range []string{"B uno", "B dos"} {
		if _, err := repo.Crear(ctx, idB, tareaSimple(titulo)); err != nil {
			t.Fatal(err)
		}
	}

	// El COUNT de la paginacion tambien debe filtrar: total=3 (no 5) para A.
	paginaA, err := repo.Listar(ctx, idA, domain.FiltroTareas{Pagina: 1, Limite: 2, Orden: domain.OrdenTituloAsc})
	if err != nil {
		t.Fatal(err)
	}
	if paginaA.Total != 3 || len(paginaA.Datos) != 2 {
		t.Fatalf("A: total esperado 3 con 2 filas en la pagina; obtenido total=%d filas=%d", paginaA.Total, len(paginaA.Datos))
	}
	if paginaA.Datos[0].Titulo != "A dos" || paginaA.Datos[1].Titulo != "A tres" {
		t.Fatalf("A: filas inesperadas %+v", paginaA.Datos)
	}

	paginaB, err := repo.Listar(ctx, idB, domain.FiltroTareas{Pagina: 1, Limite: 10, Orden: domain.OrdenTituloAsc})
	if err != nil {
		t.Fatal(err)
	}
	if paginaB.Total != 2 || len(paginaB.Datos) != 2 || paginaB.Datos[0].Titulo != "B dos" {
		t.Fatalf("B: resultado inesperado %+v", paginaB)
	}

	// El filtro de texto tampoco debe cruzar usuarios: "uno" existe en A y en B.
	buscaA, _ := repo.Listar(ctx, idA, domain.FiltroTareas{Texto: "uno", Pagina: 1, Limite: 10, Orden: domain.OrdenTituloAsc})
	if buscaA.Total != 1 || len(buscaA.Datos) != 1 || buscaA.Datos[0].Titulo != "A uno" {
		t.Fatalf("busqueda de A inesperada: %+v", buscaA)
	}

	// Un usuario sin tareas ve lista vacia, no las de otros.
	idC := crearUsuarioDirecto(t, pool, "c@ung.mx")
	paginaC, _ := repo.Listar(ctx, idC, domain.FiltroTareas{Pagina: 1, Limite: 10})
	if paginaC.Total != 0 || len(paginaC.Datos) != 0 {
		t.Fatalf("C no tiene tareas: %+v", paginaC)
	}
}

func TestCrearConUsuarioInexistenteFalla(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoTareaRepoPG(pool)

	if _, err := repo.Crear(context.Background(), 987654, tareaSimple("Sin dueño")); err == nil {
		t.Fatal("la llave foranea debe impedir tareas de un usuario inexistente")
	}
}

func TestBorrarUsuarioBorraSusTareasEnCascada(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoTareaRepoPG(pool)
	ctx := context.Background()
	idA := crearUsuarioDirecto(t, pool, "a@ung.mx")
	idB := crearUsuarioDirecto(t, pool, "b@ung.mx")
	_, _ = repo.Crear(ctx, idA, tareaSimple("A uno"))
	_, _ = repo.Crear(ctx, idA, tareaSimple("A dos"))
	_, _ = repo.Crear(ctx, idB, tareaSimple("B uno"))

	if _, err := pool.Exec(ctx, "DELETE FROM usuarios WHERE id = $1", idA); err != nil {
		t.Fatal(err)
	}

	var restantes int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM tareas").Scan(&restantes); err != nil {
		t.Fatal(err)
	}
	if restantes != 1 {
		t.Fatalf("ON DELETE CASCADE: debia quedar solo la tarea de B, quedaron %d", restantes)
	}
}

func TestResumenContadoresYVencidas(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoTareaRepoPG(pool)
	ctx := context.Background()
	idA := crearUsuarioDirecto(t, pool, "a@ung.mx")
	idB := crearUsuarioDirecto(t, pool, "b@ung.mx")

	// "Hoy" lo decide la BASE (CURRENT_DATE), igual que la consulta del resumen.
	var hoy, ayer, manana string
	if err := pool.QueryRow(ctx, "SELECT CURRENT_DATE::text, (CURRENT_DATE - 1)::text, (CURRENT_DATE + 1)::text").Scan(&hoy, &ayer, &manana); err != nil {
		t.Fatal(err)
	}

	casos := []struct {
		titulo     string
		completada bool
		vence      *string
	}{
		{"pendiente vencida ayer", false, &ayer},       // cuenta como vencida
		{"pendiente que vence hoy", false, &hoy},       // hoy NO es vencida (vence < hoy)
		{"pendiente que vence manana", false, &manana}, // no vencida
		{"pendiente sin fecha", false, nil},            // no vencida
		{"completada con fecha pasada", true, &ayer},   // completada: nunca vencida
		{"completada sin fecha", true, nil},
	}
	for _, c := range casos {
		tarea := tareaSimple(c.titulo)
		tarea.Completada = c.completada
		tarea.Vence = c.vence
		if _, err := repo.Crear(ctx, idA, tarea); err != nil {
			t.Fatal(err)
		}
	}
	// Tareas de B que NO deben contarse en el resumen de A.
	for i := 0; i < 4; i++ {
		tarea := tareaSimple("de B")
		tarea.Vence = &ayer
		if _, err := repo.Crear(ctx, idB, tarea); err != nil {
			t.Fatal(err)
		}
	}

	resA, err := repo.Resumen(ctx, idA)
	if err != nil {
		t.Fatal(err)
	}
	esperado := domain.ResumenTareas{Total: 6, Pendientes: 4, Completadas: 2, Vencidas: 1}
	if resA != esperado {
		t.Fatalf("resumen de A: obtenido %+v, esperado %+v", resA, esperado)
	}

	resB, _ := repo.Resumen(ctx, idB)
	if resB != (domain.ResumenTareas{Total: 4, Pendientes: 4, Completadas: 0, Vencidas: 4}) {
		t.Fatalf("resumen de B inesperado: %+v", resB)
	}

	// Usuario sin tareas: ceros (no error, no NULL).
	idC := crearUsuarioDirecto(t, pool, "c@ung.mx")
	resC, err := repo.Resumen(ctx, idC)
	if err != nil || resC != (domain.ResumenTareas{}) {
		t.Fatalf("resumen de un usuario sin tareas debe ser todo ceros: %+v err=%v", resC, err)
	}
}

// --- usuarios ---

func TestUsuarioRepoCrearYBuscar(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoUsuarioRepoPG(pool)
	ctx := context.Background()

	creado, err := repo.Crear(ctx, domain.Usuario{Nombre: "Ana Pérez", Correo: "ana@ung.mx", HashContrasena: "$2a$04$hashdeprueba"})
	if err != nil {
		t.Fatalf("Crear fallo: %v", err)
	}
	if creado.ID <= 0 || creado.Nombre != "Ana Pérez" || creado.Correo != "ana@ung.mx" || creado.Creada.IsZero() {
		t.Fatalf("usuario creado inesperado: %+v", creado)
	}

	porCorreo, err := repo.BuscarPorCorreo(ctx, "ana@ung.mx")
	if err != nil {
		t.Fatal(err)
	}
	if porCorreo.ID != creado.ID || porCorreo.HashContrasena != "$2a$04$hashdeprueba" {
		t.Fatalf("BuscarPorCorreo debe traer el hash para poder comparar: %+v", porCorreo)
	}

	porID, err := repo.ObtenerPorID(ctx, creado.ID)
	if err != nil || porID.Correo != "ana@ung.mx" || porID.Nombre != "Ana Pérez" {
		t.Fatalf("ObtenerPorID inesperado: %+v err=%v", porID, err)
	}

	if _, err := repo.BuscarPorCorreo(ctx, "nadie@ung.mx"); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("correo inexistente: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
	if _, err := repo.ObtenerPorID(ctx, 424242); !errors.Is(err, domain.ErrNoEncontrado) {
		t.Fatalf("id inexistente: se esperaba ErrNoEncontrado, se obtuvo %v", err)
	}
}

func TestUsuarioRepoCorreoDuplicadoEsErrDuplicado(t *testing.T) {
	pool := abrirBasePruebas(t)
	repo := NuevoUsuarioRepoPG(pool)
	ctx := context.Background()

	if _, err := repo.Crear(ctx, domain.Usuario{Nombre: "Uno", Correo: "dup@ung.mx", HashContrasena: "h"}); err != nil {
		t.Fatal(err)
	}
	// La unicidad la garantiza la BASE (indice UNIQUE), traducida a un error de dominio.
	if _, err := repo.Crear(ctx, domain.Usuario{Nombre: "Dos", Correo: "dup@ung.mx", HashContrasena: "h2"}); !errors.Is(err, domain.ErrDuplicado) {
		t.Fatalf("se esperaba ErrDuplicado, se obtuvo %v", err)
	}
}

// --- migracion 000002 ---

func TestMigracion2ConservaTareasPreexistentesAsignandolasAUnUsuarioHuerfano(t *testing.T) {
	pool := abrirBasePruebas(t)
	ctx := context.Background()

	// Se simula una base del paso 2: solo migracion 1, con tareas ya creadas.
	limpiarEsquema(t, pool)
	aplicarMigracion(t, pool, "000001_tareas.up.sql")
	if _, err := pool.Exec(ctx, `INSERT INTO tareas (titulo) VALUES ('vieja 1'), ('vieja 2')`); err != nil {
		t.Fatal(err)
	}

	aplicarMigracion(t, pool, "000002_usuarios.up.sql")

	var sinDueno, conDueno int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM tareas WHERE usuario_id IS NULL").Scan(&sinDueno)
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM tareas t JOIN usuarios u ON u.id = t.usuario_id WHERE u.correo = 'huerfanas@invalido.local'`).Scan(&conDueno)
	if sinDueno != 0 || conDueno != 2 {
		t.Fatalf("las 2 tareas previas deben quedar asignadas al usuario huerfano: sinDueno=%d conDueno=%d", sinDueno, conDueno)
	}

	// La columna ya es obligatoria.
	if _, err := pool.Exec(ctx, `INSERT INTO tareas (titulo) VALUES ('sin dueño')`); err == nil {
		t.Fatal("usuario_id debe ser NOT NULL tras la migracion")
	}
}

func TestMigracion2EnBaseVaciaNoCreaUsuarios(t *testing.T) {
	pool := abrirBasePruebas(t)

	var usuarios int
	if err := pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM usuarios").Scan(&usuarios); err != nil {
		t.Fatal(err)
	}
	if usuarios != 0 {
		t.Fatalf("con la base vacia no debe inventarse ningun usuario, hay %d", usuarios)
	}
}

func TestMigracion2DownYDeNuevoUp(t *testing.T) {
	pool := abrirBasePruebas(t)
	ctx := context.Background()
	idA := crearUsuarioDirecto(t, pool, "a@ung.mx")
	if _, err := NuevoTareaRepoPG(pool).Crear(ctx, idA, tareaSimple("sobrevive")); err != nil {
		t.Fatal(err)
	}

	aplicarMigracion(t, pool, "000002_usuarios.down.sql")

	var tareas int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM tareas").Scan(&tareas); err != nil || tareas != 1 {
		t.Fatalf("la tarea debe sobrevivir al down: tareas=%d err=%v", tareas, err)
	}
	if _, err := pool.Exec(ctx, "SELECT usuario_id FROM tareas"); err == nil {
		t.Fatal("tras el down la columna usuario_id ya no debe existir")
	}
	if _, err := pool.Exec(ctx, "SELECT 1 FROM usuarios"); err == nil {
		t.Fatal("tras el down la tabla usuarios ya no debe existir")
	}

	// El ciclo up -> down -> up debe poder repetirse.
	aplicarMigracion(t, pool, "000002_usuarios.up.sql")
	var huerfanas int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM usuarios WHERE correo = 'huerfanas@invalido.local'").Scan(&huerfanas)
	if huerfanas != 1 {
		t.Fatalf("al volver a subir, la tarea sin dueño debe ir al usuario huerfano; usuarios huerfanos=%d", huerfanas)
	}
}
