// Comando inyeccion: DEMO DE CLASE de por qué jamás se arma SQL concatenando
// texto del usuario. Trabaja SOLO con su propia tabla de juguete
// (libros_juguete), que crea y repuebla en cada corrida; no toca "libros".
//
//	go run ./cmd/inyeccion          (con DATABASE_URL apuntando a localhost)
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Println("conexión:", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Tabla de juguete, recién hecha.
	_, err = pool.Exec(ctx, `
		DROP TABLE IF EXISTS libros_juguete;
		CREATE TABLE libros_juguete (id SERIAL PRIMARY KEY, titulo TEXT NOT NULL);
		INSERT INTO libros_juguete (titulo) VALUES ('Aura'), ('Pedro Páramo'), ('Ficciones');`)
	if err != nil {
		fmt.Println("preparar tabla:", err)
		os.Exit(1)
	}

	entradas := []string{
		"Pedro Páramo",                      // un usuario normal
		"x' OR '1'='1",                      // el clásico: la condición siempre es verdadera
		"x'; DROP TABLE libros_juguete; --", // el destructivo
	}
	for _, e := range entradas {
		fmt.Printf("\n### El usuario escribe: %s\n", e)
		malo(ctx, pool, e)
		bueno(ctx, pool, e)
	}
}

// malo concatena: el texto del usuario se vuelve PARTE DEL CÓDIGO SQL.
func malo(ctx context.Context, pool *pgxpool.Pool, titulo string) {
	q := fmt.Sprintf("SELECT id, titulo FROM libros_juguete WHERE titulo = '%s'", titulo)
	fmt.Println("  MALO  →", q)
	// Exec sin argumentos usa el protocolo SIMPLE, que acepta varias
	// sentencias separadas por ";". Justo lo que el atacante necesita.
	tag, err := pool.Exec(ctx, q)
	if err != nil {
		fmt.Println("         error:", err)
		return
	}
	fmt.Println("         resultado:", tag.String())
}

// bueno parametriza: el texto viaja APARTE y PostgreSQL lo trata como dato.
func bueno(ctx context.Context, pool *pgxpool.Pool, titulo string) {
	fmt.Println("  BUENO → SELECT id, titulo FROM libros_juguete WHERE titulo = $1")
	var n int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM libros_juguete WHERE titulo = $1", titulo).Scan(&n)
	if err != nil {
		fmt.Println("         error:", err)
		return
	}
	fmt.Printf("         filas que coinciden: %d\n", n)
}
