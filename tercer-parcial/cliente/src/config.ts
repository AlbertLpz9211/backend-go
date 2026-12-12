// URL base de la API. Se toma de VITE_API_URL (archivo .env) y, si no existe, de localhost:8080.
export const URL_API: string = import.meta.env.VITE_API_URL ?? 'http://localhost:8080'
