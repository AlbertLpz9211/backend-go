package domain

// Pagina es una "rebanada" de resultados más los datos para pedir la siguiente.
// Es genérica ([T any]) para reutilizarla con autores y con libros.
type Pagina[T any] struct {
	Datos   []T
	Pagina  int
	Tam     int
	Total   int64
	Paginas int64
}
