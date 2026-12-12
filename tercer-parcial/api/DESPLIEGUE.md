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
   - Paso 4 (ver la tabla de la sección 2b): `ENTORNO=produccion`, `METRICS_TOKEN`, `LOGIN_INTENTOS_MAX`,
     `LOGIN_VENTANA`, `SALUD_TIMEOUT`, `LOG_NIVEL`, `BCRYPT_COSTO`.
4. Guarda los cambios, ejecuta un redespliegue del servicio y comprueba que `/salud` responda con codigo `200`
   y `{"estado":"ok","bd":"ok","cache":"ok"}` (sin `REDIS_URL`, solo `bd`). El redespliegue final
   completo, con todas las comprobaciones del paso 4, está en la sección 4.
5. Varias réplicas: como el JWT no guarda estado en el servidor, basta con que todas las réplicas
   compartan el mismo `JWT_SECRETO` (y la misma `REDIS_URL`, para que la caché y su invalidación valgan para todas).

## 2b. Variables del paso 4 (operar la API)

| Variable | Por omisión | Para qué sirve |
| --- | --- | --- |
| `ENTORNO` | `produccion` | `desarrollo` o `produccion`. Decide el formato del log (texto legible vs JSON) y si `/metrics` puede abrirse sin token. Sin valor se asume `produccion`: lo seguro. |
| `LOG_NIVEL` | `info` | `debug`, `info`, `warn` o `error`. Con `debug` también salen los sondeos de `/salud` y `/metrics`. |
| `LOG_FORMATO` | según `ENTORNO` | `json` o `texto`. Opcional: fuerza el formato sin cambiar `ENTORNO` (el laboratorio de Docker lo usa para ver JSON en desarrollo). |
| `METRICS_TOKEN` | vacío | Si se define, `/metrics` exige `Authorization: Bearer <token>`. Vacío: abierto solo con `ENTORNO=desarrollo`; en cualquier otro caso responde **404** (no 403: no se anuncia lo que no se expone). |
| `LOGIN_INTENTOS_MAX` | `5` | Intentos de login **fallidos** tolerados por correo+IP; el siguiente (el 6.º) recibe 429. |
| `LOGIN_VENTANA` | `15m` | Lo que dura la cuenta de fallos (ventana fija) y base del `Retry-After`. |
| `SALUD_TIMEOUT` | `2s` | Plazo propio de cada comprobación de `/salud` (base, Redis). |
| `BCRYPT_COSTO` | `12` | Costo de bcrypt, de 4 a 31 (cada +1 duplica el tiempo). Fuera de rango, la API no arranca; por debajo de 12 arranca con un aviso. Se elige midiendo (ver `VERIFICACION_PASO4.md`). |

Decisiones que conviene entender:

- **`/metrics` no es público.** Revela rutas, volumen y errores. En Render el blueprint genera un
  `METRICS_TOKEN`; Prometheus lo envía en `Authorization: Bearer`. Sin token configurado, la ruta
  responde 404 en la nube.
- **El límite de tasa vive en Redis cuando hay `REDIS_URL`**, así que varias réplicas comparten el
  contador. Sin Redis (o si Redis cae) pasa a memoria **y lo dice en el log**: entonces cada réplica
  cuenta por su lado y un reinicio lo borra.
- **Detrás del balanceador de Render la IP que ve la API es la del balanceador** (no se lee
  `X-Forwarded-For` porque lo escribe el cliente y se podría falsificar). En la práctica el límite
  funciona por correo; es lo más seguro por omisión.
- **Vivo vs. listo.** `/salud/vivo` (el proceso respira; no toca la base) y `/salud` (listo: revisa
  base y caché con su propio plazo). `render.yaml` usa `/salud/vivo` como chequeo para que una base
  lenta no provoque reinicios en cadena.

## 3. Cliente web

Configura la variable `VITE_API_URL` en el cliente web con la URL publica del servicio en Render (sin barra final), por ejemplo:

```env
VITE_API_URL=https://tareas-api.onrender.com
```

## 4. Redespliegue final (paso 4)

Esta sección **documenta** el procedimiento; no despliega nada por sí misma.

1. **Variables nuevas en Render.** Si usas `render.yaml`, sincroniza el blueprint: crea `ENTORNO=produccion`,
   `METRICS_TOKEN` (generado) y el resto con sus valores por omisión. Si configuraste el servicio a mano, agrégalas
   desde la tabla de la sección 2b. Cámbiale a `/salud/vivo` la ruta del *health check*.
2. **Redespliega** (Manual Deploy → *Deploy latest commit*) y espera a que el servicio quede *Live*.
3. **Comprobaciones contra la URL pública** (sustituye `URL`):

   ```bash
   URL=https://tu-api.onrender.com
   curl -s -o /dev/null -w '%{http_code}\n' $URL/salud/vivo      # 200
   curl -s $URL/salud                                              # {"estado":"ok","bd":"ok","cache":"ok"}
   curl -s -o /dev/null -w '%{http_code}\n' $URL/metrics          # 401 (con token) o 404 (sin token): NUNCA 200 sin credencial
   curl -s -H "Authorization: Bearer $METRICS_TOKEN" $URL/metrics | head -5
   for i in $(seq 1 8); do curl -s -o /dev/null -w "$i -> %{http_code}\n" -X POST $URL/api/auth/login \
     -H 'Content-Type: application/json' -d '{"correo":"nadie@ung.mx","contrasena":"mala"}'; done   # 401 x5, 429 x3
   ```

4. **Trazabilidad.** Provoca un error en el cliente desplegado (por ejemplo, abre una tarea que no existe), copia el
   «ID de solicitud» del aviso y búscalo en los *Logs* de Render: debe aparecer la línea con ese `request_id`.
5. **README.** Escribe la URL pública en el `README.md` del repositorio y cambia `VITE_API_URL` del cliente si la URL cambió
   (se incrusta al compilar: hay que reconstruir el cliente).
6. Si `/metrics` da 200 sin credencial, **retira el despliegue**: algo está mal en `ENTORNO` o `METRICS_TOKEN`.
