# Cliente web «Tareas»

Cliente web del laboratorio del 3.er parcial de Back-End. Es una aplicación de una sola
página hecha con Vite, React, TypeScript y Bootstrap. **No tiene backend propio**: toda la
información la obtiene de la API que cada alumno construye en Go.

La aplicación sirve como material de investigación: su código y sus pantallas muestran qué
necesita el cliente de la API, pero no publican el contrato ni una tabla de rutas.

## Requisitos

- Node.js 22 o superior
- npm

## Cómo correrlo

```bash
npm install
npm run dev
```

La aplicación queda disponible en <http://localhost:5173>.

Otros comandos útiles:

```bash
npm test          # ejecuta las pruebas
npm run typecheck # comprueba los tipos sin generar archivos
npm run build     # compila la aplicación para producción
npm run preview   # sirve localmente la compilación de producción
```

## Cómo apuntarlo a la API

La dirección de la API se toma de la variable `VITE_API_URL`. Para configurarla:

```bash
cp .env.example .env
```

Edita `.env` y ajusta el valor, por ejemplo:

```dotenv
VITE_API_URL=http://localhost:8080
```

Después reinicia `npm run dev` para que Vite vuelva a leer el archivo. Si la variable no
está definida, se usa `http://localhost:8080` como valor por omisión.

## Cómo correrlo con Docker

```bash
docker build --build-arg VITE_API_URL=http://localhost:8080 -t tareas-cliente .
docker run -p 5173:80 tareas-cliente
```

La aplicación queda disponible en <http://localhost:5173>. El contenedor sirve la
compilación estática con nginx y redirige las rutas del cliente a `index.html`.

## Cómo investigar el cliente

- **Lee `src/api/`.** Es la única capa que conoce la dirección de la API, las rutas y la
  forma del JSON. Cada archivo empieza con un comentario que explica qué necesita la
  pantalla, no qué debe implementar el servidor.
- **Usa las DevTools del navegador.** En la pestaña **Red** puedes observar cada petición
  que hace el cliente, sus cabeceras, su cuerpo y la respuesta del servidor. En la
  pestaña **Consola** aparecen los errores de red y los avisos de la aplicación.
- **Abre el panel «Estado de la API»** en `/estado`. Comprueba qué capacidades responden,
  muestra los códigos obtenidos y permite lanzar una prueba de escritura con confirmación.
  Las sondas automáticas del panel solo leen información.
- **Recorre las pantallas** `/tareas`, `/tareas/nueva`, `/tareas/:id`, `/tablero`, `/login`
  y `/registro` para ver qué datos necesita cada una y cómo se comporta cuando la API
  todavía no está completa.
- **Sigue la pista de la sesión.** La aplicación funciona sin autenticación y solo pide
  iniciar sesión cuando la API responde que hace falta. Los avisos de error muestran el
  identificador de solicitud para que puedas correlacionarlo con los registros del servidor.

## Estructura

La explicación de las capas, la regla de dependencias y el árbol de archivos están en
[`ARQUITECTURA.md`](./ARQUITECTURA.md).
