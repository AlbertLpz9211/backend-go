// Configuración común de las pruebas: matchers de jest-dom y servidor MSW que simula la API.
import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterAll, afterEach, beforeAll } from 'vitest'
import { servidor } from './servidor'

beforeAll(() => servidor.listen({ onUnhandledFrame: 'error' }))
afterEach(() => {
  servidor.resetHandlers()
  cleanup()
  try { localStorage.clear() } catch { /* sin almacenamiento */ }
})
afterAll(() => servidor.close())
