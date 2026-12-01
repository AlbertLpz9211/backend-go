# Arquitectura del cliente «Tareas»

## Capas y regla de dependencias

El cliente está organizado en capas con una dirección única de dependencias:

```
paginas/  →  hooks/ y componentes/  →  sesion/  →  api/  →  config.ts
```

- **`paginas/`** compone las pantallas completas y decide qué mostrar según el estado.
- **`hooks/`** concentra la lógica reutilizable de las pantallas (lista y salud).
- **`componentes/`** contiene piezas de interfaz reutilizables y sin acceso directo a la red.
- **`sesion/`** mantiene el usuario, el token y la reacción a una sesión caducada.
- **`api/`** es la única capa que conoce la dirección del servidor, las rutas y la forma del
  JSON. No importa nada de React.
- **`config.ts`** expone la dirección base de la API a partir del entorno.

Reglas que se respetan en todo el proyecto:

1. Solo `src/api/` usa `fetch`.
2. `src/api/` no importa React ni componentes.
3. Las páginas y los componentes nunca construyen direcciones ni conocen detalles del
   protocolo; piden datos a `api/` o a los hooks.
4. Los textos, nombres y comentarios están en español.

## Árbol de carpetas

```
cliente/
├── Dockerfile                    compilación multietapa y servicio con nginx
├── nginx.conf                   configuración del servidor estático con respaldo a index.html
├── .dockerignore                archivos excluidos de la imagen
├── .env.example                 ejemplo de configuración de la dirección de la API
├── index.html                   documento raíz de Vite
├── package.json                 dependencias y comandos del proyecto
├── tsconfig.json                configuración estricta de TypeScript
├── vite.config.ts               configuración de Vite y de las pruebas
├── README.md                    guía para alumnos
├── ARQUITECTURA.md              este documento
└── src/
    ├── config.ts                dirección base de la API tomada del entorno
    ├── main.tsx                 arranque, Bootstrap, enrutador y proveedor de sesión
    ├── App.tsx                  definición de las rutas del cliente
    ├── api/
    │   ├── http.ts              puerta única hacia la API: URL, token, JSON y ErrorApi
    │   ├── tipos.ts             tipos que viajan por la red
    │   ├── salud.ts             consulta el estado de la API
    │   ├── tareas.ts            operaciones sobre las tareas y sus totales
    │   ├── auth.ts              registro, inicio de sesión y usuario actual
    │   └── token.ts             guarda, lee y borra el token en el navegador
    ├── sesion/
    │   ├── SesionContexto.tsx   usuario, token, inicio y cierre de sesión
    │   └── RutaProtegida.tsx    redirige al login cuando la API exige sesión
    ├── hooks/
    │   ├── useSalud.ts          sondeo periódico del estado de la API
    │   └── useTareas.ts         lista, filtros y paginación sincronizados con la URL
    ├── componentes/
    │   ├── BarraNavegacion.tsx  accesos principales, salud y zona de sesión
    │   ├── IndicadorSalud.tsx   insignia en línea, degradada o fuera de línea
    │   ├── AvisoError.tsx       aviso uniforme de errores de la API
    │   ├── FiltrosTareas.tsx    estado, búsqueda y orden de la lista
    │   ├── TablaTareas.tsx      filas, casilla de completada, insignias y acciones
    │   ├── FormularioTarea.tsx  formulario compartido por crear y editar
    │   ├── Paginacion.tsx       controles de página y total
    │   └── ConfirmarBorrado.tsx diálogo modal de confirmación
    ├── paginas/
    │   ├── TareasPagina.tsx         lista con filtros, tabla y paginación
    │   ├── NuevaTareaPagina.tsx     creación de una tarea
    │   ├── DetalleTareaPagina.tsx   detalle de una tarea y sus acciones
    │   ├── EditarTareaPagina.tsx    edición completa de una tarea
    │   ├── TableroPagina.tsx        tarjetas con los cuatro totales
    │   ├── EstadoApiPagina.tsx      panel de avance de capacidades de la API
    │   ├── LoginPagina.tsx          inicio de sesión y vuelta a la ruta original
    │   ├── RegistroPagina.tsx       creación de una cuenta
    │   └── NoEncontradaPagina.tsx   aviso para rutas desconocidas
    └── pruebas/
        ├── configuracion.ts        matchers y servidor simulado comunes
        ├── manejadores.ts          respuestas simuladas de la API
        ├── servidor.ts             servidor de pruebas compartido
        ├── utilidades.tsx          montaje de la aplicación y captura de peticiones
        ├── arquitectura.test.ts    regla de dependencias entre capas
        ├── aviso-error.test.tsx    pruebas del aviso de error
        ├── crear.test.tsx          pruebas de la pantalla de creación
        ├── detalle.test.tsx        pruebas de la pantalla de detalle
        ├── editar.test.tsx         pruebas de la pantalla de edición
        ├── estado.test.tsx         pruebas del panel de estado
        ├── formulario.test.tsx     pruebas del formulario compartido
        ├── indicador-salud.test.tsx pruebas del indicador de salud
        ├── lista.test.tsx          pruebas de la lista de tareas
        ├── login.test.tsx          pruebas del inicio de sesión
        ├── navegacion.test.tsx     pruebas de la barra y las rutas generales
        ├── registro.test.tsx       pruebas del registro
        ├── sesion.test.tsx         pruebas del comportamiento de la sesión
        └── tablero.test.tsx        pruebas del tablero de totales
```

Las pruebas de la capa `api/` viven junto a cada módulo (`http.test.ts`, `tareas.test.ts`,
`auth.test.ts`, `salud.test.ts` y `token.test.ts`).

## Menús, rutas y pantallas

| Menú o acceso | Ruta del cliente | Pantalla y qué hace |
|---|---|---|
| «Tareas» | `/tareas` | Lista paginada. Permite filtrar por estado, buscar, cambiar el orden, marcar tareas, editar, borrar con confirmación y navegar entre páginas. |
| «Nueva tarea» | `/tareas/nueva` | Formulario vacío. Al guardar, lleva al detalle de la tarea creada o avisa si la respuesta no permite identificar su identificador. |
| «Tablero» | `/tablero` | Cuatro tarjetas con total, pendientes, completadas y vencidas, con un botón para actualizar. |
| «Estado de la API» | `/estado` | Tabla de capacidades con su resultado y su código, además de una prueba de escritura que pide confirmación. |
| Título de una fila | `/tareas/:id` | Detalle con todos los campos y acciones para editar, borrar o volver a la lista. |
| Botón «Editar» | `/tareas/:id/editar` | Formulario cargado con la tarea. Al guardar vuelve al detalle. |
| Barra de sesión | `/login` | Inicio de sesión. Vuelve a la ruta de origen o a la lista. |
| Barra de sesión | `/registro` | Creación de una cuenta. Al terminar lleva al inicio de sesión con un aviso. |
| — | `/` | Redirige a la lista de tareas. |
| — | `*` | Muestra «Página no encontrada». |

Las rutas de tareas y el tablero se envuelven en `RutaProtegida`: mientras la API no exija
sesión se puede usar la aplicación sin autenticación; cuando la API responde que hace falta
sesión, la aplicación pide iniciar sesión y conserva la ruta de vuelta.
