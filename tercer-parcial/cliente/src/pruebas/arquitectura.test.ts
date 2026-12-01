// Comprueba la regla de dependencias: solo src/api/ puede usar fetch y src/api/ no puede
// depender de React.
import { readdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const RAIZ_SRC = path.resolve(process.cwd(), 'src')
const RAIZ_API = path.join(RAIZ_SRC, 'api')

function recorrer(directorio: string): string[] {
  const encontrados: string[] = []
  for (const entrada of readdirSync(directorio, { withFileTypes: true })) {
    const ruta = path.join(directorio, entrada.name)
    if (entrada.isDirectory()) {
      encontrados.push(...recorrer(ruta))
    } else if (ruta.endsWith('.ts') || ruta.endsWith('.tsx')) {
      encontrados.push(ruta)
    }
  }
  return encontrados
}

const archivos = recorrer(RAIZ_SRC)

// Se construye con una cadena para que esta propia prueba no se detecte a sí misma.
const PATRON_FETCH = new RegExp('\\bfetch\\s*\\(')
const PATRON_REACT = /(?:from\s+|import\s+)['"]react(?:-dom)?(?:\/[^'"]*)?['"]/

describe('arquitectura por capas', () => {
  it('solo src/api/ puede llamar a fetch', () => {
    const infractores = archivos
      .filter((archivo) => !archivo.startsWith(RAIZ_API + path.sep))
      .filter((archivo) => PATRON_FETCH.test(readFileSync(archivo, 'utf8')))

    expect(infractores).toEqual([])
  })

  it('ningún archivo de src/api/ importa React', () => {
    const infractores = archivos
      .filter((archivo) => archivo.startsWith(RAIZ_API + path.sep))
      .filter((archivo) => PATRON_REACT.test(readFileSync(archivo, 'utf8')))

    expect(infractores).toEqual([])
  })
})
