package httpapi

import (
	"time"

	"biblioteca/internal/domain"
)

// DTO = Data Transfer Object: la forma de los datos EN EL CABLE (JSON).
// Se separan de las entidades del dominio por dos razones:
//   - Entrada: el cliente no puede mandar "id", "disponibles" ni "creado_en"
//     porque esos campos NI SIQUIERA EXISTEN en el DTO de entrada
//     (protección contra "asignación masiva").
//   - Salida: el JSON puede cambiar de nombres sin tocar el dominio, y nunca se
//     filtra por descuido un campo interno (como hash_pass en usuarios).

// ------------------------------------------------------------------ autores --

type AutorEntrada struct {
	Nombre       string `json:"nombre"`
	Nacionalidad string `json:"nacionalidad"`
}

func (e AutorEntrada) aDominio() domain.Autor {
	return domain.Autor{Nombre: e.Nombre, Nacionalidad: e.Nacionalidad}
}

type AutorSalida struct {
	ID           int64     `json:"id"`
	Nombre       string    `json:"nombre"`
	Nacionalidad string    `json:"nacionalidad,omitempty"` // omitempty: si es "", no aparece
	CreadoEn     time.Time `json:"creado_en"`
}

func autorDeDominio(a domain.Autor) AutorSalida {
	return AutorSalida{ID: a.ID, Nombre: a.Nombre, Nacionalidad: a.Nacionalidad, CreadoEn: a.CreadoEn}
}

// ------------------------------------------------------------------- libros --

type LibroEntrada struct {
	Titulo  string `json:"titulo"`
	AutorID int64  `json:"autor_id"`
	ISBN    string `json:"isbn"`
	Anio    int    `json:"anio"`
	Copias  int    `json:"copias"`
}

func (e LibroEntrada) aDominio() domain.Libro {
	return domain.Libro{Titulo: e.Titulo, AutorID: e.AutorID, ISBN: e.ISBN, Anio: e.Anio, Copias: e.Copias}
}

// LibroParcial es para PATCH: todo puntero, para distinguir "no vino" de "vino en cero".
type LibroParcial struct {
	Titulo  *string `json:"titulo"`
	AutorID *int64  `json:"autor_id"`
	ISBN    *string `json:"isbn"`
	Anio    *int    `json:"anio"`
	Copias  *int    `json:"copias"`
}

type LibroSalida struct {
	ID            int64     `json:"id"`
	Titulo        string    `json:"titulo"`
	AutorID       int64     `json:"autor_id"`
	Autor         string    `json:"autor"`
	ISBN          string    `json:"isbn,omitempty"`
	Anio          int       `json:"anio"`
	Copias        int       `json:"copias"`
	Disponibles   int       `json:"disponibles"`
	CreadoEn      time.Time `json:"creado_en"`
	ActualizadoEn time.Time `json:"actualizado_en"`
}

func libroDeDominio(l domain.Libro) LibroSalida {
	return LibroSalida{
		ID: l.ID, Titulo: l.Titulo, AutorID: l.AutorID, Autor: l.AutorNombre,
		ISBN: l.ISBN, Anio: l.Anio, Copias: l.Copias, Disponibles: l.Disponibles,
		CreadoEn: l.CreadoEn, ActualizadoEn: l.ActualizadoEn,
	}
}

// ---------------------------------------------------------------- préstamos --

type PrestamoEntrada struct {
	LibroID   int64 `json:"libro_id"`
	UsuarioID int64 `json:"usuario_id"`
	Dias      int   `json:"dias"` // opcional: 0 = el servicio pone 14
}

type PrestamoSalida struct {
	ID         int64      `json:"id"`
	LibroID    int64      `json:"libro_id"`
	UsuarioID  int64      `json:"usuario_id"`
	PrestadoEn time.Time  `json:"prestado_en"`
	VenceEn    time.Time  `json:"vence_en"`
	DevueltoEn *time.Time `json:"devuelto_en"` // nil → null en JSON
	Activo     bool       `json:"activo"`
}

func prestamoDeDominio(p domain.Prestamo) PrestamoSalida {
	return PrestamoSalida{
		ID: p.ID, LibroID: p.LibroID, UsuarioID: p.UsuarioID,
		PrestadoEn: p.PrestadoEn, VenceEn: p.VenceEn, DevueltoEn: p.DevueltoEn,
		Activo: p.Activo(),
	}
}

// ---------------------------------------------------------------- paginado --

// PaginaSalida envuelve cualquier listado con sus metadatos de paginación.
type PaginaSalida[T any] struct {
	Datos   []T   `json:"datos"`
	Pagina  int   `json:"pagina"`
	Tam     int   `json:"tam"`
	Total   int64 `json:"total"`
	Paginas int64 `json:"paginas"`
}

// paginaDeDominio convierte Pagina[A] (dominio) en PaginaSalida[B] (JSON)
// aplicando la función conv a cada elemento.
func paginaDeDominio[A, B any](p domain.Pagina[A], conv func(A) B) PaginaSalida[B] {
	datos := make([]B, 0, len(p.Datos)) // make con 0: lista vacía es [] y no null
	for _, x := range p.Datos {
		datos = append(datos, conv(x))
	}
	return PaginaSalida[B]{Datos: datos, Pagina: p.Pagina, Tam: p.Tam, Total: p.Total, Paginas: p.Paginas}
}
