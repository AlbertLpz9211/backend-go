# Despliegue en Neon, Upstash (o Render Key Value) y Render

## 1. Base de datos en Neon

1. Crea un proyecto PostgreSQL en Neon y obten la cadena de conexion de la base de datos.
2. Asegurate de que la cadena incluya `?sslmode=require` al final.
3. Exporta la variable en tu terminal y aplica la migracion inicial y la semilla:

```bash
export DATABASE_URL="postgres://USUARIO:CONTRASEÑA@HOST/BASE?sslmode=require"
psql "$DATABASE_URL" -f migraciones/000001_tareas.up.sql
psql "$DATABASE_URL" -f migraciones/000002_usuarios.up.sql
psql "$DATABASE_URL" -f migraciones/semilla.sql   # opcional: crea demo@ung.mx y otro@ung.mx
```

> La migración `000001` empieza con `DROP TABLE IF EXISTS tareas`: ejecútala solo en una base nueva.
> Si la base ya tenía tareas del paso 2, **no** repitas la 000001: aplica solo la `000002`, que
> asigna las tareas existentes a un usuario `huerfanas@invalido.local` (sin contraseña válida, nadie
> puede iniciar sesión con él) y vuelve obligatoria la columna `usuario_id`.
> La semilla trae contraseñas de laboratorio (`demo1234`, `otro1234`): **no la cargues en una base
> pública real**.

## 1b. Redis para la caché (opcional): Upstash o Render Key Value

La API guarda el resumen de tareas en Redis (`GET /api/tareas/resumen`). Es **opcional**: sin
`REDIS_URL` la API funciona igual, solo que calcula el resumen en Postgres cada vez. Y si Redis se
cae con la API encendida, la API sigue respondiendo (lo registra en el log y `/salud` marca
`"cache":"error"`).

**Opción A, Upstash (nivel gratuito):**
1. Crea una base Redis en Upstash y elige la región más cercana a la de Render.
2. Copia la cadena de conexión **con TLS**, que empieza con `rediss://` (dos «s»):
   `rediss://default:CONTRASEÑA@HOST.upstash.io:6379`.
3. Guárdala como `REDIS_URL` en Render (paso 2). Trátala como un secreto: no la pegues en git.

**Opción B, Render Key Value:** crea un servicio «Key Value» en la misma región que la API y usa su
*Internal Connection String* como `REDIS_URL` (solo es alcanzable desde dentro de Render).

(Ninguna de las dos opciones se desplegó ni se probó al escribir esta guía: el laboratorio solo
verificó Redis local en Docker.)

## 2. API en Render

1. En Render, crea un nuevo servicio de tipo Web Service conectado a este repositorio.
2. Selecciona el entorno Docker apuntando a `./Dockerfile` (o importa la configuracion desde `render.yaml`).
3. Configura las variables de entorno del servicio:
   - `PORT`: `8080`
   - `DATABASE_URL`: la cadena de Neon con `?sslmode=require`
   - `CORS_ORIGENES`: el origen del cliente web desplegado (por ejemplo, `https://tu-cliente.onrender.com`)
   - `JWT_SECRETO`: **obligatoria**, mínimo 32 caracteres, sin valor por omisión (si falta, la API no
     arranca). Genera una propia: `openssl rand -base64 48`. Con `render.yaml` Render la genera sola.
     Si la cambias, todos los tokens emitidos dejan de valer.
   - `JWT_DURACION`: vigencia del token, por ejemplo `24h` (por omisión 24 h).
   - `REDIS_URL`: la cadena de Upstash o de Render Key Value (opcional; ver 1b).
   - `RESUMEN_TTL`: cuánto vive el resumen en caché, por ejemplo `60s` (por omisión 60 s).
4. Guarda los cambios, ejecuta un redespliegue del servicio y comprueba que `/salud` responda con codigo `200`
   y `{"estado":"ok","bd":"ok","cache":"ok"}` (sin `REDIS_URL`, solo `bd`).
5. Varias réplicas: como el JWT no guarda estado en el servidor, basta con que todas las réplicas
   compartan el mismo `JWT_SECRETO` (y la misma `REDIS_URL`, para que la caché y su invalidación valgan para todas).

## 3. Cliente web

Configura la variable `VITE_API_URL` en el cliente web con la URL publica del servicio en Render (sin barra final), por ejemplo:

```env
VITE_API_URL=https://tareas-api.onrender.com
```
