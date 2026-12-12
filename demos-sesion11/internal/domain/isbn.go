package domain

import "strings"

// NormalizarISBN quita guiones y espacios: "978-607-1000-37-8" → "9786071000378".
// Así dos escrituras del mismo ISBN chocan en el índice UNIQUE, como debe ser.
func NormalizarISBN(s string) string {
	s = strings.ReplaceAll(s, "-", "")
	return strings.ReplaceAll(s, " ", "")
}

// ISBN13Valido revisa longitud, que todo sean dígitos y el dígito verificador.
//
// Receta del dígito verificador: se multiplican los 12 primeros dígitos por
// 1, 3, 1, 3, ... se suman, y el dígito 13 debe ser lo que le falta a esa suma
// para llegar a la siguiente decena.
//
//	9 7 8 6 0 7 1 0 0 0 3 7 | 8
//	×1×3×1×3×1×3×1×3×1×3×1×3
//	suma = 102  →  falta 8 para 110  →  dígito verificador = 8 ✔
func ISBN13Valido(isbn string) bool {
	if len(isbn) != 13 {
		return false
	}
	suma := 0
	for i, c := range isbn {
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0') // '7' - '0' = 7 (aritmética de caracteres)
		if i == 12 {
			return (suma+d)%10 == 0 // el total con el verificador debe ser múltiplo de 10
		}
		if i%2 == 0 {
			suma += d
		} else {
			suma += 3 * d
		}
	}
	return false // inalcanzable: el bucle siempre llega a i == 12
}
