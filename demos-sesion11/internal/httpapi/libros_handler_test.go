package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"biblioteca/internal/domain"
	"biblioteca/internal/service"
)

// repoFalso cumple service.LibroRepo guardando libros en un mapa, sin base de
// datos. Esta es la recompensa de la arquitectura por capas: probamos HTTP +
// servicio completos sin levantar PostgreSQL.
type repoFalso struct {
	libros map[int64]domain.Libro
	sig    int64
}

func (r *repoFalso) Crear(_ context.Context, l domain.Libro) (int64, error) {
	r.sig++
	l.ID, l.Disponibles, l.AutorNombre = r.sig, l.Copias, "Autor de prueba"
	r.libros[l.ID] = l
	return l.ID, nil
}

func (r *repoFalso) Obtener(_ context.Context, id int64) (domain.Libro, error) {
	l, ok := r.libros[id]
	if !ok {
		return domain.Libro{}, fmt.Errorf("libro %d: %w", id, domain.ErrNoEncontrado)
	}
	return l, nil
}

func (r *repoFalso) Listar(context.Context, domain.FiltroLibros) (domain.Pagina[domain.Libro], error) {
	return domain.Pagina[domain.Libro]{}, nil
}

func (r *repoFalso) Actualizar(_ context.Context, l domain.Libro) error {
	if _, ok := r.libros[l.ID]; !ok {
		return domain.ErrNoEncontrado
	}
	r.libros[l.ID] = l
	return nil
}

func (r *repoFalso) Eliminar(_ context.Context, id int64) error {
	if _, ok := r.libros[id]; !ok {
		return domain.ErrNoEncontrado
	}
	delete(r.libros, id)
	return nil
}

// nuevoServidor arma el router REAL con el repositorio FALSO.
func nuevoServidor() http.Handler {
	libros := NuevoLibrosHandler(service.NuevoLibroService(&repoFalso{libros: map[int64]domain.Libro{}}))
	return NuevoRouter(Handlers{Libros: libros, Autores: &AutoresHandler{}, Prestamos: &PrestamosHandler{}})
}

func TestLibrosHTTP(t *testing.T) {
	srv := nuevoServidor()

	casos := []struct {
		nombre, metodo, ruta, cuerpo string
		quiero                       int
	}{
		{"crear válido", "POST", "/libros", `{"titulo":"Aura","autor_id":3,"anio":1962,"copias":2}`, 201},
		{"leer el creado", "GET", "/libros/1", "", 200},
		{"leer inexistente", "GET", "/libros/999", "", 404},
		{"id no numérico", "GET", "/libros/abc", "", 400},
		{"título muy corto", "POST", "/libros", `{"titulo":"A","autor_id":3,"anio":1962}`, 422},
		{"campo desconocido", "POST", "/libros", `{"titlo":"Aura"}`, 400},
		{"patch copias", "PATCH", "/libros/1", `{"copias":5}`, 200},
		{"orden inventado", "GET", "/libros?orden=precio", "", 400},
		{"borrar", "DELETE", "/libros/1", "", 204},
		{"borrar otra vez", "DELETE", "/libros/1", "", 404},
	}
	// Los casos corren EN ORDEN y comparten el servidor: "leer el creado"
	// depende de "crear válido". Por eso no usamos t.Parallel aquí.
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			req := httptest.NewRequest(c.metodo, c.ruta, strings.NewReader(c.cuerpo))
			rec := httptest.NewRecorder() // un ResponseWriter que guarda todo en memoria
			srv.ServeHTTP(rec, req)
			if rec.Code != c.quiero {
				t.Errorf("%s %s = %d; quiero %d. Cuerpo: %s", c.metodo, c.ruta, rec.Code, c.quiero, rec.Body)
			}
		})
	}
}
