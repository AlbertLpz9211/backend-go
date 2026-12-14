# Verificación de la sesión 23: perfilado con pprof, benchmarks y prueba de carga con k6

Este archivo reúne la **evidencia literal** del laboratorio de la sesión 23 (9-dic-2026): se mide la API de Tareas
del `paso-4` (sin paso nuevo), se encuentra un cuello de botella **real**, se corrige con **un solo cambio** y se vuelve
a medir exactamente igual. Todo se ejecutó el 12-dic-2026 en **una sola máquina**: macOS 26.5.1 (Darwin 25.5, arm64),
Apple M1 Pro de 10 núcleos y 16 GB de RAM; Docker Desktop con una máquina virtual de **10 CPU y 8 GB**; Go 1.26.5;
`postgres:17-alpine`, `redis:7-alpine`, `grafana/k6` **v2.4.0** (en contenedor, no se instala nada) y `benchstat`
(`golang.org/x/perf`). **Todo corre en la misma máquina**: la API, Postgres, Redis y el generador de carga (k6) se
reparten los mismos 10 núcleos de la VM, y había otros procesos ajenos (un clúster `kind` en Docker, un servidor de
desarrollo de Vite en el puerto 5173). Las cifras sirven para **comparar entre sí** el antes y el después, no como medida
absoluta de nada. Las salidas están pegadas tal cual (los archivos crudos están en `carga/resultados/`); solo se recortó,
cuando se dice, el ruido de compilación de Docker.

Índice: 1. Qué se agregó · 2. pprof servido aparte y protegido · 3. Volumen realista de datos · 4. El escenario de k6 y
la metodología · 5. Medición inicial · 6. El perfil de CPU bajo carga (`flat` vs. `cum`) · 7. Buscar el cuello de botella
(la base) · 8. La hipótesis (escrita antes del cambio) · 9. El cambio (con su diff) · 10. Medición final y comparación
honesta · 11. Benchmarks de Go y `benchstat` · 12. Pruebas, formato y congelado · 13. Hallazgos para el guion de clase ·
14. Lo que NO se pudo verificar.

---

## 0. Resumen en una tabla (todas las cifras salen de las secciones de abajo)

| Métrica (400 VU, media de 5 corridas) | Antes | Después | Cambio |
|---|---|---|---|
| p50 (ms) | 407.1 | 19.2 | -95 % |
| p90 (ms) | 846.3 | 631.4 | -25 % |
| p95 (ms) | 908.5 | 822.6 | -9 % |
| p99 (ms) | 990.1 | 1023.6 | +3 % |
| Peticiones por segundo | 461.5 | 688.5 | +49 % |
| Tasa de error | 0 % | 0 % | sin cambio |
| `COUNT` de búsqueda en aislado (ms) | ~80 | ~10 | ver sección 10 |
| Umbral `p(95)<500` | falla 5 de 5 | falla 5 de 5 | no se cumple |

**Lectura corta:** el cuello de botella **no estaba en Go** sino en Postgres (el `COUNT(*)` de la paginación cuando hay
búsqueda de texto). Un solo cambio (dos índices de trigramas) bajó la **mediana de 407 ms a 19 ms** y subió el
rendimiento **49 %**, pero el **p95 solo bajó 9 %** y el **p99 no mejoró**: con 400 usuarios virtuales la base sigue
saturada por *otras* consultas y el umbral `p95 < 500 ms` **sigue sin cumplirse**. La optimización funcionó donde se
midió, no resolvió todo, y así se reporta.

---

## 1. Qué se agregó (y qué no se tocó)

| Archivo (todo dentro de `tercer-parcial/api/`) | Para qué |
|---|---|
| `internal/diagnostico/pprof.go` y `pprof_test.go` | servidor de pprof **aparte**, encendido solo con `PPROF_DIRECCION` |
| `cmd/api/main.go` | arranca ese servidor si la variable existe (7 líneas) |
| `compose.yaml`, `.env.example` | variable `PPROF_DIRECCION`, puerto `127.0.0.1:6060` y montaje de la migración 3 |
| `internal/repository/tarea_repo.go` | **refactor sin cambio de comportamiento**: el armado del SQL del listado sale de `Listar` a `construirConsultasListado` para poder medirlo con un benchmark |
| `internal/{repository,httpapi,service}/bench_test.go` | benchmarks de Go |
| `carga/escenario.js` | el escenario de k6, comentado línea por línea |
| `carga/correr_serie.sh`, `carga/tabla_tipos.sh` | corren 5 veces y resumen por tipo de petición |
| `carga/semilla_carga.sql` | 20 usuarios y 200 000 tareas |
| `carga/muestreo_pg.sql`, `carga/explain_*.sql`, `carga/costo_escritura.sql` | herramientas de diagnóstico de la base |
| `migraciones/000003_busqueda_trigram.{up,down}.sql` | **el cambio medido** (la optimización) |
| `carga/resultados/` | salidas crudas de k6 (`.txt` y `.json`), perfiles, planes y benchmarks |

No se tocó nada fuera de `tercer-parcial/api/`, ni `tercer-parcial/cliente/`, ni los otros directorios de trabajo del repo.
Las pruebas congeladas (`PRUEBAS.sha256`) no cambiaron (sección 12). **Los benchmarks y las pruebas nuevas no están en
`PRUEBAS.sha256`**: son archivos nuevos y no se congelaron.

---

## 2. pprof servido aparte y protegido

**Qué es pprof:** el perfilador de Go. Muestrea el programa mientras corre y dice en qué funciones gasta el tiempo (CPU),
la memoria (heap), las goroutines, los bloqueos... Se consulta por HTTP bajo `/debug/pprof/`.

**Por qué NO en el enrutador público (`:8080`)**, explicado en el comentario de `internal/diagnostico/pprof.go`:
1. **Fuga de información:** `/debug/pprof/goroutine?debug=2` imprime la pila de cada goroutine (nombres de funciones, rutas
   de archivos) y `/debug/pprof/cmdline` la línea de comandos. Es un mapa de la aplicación regalado a cualquiera.
2. **Costo:** pedir un perfil de CPU enciende el muestreo 30 s y le cuesta rendimiento a todas las peticiones; repetido en
   bucle es un vector de denegación de servicio.
3. **Bloqueo:** esa petición tarda 30 s en responder y el servidor público tiene `WriteTimeout` de 15 s: se cortaría.
   El servidor aparte tiene su propio `WriteTimeout` de 2 minutos.

**Cómo queda:** un `http.Server` distinto, con un `ServeMux` propio donde se registran **a mano** los cinco manejadores,
que solo existe si `PPROF_DIRECCION` está definida (si no, la función devuelve `nil` y no se abre ningún puerto). Si la
dirección escucha en todas las interfaces (`:6060`) se escribe una advertencia en el log. En Docker se escucha en `:6060`
*dentro* del contenedor y la protección está en `compose.yaml`: el puerto solo se publica en `127.0.0.1` del anfitrión.

**Hallazgo (lo descubrió la prueba, no estaba previsto):** importar `net/http/pprof` registra sus rutas en
`http.DefaultServeMux` desde un `init()`, aunque uno nunca las use. Esta API usa `chi`, no `DefaultServeMux`, así que no se
expone; pero una API que sirviera `DefaultServeMux` quedaría abierta sin saberlo. La prueba revisa el enrutador público real.

Evidencia, apagado y encendido (`carga/resultados/pprof_evidencia.txt`; el `000` de `curl` significa "no hubo conexión"):

```text
$ curl -s -o /dev/null -w "%{http_code}
" --max-time 3 http://127.0.0.1:6060/debug/pprof/
000
# (arriba: pprof APAGADO, sin PPROF_DIRECCION; 000 = no hubo conexion)
$ docker compose logs --no-log-prefix api | grep -c pprof
0
$ PPROF_DIRECCION=:6060 docker compose up -d api
 Container api-api-1 Recreated 
 Container api-api-1 Started 
$ docker compose logs --no-log-prefix api | grep pprof
{"time":"2026-12-12T13:48:21.798390425Z","level":"WARN","msg":"pprof escucha en TODAS las interfaces: cualquiera que llegue a este puerto ve el interior de la API; usa 127.0.0.1 o no publiques el puerto","pprof_direccion":":6060"}
{"time":"2026-12-12T13:48:21.798492383Z","level":"INFO","msg":"pprof escuchando (servidor aparte, no es la API publica)","pprof_direccion":":6060"}
$ curl -s -o /dev/null -w "%{http_code}
" http://127.0.0.1:6060/debug/pprof/
200
# (arriba: puerto privado 6060, pprof ENCENDIDO)
$ curl -s -o /dev/null -w "%{http_code}
" http://127.0.0.1:8080/debug/pprof/
404
$ curl -s -o /dev/null -w "%{http_code}
" "http://127.0.0.1:8080/debug/pprof/profile?seconds=1"
404
# (arriba: el puerto PUBLICO 8080 contesta 404 a pprof)
$ curl -s "http://127.0.0.1:6060/debug/pprof/" | grep -o "href=.[a-z]*?debug=1" | head -8
href='allocs?debug=1
href='block?debug=1
href='cmdline?debug=1
href='goroutine?debug=1
href='heap?debug=1
href='mutex?debug=1
href='profile?debug=1
href='symbol?debug=1
$ docker port api-api-1
6060/tcp -> 127.0.0.1:6060
8080/tcp -> 0.0.0.0:8080
8080/tcp -> [::]:8080
```

Pruebas del paquete (`go test ./internal/diagnostico -v`):

```text
$ go test -count=1 -v ./internal/diagnostico
=== RUN   TestSinVariablePprofNoExiste
--- PASS: TestSinVariablePprofNoExiste (0.00s)
=== RUN   TestConVariablePprofSirveElIndiceYNoCuelgaDeDefaultServeMux
--- PASS: TestConVariablePprofSirveElIndiceYNoCuelgaDeDefaultServeMux (0.00s)
=== RUN   TestDireccionAbierta
--- PASS: TestDireccionAbierta (0.00s)
PASS
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/diagnostico	0.426s
```

Cambios en `main.go`, `compose.yaml` y `.env.example` (diff literal):

```diff
diff --git a/tercer-parcial/api/.env.example b/tercer-parcial/api/.env.example
index 5377272..4809899 100644
--- a/tercer-parcial/api/.env.example
+++ b/tercer-parcial/api/.env.example
@@ -44,3 +44,8 @@ LOGIN_VENTANA=15m
 SALUD_TIMEOUT=2s
 # Costo de bcrypt (4 a 31; cada +1 duplica el tiempo). Por omision 12; menos de 12 da un aviso.
 BCRYPT_COSTO=12
+
+# --- Sesion 23: diagnostico con pprof ---
+# Direccion de un servidor HTTP APARTE con /debug/pprof/. Vacio (por omision) = apagado.
+# Nunca se sirve en el puerto publico de la API. En local usa 127.0.0.1:6060.
+PPROF_DIRECCION=
diff --git a/tercer-parcial/api/cmd/api/main.go b/tercer-parcial/api/cmd/api/main.go
index 8142b50..c95b0fc 100644
--- a/tercer-parcial/api/cmd/api/main.go
+++ b/tercer-parcial/api/cmd/api/main.go
@@ -15,6 +15,7 @@ import (
 	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth"
 	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache"
 	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config"
+	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/diagnostico"
 	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi"
 	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador"
 	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad"
@@ -159,6 +160,20 @@ func ejecutar() error {
 		IdleTimeout:       60 * time.Second,
 	}
 
+	// --- pprof (sesion 23) ---
+	// Servidor APARTE, solo si PPROF_DIRECCION esta definida (ver diagnostico.NuevoServidorPprof
+	// para el por que). Si no se define, esta variable es nil y no pasa nada. Un fallo de
+	// pprof se registra pero NO tumba la API: es una herramienta de diagnostico, no el servicio.
+	if srvPprof := diagnostico.NuevoServidorPprofDeEntorno(logger); srvPprof != nil {
+		go func() {
+			slog.Info("pprof escuchando (servidor aparte, no es la API publica)", "pprof_direccion", srvPprof.Addr)
+			if err := srvPprof.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
+				slog.Error("pprof no pudo arrancar", "error", err)
+			}
+		}()
+		defer srvPprof.Close()
+	}
+
 	errSrv := make(chan error, 1)
 	go func() {
 		slog.Info("servidor HTTP escuchando", "puerto", cfg.Puerto)
diff --git a/tercer-parcial/api/compose.yaml b/tercer-parcial/api/compose.yaml
index bc0eb64..0e52c6f 100644
--- a/tercer-parcial/api/compose.yaml
+++ b/tercer-parcial/api/compose.yaml
@@ -12,6 +12,8 @@ services:
       - ./migraciones/000001_tareas.up.sql:/docker-entrypoint-initdb.d/01_tareas.sql:ro
       - ./migraciones/000002_usuarios.up.sql:/docker-entrypoint-initdb.d/02_usuarios.sql:ro
       - ./migraciones/semilla.sql:/docker-entrypoint-initdb.d/03_semilla.sql:ro
+      # Sesion 23: indices de trigramas para la busqueda de texto (ver el archivo).
+      - ./migraciones/000003_busqueda_trigram.up.sql:/docker-entrypoint-initdb.d/04_busqueda_trigram.sql:ro
       - pgdata:/var/lib/postgresql/data
     healthcheck:
       test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U tareas -d tareas"]
@@ -68,6 +70,12 @@ services:
       LOGIN_VENTANA: ${LOGIN_VENTANA:-15m}
       SALUD_TIMEOUT: 2s
       BCRYPT_COSTO: ${BCRYPT_COSTO:-12}
+      # --- Sesion 23: pprof ---
+      # Vacio = pprof APAGADO (ni se abre el puerto). Para encenderlo en clase:
+      #   PPROF_DIRECCION=:6060 docker compose up -d api
+      # Dentro del contenedor hay que escuchar en todas las interfaces (":6060") para que
+      # el puerto publicado llegue; la proteccion esta en "ports": solo 127.0.0.1 del anfitrion.
+      PPROF_DIRECCION: ${PPROF_DIRECCION:-}
     # "Vivo" (no "listo"): el healthcheck usa /salud/vivo para que una base lenta no
     # marque la API como no saludable. wget viene en la imagen alpine (no hay curl).
     healthcheck:
@@ -81,6 +89,8 @@ services:
     # anfitrion); para escalar se usa el archivo compose.escalado.yaml.
     ports:
       - "8080:8080"
+      # pprof SOLO en el loopback del anfitrion: nadie de la red lo alcanza.
+      - "127.0.0.1:6060:6060"
 
   # Cliente web opcional: levantar con "docker compose --profile cliente up"
   cliente:
```

---

## 3. Volumen realista de datos

La semilla del laboratorio tiene **27 tareas**. Con tan pocas filas Postgres lee la tabla entera en microsegundos y
**ninguna consulta se ve lenta**, haya índice o no: medir contra ese volumen daría un "todo bien" falso. Por eso, antes de
medir nada, se cargó `carga/semilla_carga.sql`: **20 usuarios** (`carga01@carga.ung.mx` ... `carga20@carga.ung.mx`,
contraseña `demo1234`, el mismo hash bcrypt de `demo@ung.mx`) y **200 000 tareas repartidas en partes iguales: 10 000 por
usuario**, con 40 % completadas, vencimientos de -60 a +59 días, títulos con acentos y eñes, y fechas de creación en el
último año. Es determinista (sin `random()`).

> **Por qué `count(*)` dice 200 029 y no 200 000.** Las 200 000 son las de la semilla de carga. Las 29 restantes son las que
> ya vivían en el laboratorio: **25** de `demo@ung.mx` y **2** de `otro@ung.mx` (la semilla del paso 3, la que verifica el
> aislamiento) y **2** de un usuario `humo-*` que dejó una corrida de la prueba de humo. No estorban a la medición: la carga
> solo entra con las 20 cuentas `carga*`, que tienen 10 000 cada una. Se dice aquí porque **un número que no cuadra con el
> esperado se explica, no se redondea**.

```text
$ docker exec api-db-1 psql -U tareas -d tareas -c "..."
 tareas | usuarios_con_tareas 
--------+---------------------
 200029 |                  23
(1 row)

 usuarios_de_carga | min_tareas | max_tareas 
-------------------+------------+------------
                20 |      10000 |      10000
(1 row)

 tabla 
-------
 39 MB
(1 row)
```

---

## 4. El escenario de k6 y la metodología

`carga/escenario.js` (comentado línea por línea) hace esto: **`setup()` inicia sesión una vez con cada una de las 20
cuentas** (el login usa bcrypt costo 12, ~300 ms de CPU a propósito: iniciar sesión en cada iteración mediría bcrypt, no la
API de tareas, y un cliente real tampoco lo hace en cada clic). Cada usuario virtual (VU) usa siempre la misma cuenta
(`__VU % 20`) y repite el uso típico del cliente web, con 200-500 ms de "tiempo de pensar" entre pasos:

1. listar sin filtros (`limite=20`); 2. listar filtrando `estado=pendiente` con un `orden` al azar y una `pagina` entre 1 y 50;
3. buscar por texto sin acentos (`q=presentacion`, `informe`, ...); 4. ver el detalle de una tarea; 5. marcarla completada
(`PATCH`, que además invalida el resumen en Redis); 6. pedir el resumen.

**Umbrales declarados** (`thresholds`): `p(95)<500` y `p(99)<1000` sobre la duración, `rate<0.01` de respuestas malas y
`rate>0.99` de comprobaciones correctas, todos limitados a la fase de medición. **Etapas:** una fase de **calentamiento**
(10 VU, 20 s, etiqueta `fase=calentamiento`) que **se descarta**, y la de **medición** (`fase=medicion`): subida de 0 a
400 VU en 20 s, **meseta de 90 s** y bajada de 10 s (**120 s en total**).

**Metodología de cada serie** (`carga/correr_serie.sh`), idéntica antes y después:

- **5 corridas** seguidas por serie, cada una de ~2.5 min (calentamiento + medición), **400 VU** en la meseta.
- Entre corridas: se restaura el campo `completada` de todas las tareas a su valor inicial (el escenario marca tareas
  completadas y, sin restaurar, cada corrida partiría de datos distintos), `VACUUM ANALYZE` y 10 s de pausa.
- Las cifras (p50, p90, p95, p99) son las de la fase `medicion`, que incluye la subida y la bajada. **Peticiones por segundo =
  (peticiones de la fase de medición) / 120 s.** Tasa de error = `respuestas_malas` (respuesta distinta de la esperada; la
  de k6 `http_req_failed` coincidió: 0 de 56 678 y 0 de 85 718 en las primeras corridas).
- **El modelo de carga es "cerrado"**: hay un número fijo de usuarios (400) y cada uno espera la respuesta antes de seguir.
  Cuando el sistema se satura, el resultado es una **cola**, y la latencia mide esa cola. Se explica en la sección 10.
- Comando (el contenedor de k6 llega a la API del anfitrión con `host.docker.internal`):

```bash
./carga/correr_serie.sh antes 5      # VUS=400 y MESETA=90s por omisión
# por debajo, cada corrida es:
docker run --rm -i -v "$PWD/carga:/carga" -e BASE_URL=http://host.docker.internal:8080 -e VUS -e MESETA \
  grafana/k6 run --quiet --no-color --summary-export=/carga/resultados/antes_1.json /carga/escenario.js
```

---

## 5. Medición inicial (código del paso 4, sin índices de trigramas)

Cinco corridas de 120 s de medición (más 25 s de calentamiento descartado cada una), 400 VU, en milisegundos. Salida
literal de `correr_serie.sh` (columnas: serie, corrida, p50, p90, p95, p99, peticiones, req/s, % de respuestas malas):

```text
NOTICE:  relation "tareas_estado_inicial" already exists, skipping
antes	1	404.89	829.63	896.4	978.32	56076	467.3	0
antes	2	399.21	832.23	877.6	945.2	55884	465.7	0
antes	3	399.3	857.05	943.48	1038.76	55284	460.7	0
antes	4	417.01	863.22	926.49	1015.88	54636	455.3	0
antes	5	415.07	849.58	898.64	972.3	54990	458.3	0
FIN
```

Las mismas cinco corridas, en tabla, con media y rango:

| Corrida | p50 (ms) | p90 (ms) | p95 (ms) | p99 (ms) | Peticiones (120 s) | req/s | Respuestas malas |
|---|---|---|---|---|---|---|---|
| 1 | 404.9 | 829.6 | 896.4 | 978.3 | 56076 | 467.3 | 0 % |
| 2 | 399.2 | 832.2 | 877.6 | 945.2 | 55884 | 465.7 | 0 % |
| 3 | 399.3 | 857.0 | 943.5 | 1038.8 | 55284 | 460.7 | 0 % |
| 4 | 417.0 | 863.2 | 926.5 | 1015.9 | 54636 | 455.3 | 0 % |
| 5 | 415.1 | 849.6 | 898.6 | 972.3 | 54990 | 458.3 | 0 % |
| **media** | **407.1** | **846.3** | **908.5** | **990.1** | **55374** | **461.5** | **0 %** |
| **mín - máx** | 399.2 - 417.0 | 829.6 - 863.2 | 877.6 - 943.5 | 945.2 - 1038.8 | 54636 - 56076 | 455.3 - 467.3 | - |

Umbrales: **`p(95)<500` FALLÓ** en las 5 corridas (p95 878-943 ms); `p(99)<1000` pasó en 3 de 5 (falló en las corridas 3 y 4:
1 039 y 1 016 ms); errores y `checks` en regla. (La línea `http_reqs{fase:medicion} ... 378.65/s` de k6 divide entre la
duración de **toda** la prueba, incluidos setup y calentamiento; por eso aquí los req/s se calculan entre 120 s.) Salida de k6 de la corrida 1 (`carga/resultados/antes_1.txt`), recortada a umbrales y a las
métricas HTTP:

```text

  █ THRESHOLDS 

    checks{fase:medicion}
    ✓ 'rate>0.99' rate=100.00%

    http_req_duration{fase:medicion,tipo:buscar}
    ✓ 'p(95)<10000' p(95)=967.63ms

    http_req_duration{fase:medicion,tipo:completar}
    ✓ 'p(95)<10000' p(95)=880.93ms

    http_req_duration{fase:medicion,tipo:detalle}
    ✓ 'p(95)<10000' p(95)=566.56ms

    http_req_duration{fase:medicion,tipo:filtrar}
    ✓ 'p(95)<10000' p(95)=925.22ms

    http_req_duration{fase:medicion,tipo:listar}
    ✓ 'p(95)<10000' p(95)=811.39ms

    http_req_duration{fase:medicion,tipo:resumen}
    ✓ 'p(95)<10000' p(95)=585.42ms

    http_req_duration{fase:medicion}
    ✗ 'p(95)<500' p(95)=896.4ms
    ✓ 'p(99)<1000' p(99)=978.31ms

    http_reqs{fase:medicion}
    ✓ 'count>0' count=56076

    respuestas_malas{fase:medicion}
    ✓ 'rate<0.01' rate=0.00%

    checks_total.......: 56658   382.583995/s
    checks_succeeded...: 100.00% 56658 out of 56658
    checks_failed......: 0.00%   0 out of 56658

    ✓ listar sin filtros -> 200
    ✓ listar filtrado -> 200
    ✓ buscar por texto -> 200
    ✓ detalle -> 200
    ✓ marcar completada -> 200
    ✓ resumen -> 200

    respuestas_malas.....................: 0.00%  0 out of 56658
      { fase:medicion }..................: 0.00%  0 out of 56076

    http_req_duration....................: avg=406.06ms min=490.79µs med=398.65ms p(90)=828.61ms p(95)=895.68ms p(99)=978.08ms max=1.11s   
      { fase:medicion,tipo:buscar }......: avg=628.73ms min=81.96ms  med=729.04ms p(90)=932.9ms  p(95)=967.63ms p(99)=1.01s    max=1.11s   
      { fase:medicion,tipo:completar }...: avg=417.31ms min=822.25µs med=418.99ms p(90)=812.38ms p(95)=880.93ms p(99)=959.14ms max=1.02s   
      { fase:medicion,tipo:detalle }.....: avg=238.7ms  min=490.79µs med=215.04ms p(90)=506.76ms p(95)=566.56ms p(99)=652.39ms max=769.22ms
      { fase:medicion,tipo:filtrar }.....: avg=619.04ms min=2.15ms   med=708.72ms p(90)=890.3ms  p(95)=925.22ms p(99)=983.01ms max=1.03s   
      { fase:medicion,tipo:listar }......: avg=373.45ms min=1.34ms   med=378.62ms p(90)=731.97ms p(95)=811.39ms p(99)=937.41ms max=1.01s   
      { fase:medicion,tipo:resumen }.....: avg=184.02ms min=501.45µs med=55.1ms   p(90)=519.75ms p(95)=585.42ms p(99)=676.63ms max=785.84ms
      { fase:medicion }..................: avg=410.21ms min=490.79µs med=404.88ms p(90)=829.62ms p(95)=896.4ms  p(99)=978.31ms max=1.11s   
    http_req_failed......................: 0.00%  0 out of 56678
    http_reqs............................: 56678  382.719045/s
      { fase:medicion }..................: 56076  378.654031/s
```

**Latencia por tipo de petición** (p50/p95 en ms, corridas 1..5; `carga/tabla_tipos.sh antes`):

```text
tipo	p50/p95 (ms) en las corridas 1..5
listar	378.6/811.4	376/797.9	370.3/822	391.6/830.1	391.7/814.5
filtrar	708.7/925.2	736.4/904.3	725/987.5	756/960.5	758.1/931.9
buscar	729/967.6	748.3/933.8	741.8/1025.3	778.4/995.8	769.2/963.5
detalle	215/566.6	208.1/574.3	204.6/600.9	220.6/597.6	223.6/583.9
completar	419/880.9	408.2/855.7	419.4/915	418.9/896.9	415.1/871.1
resumen	55.1/585.4	70.3/595	76.8/611.6	79.6/620.3	76.4/600.7
```

Todas las peticiones son lentas, **incluso el detalle por clave primaria** (p50 ~210 ms, que en una base ociosa tarda menos
de 1 ms): señal de que **no es "esa consulta" la lenta, sino que algo compartido está saturado** y todas hacen cola.

---

## 6. El perfil de CPU bajo carga

Se tomó **mientras k6 corría** (corrida aparte de la serie, para que el muestreo no contamine las 5 cifras): 62 s después
de arrancar k6 (ya en la meseta de 400 VU) se pidió `curl "http://127.0.0.1:6060/debug/pprof/profile?seconds=30"`.

**Primero, dónde está el CPU** (`docker stats` en el mismo momento, y conexiones de Postgres):

```text
silly_curran 27.61% 167.7MiB / 7.75GiB
api-api-1 30.39% 69.99MiB / 7.75GiB
api-db-1 826.81% 133.7MiB / 7.75GiB
api-redis-1 1.29% 10.02MiB / 7.75GiB
backend-control-plane 11.21% 1.227GiB / 7.75GiB
```

(`silly_curran` es el contenedor de k6.) **La base está al 827 % de CPU (8 núcleos y pico de los 10) y la API al 30 %.**
Además `pg_stat_activity` mostró **11 conexiones, las 11 activas** (las 10 del pool de la API —`pgxpool` usa por omisión
`max(4, núcleos)`— más la de la consulta que mira): el pool está agotado y las peticiones esperan turno.

**`go tool pprof -top`**, salida literal (`carga/resultados/perfil/top_cpu.txt`):

```text
File: api
Build ID: e281c4be3a212488ae5c5e9b8b6caa33fcf59805
Type: cpu
Time: 2026-12-12 05:52:22 MST
Duration: 30s, Total samples = 6.89s (22.97%)
Showing nodes accounting for 3.68s, 53.41% of 6.89s total
Dropped 464 nodes (cum <= 0.03s)
Showing top 25 nodes out of 299
      flat  flat%   sum%        cum   cum%
     1.85s 26.85% 26.85%      1.85s 26.85%  internal/runtime/syscall/linux.Syscall6
     0.62s  9.00% 35.85%      0.62s  9.00%  runtime.futex
     0.13s  1.89% 37.74%      0.13s  1.89%  runtime.nextFreeFast (inline)
     0.11s  1.60% 39.33%      0.11s  1.60%  runtime.nanotime (inline)
     0.09s  1.31% 40.64%      0.09s  1.31%  runtime.write1
     0.08s  1.16% 41.80%      0.08s  1.16%  internal/bytealg.IndexByteString
     0.07s  1.02% 42.82%      0.31s  4.50%  runtime.mallocgcSmallScanNoHeader
     0.06s  0.87% 43.69%      0.06s  0.87%  encoding/json.appendString[go.shape.string]
     0.05s  0.73% 44.41%      0.09s  1.31%  encoding/json.appendCompact
     0.05s  0.73% 45.14%      0.05s  0.73%  log/slog.Value.Kind
     0.05s  0.73% 45.86%      0.05s  0.73%  runtime.memclrNoHeapPointers
     0.05s  0.73% 46.59%      0.05s  0.73%  runtime.readvarint (inline)
     0.05s  0.73% 47.31%      0.13s  1.89%  runtime.stealWork
     0.04s  0.58% 47.90%      0.30s  4.35%  encoding/json.structEncoder.encode
     0.04s  0.58% 48.48%      0.05s  0.73%  runtime.findfunc
     0.04s  0.58% 49.06%      0.46s  6.68%  runtime.mallocgc
     0.04s  0.58% 49.64%      0.07s  1.02%  runtime.tryDeferToSpanScan
     0.04s  0.58% 50.22%      0.04s  0.58%  time.appendInt
     0.04s  0.58% 50.80%      0.07s  1.02%  time.now
     0.03s  0.44% 51.23%      0.05s  0.73%  crypto/internal/fips140/hmac.New[go.shape.interface { BlockSize int; Reset; Size int; Sum []uint8; Write  }]
     0.03s  0.44% 51.67%      0.04s  0.58%  runtime.casgstatus
     0.03s  0.44% 52.10%      0.04s  0.58%  runtime.lock2
     0.03s  0.44% 52.54%      0.05s  0.73%  runtime.mapaccess2_faststr
     0.03s  0.44% 52.98%      0.15s  2.18%  runtime.pcvalue
     0.03s  0.44% 53.41%      0.04s  0.58%  runtime.scanblock
```

Y ordenado por `cum` (`-top -cum`, `top_cpu_cum.txt`), solo las filas de la aplicación y su camino:

```text
Showing nodes accounting for 1.92s, 27.87% of 6.89s total
Dropped 464 nodes (cum <= 0.03s)
Showing top 30 nodes out of 299
      flat  flat%   sum%        cum   cum%
         0     0%     0%      5.31s 77.07%  net/http.(*conn).serve
         0     0%     0%      3.91s 56.75%  github.com/go-chi/chi/v5.(*Mux).ServeHTTP
         0     0%     0%      3.91s 56.75%  net/http.serverHandler.ServeHTTP
         0     0%     0%      3.88s 56.31%  github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi.middlewareRequestID.func1
     0.01s  0.15%  0.15%      3.88s 56.31%  net/http.HandlerFunc.ServeHTTP
         0     0%  0.15%      3.79s 55.01%  github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi.NuevoEnrutador.middlewareObservabilidad.func5.1
     0.01s  0.15%  0.29%      3.22s 46.73%  github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi.NuevoEnrutador.middlewareRecuperar.func6.1
     0.01s  0.15%  0.58%      3.14s 45.57%  github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi.NuevoEnrutador.middlewareAutenticacion.func10.1
     1.85s 26.85% 27.43%      1.85s 26.85%  internal/runtime/syscall/linux.Syscall6
         0     0% 27.58%      1.61s 23.37%  syscall.RawSyscall6
         0     0% 27.58%      1.57s 22.79%  github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi.(*tareasHandler).listar
         0     0% 27.58%      1.26s 18.29%  net.(*conn).Write
     0.01s  0.15% 27.87%      1.10s 15.97%  github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository.(*TareaRepoPG).Listar
         0     0% 27.87%      1.10s 15.97%  github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service.(*TareaService).Listar
         0     0% 27.87%      0.99s 14.37%  github.com/jackc/pgx/v5.(*Conn).Query
         0     0% 27.87%      0.89s 12.92%  github.com/jackc/pgx/v5/pgconn.(*PgConn).ExecStatement
```

**`flat` vs. `cum`**, con estos números:

- **`flat`** = lo que gasta *la propia función*, sin contar a quienes llama. `internal/runtime/syscall/linux.Syscall6` tiene
  `flat` 1.85 s (26.85 %): es la llamada al sistema operativo para leer/escribir en un socket. Ella misma no llama a nada.
- **`cum`** (acumulado) = lo que gasta la función **más todo lo que ella llama**. `tareasHandler.listar` tiene `flat` 0 s
  pero `cum` 1.57 s (22.79 %): casi no hace trabajo propio, pero lo que llama (consultar a Postgres) sí cuesta.
  `net/http.(*conn).serve` tiene `cum` 77 % porque es la raíz de casi todo.
- Regla práctica: ordenar por `flat` para encontrar **dónde se gasta** el tiempo; ordenar por `cum` para encontrar **qué
  camino** lo provoca. Un `flat` grande en `Syscall6` significa "esperando a la red", no "calculando".

**La función dominante:** por `flat`, `Syscall6` (26.85 % / 26.85 %), y quienes la llaman (`-peek`) son sobre todo
`syscall.RawSyscall6` (1.61 s, escribir/leer sockets) y `EpollWait` (0.24 s). Por `cum` dentro de la aplicación, la
dominante es `tareasHandler.listar` (22.79 %) y dentro de ella `TareaRepoPG.Listar` (15.97 %). Su `-list`
(`carga/resultados/perfil/list_listar.txt`; el código se tomó de `HEAD` porque la imagen se compiló antes del refactor):

```text
Total: 6.89s
ROUTINE ======================== github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository.(*TareaRepoPG).Listar in internal/repository/tarea_repo.go
      10ms      1.10s (flat, cum) 15.97% of Total
         .       10ms    107:		args = append(args, "%"+escaparLike(qNorm)+"%")
         .       10ms    109:		condiciones = append(condiciones, fmt.Sprintf(
      10ms      460ms    123:	if err := r.pool.QueryRow(ctx, consultaTotal, args...).Scan(&total); err != nil {
         .       10ms    128:	consultaListado := fmt.Sprintf(
         .       10ms    131:		clausulaOrden(f.Orden),
         .      380ms    136:	filas, err := r.pool.Query(ctx, consultaListado, argsListado...)
         .       50ms    143:	for filas.Next() {
         .      160ms    144:		tarea, err := escanearTarea(filas)
         .       10ms    148:		datos = append(datos, tarea)
```

Las líneas calientes son `QueryRow(... COUNT ...)` (460 ms) y `Query(... listado ...)` (380 ms): **tiempo de espera a la
base**, no de cálculo (`escanearTarea` cuesta 160 ms; armar el SQL, ~20 ms).

**Conclusión del perfil, y es la lección más importante de la sesión:** el muestreo suma **6.89 s de CPU en 30 s** (23 % de
un solo núcleo, contra 10 disponibles). **El proceso Go está casi ocioso**; el perfil de CPU de Go **no puede** mostrar el
cuello de botella porque este está en *otro proceso* (Postgres) y en la espera por el pool. pprof dice "en Go no hay nada
que arreglar aquí"; hay que mirar la base.

---

## 7. Buscar el cuello de botella en la base

**Volumen:** 200 000 tareas (sección 3), 10 000 por usuario. **`EXPLAIN ANALYZE` de las consultas que arma el repositorio**
para el usuario 14 (una de las 20 cuentas de carga), con literales en lugar de `$n` para poder leer el plan. Los índices de
trigramas se quitaron **dentro de una transacción que se revierte** para ver el plan "de antes" sobre la misma base.

Resumen de tiempos de ejecución (una ejecución cada una; el detalle y las 5 repeticiones de la búsqueda están abajo):

| Consulta (usuario 14, 10 000 tareas) | Antes (ms) | Después (ms) |
|---|---|---|
| A. COUNT sin filtros (usuario 14) | 3.321 | 3.074 |
| B. COUNT con estado=pendiente | 2.130 | 1.661 |
| C. LISTADO sin filtros, orden -creada, pagina 1 | 0.085 | 0.070 |
| D. LISTADO pendiente, orden -prioridad, pagina 30 | 3.305 | 3.181 |
| E. LISTADO orden titulo | 12.110 | 11.226 |
| F. BUSQUEDA sin acentos (q=presentacion) listado | 79.653 | 1.401 |
| G. RESUMEN | 2.320 | 2.230 |

Salida literal completa de las siete consultas, **antes** del cambio (`carga/resultados/explain_general_antes.txt`):

```text
BEGIN
DROP INDEX
DROP INDEX
Timing is off.
=== A. COUNT sin filtros (usuario 14) ===
                                                                    QUERY PLAN                                                                    
--------------------------------------------------------------------------------------------------------------------------------------------------
 Aggregate  (cost=5405.93..5405.94 rows=1 width=8) (actual time=3.255..3.256 rows=1 loops=1)
   Buffers: shared hit=954
   ->  Bitmap Heap Scan on tareas  (cost=233.93..5380.93 rows=10001 width=0) (actual time=0.529..2.783 rows=10000 loops=1)
         Recheck Cond: (usuario_id = 14)
         Heap Blocks: exact=910
         Buffers: shared hit=954
         ->  Bitmap Index Scan on idx_tareas_usuario_creada  (cost=0.00..231.43 rows=10001 width=0) (actual time=0.452..0.452 rows=10000 loops=1)
               Index Cond: (usuario_id = 14)
               Buffers: shared hit=44
 Planning:
   Buffers: shared hit=160
 Planning Time: 0.599 ms
 Execution Time: 3.321 ms
(13 rows)

=== B. COUNT con estado=pendiente ===
                                                                    QUERY PLAN                                                                    
--------------------------------------------------------------------------------------------------------------------------------------------------
 Aggregate  (cost=5394.12..5394.13 rows=1 width=8) (actual time=2.108..2.109 rows=1 loops=1)
   Buffers: shared hit=951
   ->  Bitmap Heap Scan on tareas  (cost=232.85..5379.85 rows=5706 width=0) (actual time=0.397..1.890 rows=5754 loops=1)
         Recheck Cond: (usuario_id = 14)
         Filter: (NOT completada)
         Rows Removed by Filter: 4246
         Heap Blocks: exact=910
         Buffers: shared hit=951
         ->  Bitmap Index Scan on idx_tareas_usuario_creada  (cost=0.00..231.43 rows=10001 width=0) (actual time=0.328..0.328 rows=10000 loops=1)
               Index Cond: (usuario_id = 14)
               Buffers: shared hit=41
 Planning:
   Buffers: shared hit=9
 Planning Time: 0.104 ms
 Execution Time: 2.130 ms
(15 rows)

=== C. LISTADO sin filtros, orden -creada, pagina 1 ===
                                                                       QUERY PLAN                                                                        
---------------------------------------------------------------------------------------------------------------------------------------------------------
 Limit  (cost=2.21..25.69 rows=20 width=151) (actual time=0.063..0.066 rows=20 loops=1)
   Buffers: shared hit=26
   ->  Incremental Sort  (cost=2.21..11746.93 rows=10001 width=151) (actual time=0.062..0.063 rows=20 loops=1)
         Sort Key: creada DESC, id DESC
         Presorted Key: creada
         Full-sort Groups: 1  Sort Method: quicksort  Average Memory: 30kB  Peak Memory: 30kB
         Buffers: shared hit=26
         ->  Index Scan using idx_tareas_usuario_creada on tareas  (cost=0.42..11422.01 rows=10001 width=151) (actual time=0.006..0.015 rows=21 loops=1)
               Index Cond: (usuario_id = 14)
               Buffers: shared hit=17
 Planning:
   Buffers: shared hit=70
 Planning Time: 0.233 ms
 Execution Time: 0.085 ms
(14 rows)

=== D. LISTADO pendiente, orden -prioridad, pagina 30 ===
                                                                       QUERY PLAN                                                                       
--------------------------------------------------------------------------------------------------------------------------------------------------------
 Limit  (cost=5701.66..5701.71 rows=20 width=155) (actual time=3.238..3.240 rows=20 loops=1)
   Buffers: shared hit=954
   ->  Sort  (cost=5700.21..5714.48 rows=5706 width=155) (actual time=3.193..3.222 rows=600 loops=1)
         Sort Key: (CASE prioridad WHEN 'alta'::text THEN 3 WHEN 'media'::text THEN 2 ELSE 1 END) DESC, id
         Sort Method: top-N heapsort  Memory: 305kB
         Buffers: shared hit=954
         ->  Bitmap Heap Scan on tareas  (cost=232.85..5408.38 rows=5706 width=155) (actual time=0.342..1.774 rows=5754 loops=1)
               Recheck Cond: (usuario_id = 14)
               Filter: (NOT completada)
               Rows Removed by Filter: 4246
               Heap Blocks: exact=910
               Buffers: shared hit=951
               ->  Bitmap Index Scan on idx_tareas_usuario_creada  (cost=0.00..231.43 rows=10001 width=0) (actual time=0.278..0.278 rows=10000 loops=1)
                     Index Cond: (usuario_id = 14)
                     Buffers: shared hit=41
 Planning:
   Buffers: shared hit=14
 Planning Time: 0.054 ms
 Execution Time: 3.305 ms
(19 rows)

=== E. LISTADO orden titulo ===
                                                                    QUERY PLAN                                                                    
--------------------------------------------------------------------------------------------------------------------------------------------------
 Limit  (cost=2552.73..2640.55 rows=20 width=151) (actual time=12.084..12.086 rows=20 loops=1)
   Buffers: shared hit=20748
   ->  Incremental Sort  (cost=6.08..25059.88 rows=5706 width=151) (actual time=1.343..12.068 rows=600 loops=1)
         Sort Key: titulo, id
         Presorted Key: titulo
         Full-sort Groups: 19  Sort Method: quicksort  Average Memory: 37kB  Peak Memory: 37kB
         Buffers: shared hit=20748
         ->  Index Scan using idx_tareas_titulo on tareas  (cost=0.42..24848.85 rows=5706 width=151) (actual time=0.080..11.874 rows=601 loops=1)
               Filter: ((NOT completada) AND (usuario_id = 14))
               Rows Removed by Filter: 19832
               Buffers: shared hit=20745
 Planning:
   Buffers: shared hit=5
 Planning Time: 0.045 ms
 Execution Time: 12.110 ms
(15 rows)

=== F. BUSQUEDA sin acentos (q=presentacion) listado ===
                                                                                                                                    QUERY PLAN                                                                                                                                     
-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
 Limit  (cost=5528.45..5528.46 rows=2 width=47) (actual time=79.608..79.611 rows=20 loops=1)
   Buffers: shared hit=951
   ->  Sort  (cost=5528.45..5528.46 rows=2 width=47) (actual time=79.607..79.609 rows=20 loops=1)
         Sort Key: creada DESC, id DESC
         Sort Method: top-N heapsort  Memory: 27kB
         Buffers: shared hit=951
         ->  Bitmap Heap Scan on tareas  (cost=231.43..5528.44 rows=2 width=47) (actual time=0.381..79.501 rows=1000 loops=1)
               Recheck Cond: (usuario_id = 14)
               Filter: ((translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç'::text, 'aaaaaeeeeiiiiooooouuuunc'::text) ~~ '%presentacion%'::text) OR (translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç'::text, 'aaaaaeeeeiiiiooooouuuunc'::text) ~~ '%presentacion%'::text))
               Rows Removed by Filter: 9000
               Heap Blocks: exact=910
               Buffers: shared hit=951
               ->  Bitmap Index Scan on idx_tareas_usuario_creada  (cost=0.00..231.43 rows=10001 width=0) (actual time=0.288..0.288 rows=10000 loops=1)
                     Index Cond: (usuario_id = 14)
                     Buffers: shared hit=41
 Planning Time: 0.068 ms
 Execution Time: 79.653 ms
(17 rows)

=== G. RESUMEN ===
                                                                    QUERY PLAN                                                                    
--------------------------------------------------------------------------------------------------------------------------------------------------
 Aggregate  (cost=5530.94..5530.95 rows=1 width=32) (actual time=2.288..2.289 rows=1 loops=1)
   Buffers: shared hit=951
   ->  Bitmap Heap Scan on tareas  (cost=233.93..5380.93 rows=10001 width=5) (actual time=0.356..1.440 rows=10000 loops=1)
         Recheck Cond: (usuario_id = 14)
         Heap Blocks: exact=910
         Buffers: shared hit=951
         ->  Bitmap Index Scan on idx_tareas_usuario_creada  (cost=0.00..231.43 rows=10001 width=0) (actual time=0.292..0.292 rows=10000 loops=1)
               Index Cond: (usuario_id = 14)
               Buffers: shared hit=41
 Planning Time: 0.054 ms
 Execution Time: 2.320 ms
(11 rows)

ROLLBACK
```

Qué dice cada una:

- **A/C** (sin filtros): el índice `idx_tareas_usuario_creada (usuario_id, creada DESC)` ya sirve para el filtro por usuario
  combinado con el orden: el listado tarda ~0.1 ms leyendo 20 filas. **El índice que el enunciado sugería que podía faltar,
  no falta.**
- **B/D** (`estado=pendiente`): usan ese índice y filtran `completada` en el montón (`Bitmap Heap Scan`): 2-3 ms.
- **E** (`orden=titulo`): **sí es una carencia real**: Postgres recorre el índice global `idx_tareas_titulo` y descarta 19 832
  filas de otros usuarios (20 745 búferes leídos, 12 ms). Un índice `(usuario_id, titulo)` lo arreglaría. Pero aparece en
  1 de cada 30 peticiones del escenario; no es lo que domina.
- **F** (búsqueda con texto; con literales el planificador elige `Bitmap Heap Scan` + `Sort`): **~80 ms**, de 6 a 1 000 veces más que todo lo demás: evalúa `translate(lower(titulo), ...)` y
  `translate(lower(descripcion), ...)` sobre las 10 000 filas del usuario, porque un `LIKE '%texto%'` con comodín al
  principio no puede usar un índice normal.
- **El detalle importante:** el repositorio ejecuta **dos** consultas por página: el listado y el `COUNT(*)` del total, con el
  *mismo* `WHERE`. El listado con `LIMIT 20` puede detenerse a las 20 filas que cumplen (con `PREPARE`/`EXECUTE`, como las
  manda pgx, las **primeras 5 ejecuciones** usan un plan "a medida" que tarda ~80 ms y **desde la sexta** Postgres cambia al plan
  genérico, que usa `Index Scan` + `Incremental Sort` y tarda 1.5 ms); **el `COUNT` no puede detenerse**: tiene
  que evaluar las 10 000 filas. Mismo `WHERE`, costos distintos:

```text
--- COUNT, 7 ejecuciones ---
 Execution Time: 82.070 ms
 Execution Time: 78.834 ms
 Execution Time: 78.684 ms
 Execution Time: 78.548 ms
 Execution Time: 78.149 ms
 Execution Time: 78.259 ms
 Execution Time: 78.899 ms
--- LISTADO, 7 ejecuciones ---
 Execution Time: 80.716 ms
 Execution Time: 83.934 ms
 Execution Time: 80.127 ms
 Execution Time: 79.503 ms
 Execution Time: 80.775 ms
 Execution Time: 1.518 ms
 Execution Time: 1.416 ms
```

**¿Cuál consulta domina el tiempo de la base *bajo carga*?** No se adivina: se **muestreó `pg_stat_activity`** 150 veces
(cada 0.1 s, `carga/muestreo_pg.sql`) mientras corría la carga de 400 VU (corrida diagnóstica aparte). Resultado literal:

```text
CREATE TABLE
DO
                         tipo                          | muestras | porcentaje 
-------------------------------------------------------+----------+------------
 2 COUNT del total (busqueda con texto)                |     1201 |       85.2
 3 listado (estado/orden/pagina)                       |       76 |        5.4
 1 COUNT del total (sin texto)                         |       69 |        4.9
 4 listado con busqueda de texto                       |       35 |        2.5
 9 otra:                                              +|       14 |        1.0
                 UPDATE tareas                        +|          | 
                 SET titulo = $2,                     +|          | 
                         d                             |          | 
 5 resumen                                             |       11 |        0.8
 9 otra:                                              +|        4 |        0.3
                 SELECT id, titulo, descripcion, prior |          | 
(7 rows)
```

**El 85.2 % del tiempo activo de la base era el `COUNT(*)` de la paginación con búsqueda de texto** (1 201 de 1 410
muestras), aunque esa petición es 1 de cada 6 del escenario. Es la consulta lenta de la tabla de arriba, ejecutada con
cada página de resultados de búsqueda.

---

## 8. La hipótesis (escrita antes del cambio)

Archivo `carga/resultados/hipotesis.txt`, **creado antes de crear los índices** (la fecha está en su primera línea):

```text
Hipotesis escrita ANTES de aplicar el cambio (2026-12-12 05:56:42 MST)

Observaciones previas: (1) docker stats durante la carga: db ~827 % de CPU, api ~30 %.
(2) El perfil de CPU de Go solo suma 6.89 s en 30 s: el cuello no esta en Go.
(3) El muestreo de pg_stat_activity (150 muestras) pone 85.2 % del tiempo activo de la base en
    "COUNT(*) del total, con busqueda de texto" aunque esa consulta sea ~1 de cada 6 peticiones.
(4) EXPLAIN ANALYZE: ese COUNT tarda ~79-91 ms porque evalua translate(lower(titulo)) y, si falla,
    translate(lower(descripcion)) en las 10 000 filas del usuario; el listado equivalente tarda 1.5 ms
    (plan generico con Index Scan que se detiene al juntar 20 filas), pero el COUNT no puede detenerse.

HIPOTESIS: el COUNT de la busqueda sin acentos es el cuello de botella. Un indice GIN de trigramas
(pg_trgm) sobre CADA una de las dos expresiones exactas del WHERE permitira a Postgres combinar
(BitmapOr de titulo/descripcion, BitmapAnd con usuario_id) y evaluar la expresion solo en las ~1 000
filas candidatas en lugar de 10 000.
PREDICCION: ese COUNT baja de ~80 ms a menos de 15 ms; con la base menos saturada, el p95 global de
la prueba (hoy ~900 ms) baja por debajo de los 500 ms del umbral y los req/s suben.
UN SOLO CAMBIO: migracion 000003 (extension + 2 indices). No se toca el codigo Go.
```

Alternativas que se consideraron y **no** se aplicaron, para que el alumno vea que hay más de una salida: quitar el `COUNT`
(cambiaría la respuesta de la API: el cliente usa `total`); un índice `(usuario_id, titulo)` (arregla el caso E, que pesa
poco); subir el pool de conexiones (la base ya está saturada: más conexiones solo empeoran la cola); guardar una columna
ya normalizada (más escritura y un cambio en el esquema y en el código). El criterio fue: **la consulta que más pesa
(85 %) y el cambio más pequeño que no toque el contrato de la API ni el código Go.**

---

## 9. El cambio (un solo cambio aislado, con su diff)

Una migración nueva, `migraciones/000003_busqueda_trigram.up.sql` (**el código Go no cambió** entre la medición inicial y la
final): activa la extensión `pg_trgm` y crea dos índices GIN de trigramas sobre las **mismas expresiones** que usa el
`WHERE`. Un trigrama son 3 letras seguidas; el índice recuerda en qué filas aparece cada uno, y "contiene `presentacion`" se
contesta buscando los trigramas de la palabra. Dos reglas que lo hacen funcionar (están en el comentario del archivo):
la expresión del índice debe ser **idéntica** a la del `WHERE` (si se cambian `letrasAcentuadas`/`letrasSinAcento` en Go
hay que cambiar la migración), y `lower()`/`translate()` son `IMMUTABLE`, por eso se permiten en un índice.

```sql
-- Migracion 3 (sesion 23): indices de trigramas para la busqueda de texto sin acentos.
--
-- EL PROBLEMA (medido en VERIFICACION_S23.md): con "?q=texto", el repositorio filtra con
--     translate(lower(titulo), '<acentos>', '<sin acentos>') LIKE '%texto%'
--  OR translate(lower(descripcion), ...)                       LIKE '%texto%'
-- Un LIKE con comodin AL PRINCIPIO ('%texto%') no puede usar un indice B-tree normal, asi que
-- Postgres evalua la funcion en TODAS las filas del usuario (10 000 en la prueba de carga)
-- dos veces por pagina: una para el COUNT del total y otra para el listado.
--
-- LA CORRECCION: un indice GIN de TRIGRAMAS (extension pg_trgm). Un trigrama son 3 letras
-- seguidas ("pre", "res", "ese"...); el indice recuerda en que filas aparece cada uno, y
-- "contiene 'presentacion'" se contesta buscando los trigramas de la palabra.
--
-- DOS REGLAS QUE HACEN QUE FUNCIONE:
--  1. La expresion del indice debe ser IDENTICA, caracter por caracter, a la del WHERE de
--     internal/repository/tarea_repo.go (constantes letrasAcentuadas / letrasSinAcento). Si alguien
--     cambia una, hay que cambiar la otra; si no, el indice deja de usarse en silencio.
--  2. Es un indice de EXPRESION: lower() y translate() son IMMUTABLE, por eso se permiten.
--
-- COSTO: cada escritura (INSERT/UPDATE de titulo o descripcion) mantiene dos indices mas, y
-- ocupan espacio (ver las tallas en VERIFICACION_S23.md). Es el trato clasico de un indice.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS idx_tareas_titulo_trgm ON tareas USING gin (
    (translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc')) gin_trgm_ops
);
CREATE INDEX IF NOT EXISTS idx_tareas_descripcion_trgm ON tareas USING gin (
    (translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc')) gin_trgm_ops
);
```

Se aplicó a la base viva con `\timing`:

```text
Timing is on.
CREATE EXTENSION
Time: 24.567 ms
CREATE INDEX
Time: 1488.644 ms (00:01.489)
CREATE INDEX
Time: 3187.503 ms (00:03.188)
```

Y se montó en `compose.yaml` como `04_busqueda_trigram.sql` para que un laboratorio nuevo la traiga (se comprobó con
`docker compose down -v` + `up`: la extensión y los dos índices aparecen solos):

```text
 extname 
---------
 plpgsql
 pg_trgm
(2 rows)

                       List of relations
 Schema |            Name             | Type  | Owner  | Table  
--------+-----------------------------+-------+--------+--------
 public | idx_tareas_descripcion_trgm | index | tareas | tareas
 public | idx_tareas_titulo_trgm      | index | tareas | tareas
(2 rows)
```

**Lo que cuesta (no es gratis):** espacio y escritura. Tallas de los índices de `tareas`
(antes: `41 MB | 23 MB`; después: `41 MB | 44 MB`; los dos índices GIN pesan ~21 MB juntos, la mitad de lo que pesa la tabla):

```text
ANALYZE
        indexrelname         | pg_size_pretty 
-----------------------------+----------------
 idx_tareas_titulo_trgm      | 11 MB
 idx_tareas_descripcion_trgm | 10200 kB
 idx_tareas_usuario_creada   | 6184 kB
 tareas_pkey                 | 4928 kB
 idx_tareas_prioridad        | 2648 kB
 idx_tareas_completada       | 2600 kB
 idx_tareas_vence            | 2576 kB
 idx_tareas_titulo           | 2576 kB
 idx_tareas_creada           | 2280 kB
(9 rows)

 tabla | indices 
-------+---------
 41 MB | 44 MB
(1 row)
```

Costo de escribir, medido con `carga/costo_escritura.sql` (cada escenario dentro de una transacción que se revierte; 5
repeticiones; milisegundos):

| Operación | Sin índices de trigramas (5 repeticiones) | Media | Con índices (5 repeticiones) | Media | Factor |
|---|---|---|---|---|---|
| `UPDATE` del título de 5 000 tareas | 104 / 111 / 126 / 128 / 155 | 125 | 486 / 316 / 313 / 328 / 367 | 362 | 2.9 veces |
| `INSERT` de 20 000 tareas | 293 / 289 / 340 / 328 / 311 | 312 | 943 / 682 / 763 / 775 / 739 | 780 | 2.5 veces |

---

## 10. Medición final y comparación honesta

Mismo escenario, mismo script, misma metodología, **sin tocar el código de la API**. Salida literal de
`./carga/correr_serie.sh despues 5` (mismas columnas que en la sección 5):

```text
NOTICE:  relation "tareas_estado_inicial" already exists, skipping
despues	1	18.72	550.02	805.8	985.55	85122	709.4	0
despues	2	20.69	627.48	793.03	1017.68	82548	687.9	0
despues	3	18.78	720.74	872.94	1021.61	80112	667.6	0
despues	4	15.99	670.96	832.62	1048.1	82980	691.5	0
despues	5	21.87	588.03	808.7	1045.01	82332	686.1	0
FIN
```

**Corridas, en tabla** (los mismos datos de arriba, con media y rango):

| Corrida | p50 (ms) | p90 (ms) | p95 (ms) | p99 (ms) | Peticiones (120 s) | req/s | Respuestas malas |
|---|---|---|---|---|---|---|---|
| 1 | 18.7 | 550.0 | 805.8 | 985.5 | 85122 | 709.4 | 0 % |
| 2 | 20.7 | 627.5 | 793.0 | 1017.7 | 82548 | 687.9 | 0 % |
| 3 | 18.8 | 720.7 | 872.9 | 1021.6 | 80112 | 667.6 | 0 % |
| 4 | 16.0 | 671.0 | 832.6 | 1048.1 | 82980 | 691.5 | 0 % |
| 5 | 21.9 | 588.0 | 808.7 | 1045.0 | 82332 | 686.1 | 0 % |
| **media** | **19.2** | **631.4** | **822.6** | **1023.6** | **82619** | **688.5** | **0 %** |
| **mín - máx** | 16.0 - 21.9 | 550.0 - 720.7 | 793.0 - 872.9 | 985.5 - 1048.1 | 80112 - 85122 | 667.6 - 709.4 | - |

**`EXPLAIN ANALYZE` de la consulta culpable, antes y después** (5 ejecuciones de cada una; `explain_busqueda.sql`; usuario
14; milisegundos; el listado es la segunda consulta del par):

| Consulta | Antes (5 ejecuciones, ms) | Media | Después (5 ejecuciones, ms) | Media |
|---|---|---|---|---|
| `COUNT(*)` del total con texto | 80.3 / 81.4 / 80.6 / 79.9 / 80.6 | **80.6** | 9.9 / 9.8 / 10.7 / 10.2 / 9.8 | **10.1** |
| Listado con texto (plan a medida) | 78.3 / 79.2 / 78.5 / 78.7 / 79.4 | 78.8 | 1.6 / 1.5 / 1.5 / 1.5 / 1.5 | 1.5 |

Plan **después** del `COUNT` (`carga/resultados/explain_despues.txt`): ahora hay `BitmapAnd` de `idx_tareas_usuario_creada`
con un `BitmapOr` de los dos índices de trigramas, y solo se revisan 1 000 filas en el montón en lugar de 10 000:

```text
=== COUNT del total (con texto) ===
                                                                                                                                                QUERY PLAN                                              
--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
 Aggregate  (cost=3095.49..3095.50 rows=1 width=8) (actual time=10.079..10.080 rows=1 loops=1)
   Buffers: shared hit=485
   ->  Bitmap Heap Scan on tareas  (cost=569.02..3092.96 rows=1011 width=0) (actual time=7.387..10.034 rows=1000 loops=1)
         Recheck Cond: ((usuario_id = 14) AND ((translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç'::text, 'aaaaaeeeeiiiiooooouuuunc'::text) ~~ '%presentacion%'::text) OR (translate(lower(descripcion)
         Heap Blocks: exact=255
         Buffers: shared hit=485
         ->  BitmapAnd  (cost=569.02..569.02 rows=1011 width=0) (actual time=7.356..7.356 rows=0 loops=1)
               Buffers: shared hit=230
               ->  Bitmap Index Scan on idx_tareas_usuario_creada  (cost=0.00..231.43 rows=10001 width=0) (actual time=0.412..0.412 rows=10000 loops=1)
                     Index Cond: (usuario_id = 14)
                     Buffers: shared hit=44
               ->  BitmapOr  (cost=337.09..337.09 rows=20212 width=0) (actual time=6.896..6.897 rows=0 loops=1)
                     Buffers: shared hit=186
                     ->  Bitmap Index Scan on idx_tareas_titulo_trgm  (cost=0.00..220.82 rows=20198 width=0) (actual time=6.664..6.664 rows=20001 loops=1)
                           Index Cond: (translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç'::text, 'aaaaaeeeeiiiiooooouuuunc'::text) ~~ '%presentacion%'::text)
                           Buffers: shared hit=159
                     ->  Bitmap Index Scan on idx_tareas_descripcion_trgm  (cost=0.00..115.77 rows=13 width=0) (actual time=0.232..0.232 rows=0 loops=1)
                           Index Cond: (translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç'::text, 'aaaaaeeeeiiiiooooouuuunc'::text) ~~ '%presentacion%'::text)
                           Buffers: shared hit=27
 Planning:
   Buffers: shared hit=213
 Planning Time: 0.972 ms
 Execution Time: 10.200 ms
(23 rows)
```

### Comparación (media y rango de las 5 corridas de cada serie)

| Métrica | Antes media (mín - máx) | Después media (mín - máx) | Cambio de la media |
|---|---|---|---|
| p50 (ms) | 407.1 (399.2 - 417.0) | 19.2 (16.0 - 21.9) | -95.3 % |
| p90 (ms) | 846.3 (829.6 - 863.2) | 631.4 (550.0 - 720.7) | -25.4 % |
| p95 (ms) | 908.5 (877.6 - 943.5) | 822.6 (793.0 - 872.9) | -9.5 % |
| p99 (ms) | 990.1 (945.2 - 1038.8) | 1023.6 (985.5 - 1048.1) | +3.4 % |
| req/s | 461.5 (455.3 - 467.3) | 688.5 (667.6 - 709.4) | +49.2 % |
| Respuestas malas (%) | 0 (0 - 0) | 0 (0 - 0) | sin cambio |
| Umbral `p(95)<500` cumplido | 0 de 5 corridas | 0 de 5 corridas | |
| Umbral `p(99)<1000` cumplido | 3 de 5 corridas | 1 de 5 corridas | |

**Latencia por tipo de petición, después** (p50/p95 en ms, corridas 1..5):

```text
tipo	p50/p95 (ms) en las corridas 1..5
listar	11.8/695.5	13.9/734.5	11.4/780.2	8.8/747.7	16.6/722.5
filtrar	25/930.5	26.8/895.3	24.3/954.9	22.2/973	31.4/945.1
buscar	39.7/966.4	43.5/944.7	40.7/998.2	34.6/1010.3	47.8/997.7
detalle	5.6/418.1	7.9/424.9	5.8/489.5	4.1/451.4	8.5/449.2
completar	11.5/825.6	14.4/796.5	12.5/856.8	8.6/818.9	16.9/806
resumen	3.4/429.8	3.6/420.1	3.7/500.2	3.5/462.6	3.8/463.8
```

**Muestreo de la base y CPU después del cambio** (corrida diagnóstica aparte, igual que la de antes):

```text
focused_haibt 37.34%
api-api-1 52.17%
api-db-1 540.67%
api-redis-1 3.49%
backend-control-plane 10.94%
CREATE TABLE
DO
                       tipo                       | muestras | porcentaje 
--------------------------------------------------+----------+------------
 4 listado con busqueda de texto                  |      320 |       29.6
 2 COUNT del total (busqueda con texto)           |      309 |       28.6
 3 listado (estado/orden/pagina)                  |      215 |       19.9
 1 COUNT del total (sin texto)                    |      140 |       13.0
 9 otra:  UPDATE tareas SET titulo = $2, descripc |       49 |        4.5
 5 resumen                                        |       40 |        3.7
 9 otra:  SELECT id, titulo, descripcion, priorid |        7 |        0.6
(7 rows)

      espera       | muestras | porcentaje 
-------------------+----------+------------
 CPU (sin espera)  |     1039 |       96.2
 IO:WalSync        |       26 |        2.4
 LWLock:WALWrite   |        8 |        0.7
 Client:ClientRead |        5 |        0.5
 IO:WalWrite       |        2 |        0.2
(5 rows)
```

### Qué mejoró, qué no, y por qué

- **Mejoró mucho:** la mediana (de 407 a 19 ms, **-95 %**), las peticiones por segundo (de 461 a 689, **+49 %**) y la
  consulta culpable en aislado (de ~80 a ~10 ms). El `COUNT` de búsqueda pasó de 85.2 % a 28.6 % de las muestras de la base: ya no la domina él solo.
- **Mejoró poco:** el **p95** pasó de 909 a 823 ms (**-9 %**, y los rangos casi se tocan: antes 878-944, después 793-873) y
  el p90 de 846 a 631 ms. **El p99 no mejoró:** 990 -> 1 024 ms (dentro del ruido; los rangos se solapan). El umbral
  `p(95)<500` **sigue fallando en las 5 corridas**.
- **Por qué la cola larga no se movió:** la base **sigue saturada** (540 % de CPU después, contra 827 % antes) y el pool de
  10 conexiones sigue siendo el embudo. Al quitar la consulta más pesada, el sistema atiende **más peticiones por segundo**;
  con un modelo de carga *cerrado* de 400 usuarios que reintentan en cuanto reciben respuesta, esa capacidad nueva se llena
  de inmediato con más peticiones y la **cola vuelve a formarse**. El muestreo de después muestra a dónde se fue el cuello:
  ahora el tiempo de la base se reparte entre el listado de búsqueda (29.6 %), el `COUNT` de búsqueda (28.6 %), el listado
  con estado/orden/página (19.9 %) y el `COUNT` sin texto (13.0 %): **ya no hay una sola consulta culpable.**
- **Lo que la métrica esconde:** la mediana cuenta "la petición típica" y esa mejoró 20 veces; el p95/p99 cuentan "las que
  esperaron el turno en una cola saturada". Para esa cola hace falta más capacidad (o menos trabajo por petición en *todas*
  las consultas), no una sola optimización.
- **Umbrales:** `p(99)<1000` pasó solo en 1 de las 5 corridas (985 ms) y `p(95)<500` en ninguna.
- **Costo:** los índices ocupan 21 MB más y **encarecen las escrituras 2-3 veces** (tabla de arriba).

### Comparación a carga moderada (150 VU): remedida el 12-dic, y la serie anterior RETIRADA

> **Aviso.** La serie de 150 VU que contenía antes esta sección (p95 de **464** a **14.5 ms**, -97 %) **se retira: no es
> reproducible**. Al repetirla con la máquina en reposo, el lado "antes" sale **cuatro veces más rápido** de lo que
> decía aquella serie, y la conclusión que se sacaba de ella ("a carga moderada el cambio se nota en todos los
> percentiles") **es falsa**. Lo que sigue es la medición que sí se reproduce. La causa de la discrepancia se
> investigó y **no se encontró**: ver "Lo que no se pudo explicar", más abajo.

**Metodología de la remedida (12-dic).** Máquina en reposo (ningún otro proceso de trabajo). **Tres pares intercalados**
más una corrida suelta previa = **4 corridas por lado**. En cada par se quitan los dos índices (`DROP INDEX`), se corre
`ANALYZE`, se mide; se vuelven a crear con la migración 000003, `ANALYZE`, y se mide otra vez. Intercalar protege contra
la deriva: si la máquina se calienta o se enfría, afecta a los dos lados por igual.

> **Los crudos se publicaron REDACTADOS.** Los `.json` de k6 traen en el resumen de `setup()` los **tokens JWT** de las 20
> cuentas de carga. Antes de publicar se sustituyeron **560 tokens en 28 archivos** por `<JWT-REDACTADO-no-se-publica>`;
> **las métricas, los percentiles y los tiempos están intactos** y los archivos siguen siendo JSON válido. Eran tokens de
> cuentas falsas, vencidos y firmados con el secreto que `.env.example` publica, así que no había credencial real en
> riesgo: se redactaron **por coherencia** con lo que enseña el propio curso. Queda dicho aquí porque **alterar evidencia,
> aunque sea para bien, se declara.** Ver `carga/resultados/LEEME_SERIE_150VU_RETIRADA.md`.

**Dónde están las salidas crudas.** Las tres corridas de cada lado se lanzaron con la misma etiqueta, así que en
`carga/resultados/` solo sobrevive el JSON de la última de cada triple (`q150_sin_indices_1.json`,
`q150_con_indices_1.json`, y sus equivalentes de 400 VU); **las tres líneas de cada lado están completas** en
`carga/resultados/remedida_12dic_150vu.log` y `remedida_12dic_400vu.log`, que son los registros de los dos guiones
que las corrieron. La corrida suelta previa sí conserva su JSON propio
(`antes150_maquina_en_reposo_1.json` y `despues150_maquina_en_reposo_1.json`).

```text
# sin los indices                                p50     p90    p95     p99    reqs    req/s  malas
q150_sin_indices  (3 pares + 1 suelta)          3.79   90.93  107.60  158.75   42240  352.0   0
                                                4.08   90.73  105.00  148.25   42378  353.2   0
                                                4.28   91.48  107.02  152.30   42246  352.1   0
                                                4.11   91.18  107.48  158.21   42258  352.2   0
# con los indices
q150_con_indices                                2.98   28.44   94.71  146.22   43608  363.4   0
                                                3.05   47.86  101.95  176.79   43230  360.3   0
                                                3.07   39.75   99.45  161.08   43344  361.2   0
                                                2.84   27.24   95.44  149.50   43716  364.3   0
```

| Métrica | Sin índices, media (mín - máx) | Con índices, media (mín - máx) | Cambio de la media |
|---|---|---|---|
| p50 (ms) | 4.1 (3.8 - 4.3) | 3.0 (2.8 - 3.1) | -27 % |
| **p90 (ms)** | **91.1 (90.7 - 91.5)** | **35.8 (27.2 - 47.9)** | **-61 %** |
| p95 (ms) | 106.8 (105.0 - 107.6) | 97.9 (94.7 - 102.0) | -8 % |
| p99 (ms) | 154.4 (148.2 - 158.8) | 158.4 (146.2 - 176.8) | +3 % |
| req/s | 352.4 (352.0 - 353.2) | 362.3 (360.3 - 364.3) | +3 % |
| Respuestas malas (%) | 0 | 0 | sin cambio |

**Lectura, que es la misma que a 400 VU.** El índice arregla **la mediana y el p90** y **no toca el p95 ni el p99**. El p90
baja -61 % y el p95 solo -8 %; el p99 incluso sube un poco, dentro del ruido. Es coherente con lo medido a 400 VU y con
el muestreo de la sección 10: el `COUNT` con búsqueda de texto era **un** cuello, el índice lo quita, y detrás aparece
**otro** que fija la cola. **El dato estable que más convence es el p90 sin índices: 90.7, 90.9, 91.2 y 91.5 ms en cuatro
corridas, una banda de 0.8 ms.** Esa es la pinta de una medición en la que se puede confiar.

### Reconfirmación de la serie de 400 VU (12-dic): sí se reproduce

La tabla principal de la sección 9 se remidió con el mismo método (tres pares intercalados, máquina en reposo) y
**reproduce las cifras originales dentro del rango informado**, así que se mantiene:

| Métrica | Sin índices, media (mín - máx) | Con índices, media (mín - máx) | Cambio | Serie original (5+5 corridas) |
|---|---|---|---|---|
| p50 (ms) | 417.8 (410.4 - 422.1) | 19.4 (15.2 - 25.4) | -95 % | 407 → 19.2 |
| p90 (ms) | 861.4 (852.1 - 870.9) | 620.8 (530.7 - 679.8) | -28 % | 846 → 631 |
| p95 (ms) | 921.5 (913.0 - 935.9) | 846.1 (813.5 - 878.0) | -8 % | 909 → 823 |
| p99 (ms) | 1024.1 (1012.7 - 1036.5) | 1012.8 (987.8 - 1032.3) | -1 % | 990 → 1024 |
| req/s | 455.5 (453.8 - 457.1) | 682.2 (649.7 - 715.5) | +50 % | 461 → 689 |

Dos series independientes que coinciden: **la medición de 400 VU es sólida**. Precisión honesta sobre esa independencia: **las dos se midieron el mismo 12-dic**, con horas de diferencia, no en días distintos. Son independientes en el método (5 corridas seguidas por lado contra 3 pares intercalados) y en las condiciones de la máquina, **no en la fecha**.
Y conviene decir en voz alta por qué se reconfirmó: **no porque se dudara del número, sino porque la serie vecina
resultó falsa.** Cuando una medición de un lote se cae, se vuelven a pesar las demás.

### La hinchazón de la tabla: la hipótesis que se probó y no alcanzó

La explicación más plausible de la serie retirada era la **hinchazón** (*bloat*): el `COUNT` sin índice **recorre filas**, y las
tuplas muertas que dejan los `UPDATE` masivos del guion de carga lo castigan, mientras que una búsqueda por índice casi no
las nota. Se puso a prueba a propósito, sin índices y a 150 VU:

| Estado de la tabla | Tuplas muertas | Talla de la tabla | p50 | p90 | p95 | p99 | req/s |
|---|---|---|---|---|---|---|---|
| Recién aspirada (referencia) | 0 | 40 MB | 4.1 | 91.1 | 106.8 | 154.4 | 352 |
| **Hinchada** (6 `UPDATE` masivos sin `VACUUM`) | **1 199 809** | **242 MB** | 10.4 | 107.4 | **136.6** | 236.3 | 342 |
| Tras `VACUUM ANALYZE` | 0 | 244 MB | 9.1 | 100.5 | 124.5 | 177.8 | 346 |
| Tras `VACUUM FULL ANALYZE` | 0 | **37 MB** | — | — | — | — | — |

**Qué enseña, aunque no explique la discrepancia.**
1. **La hinchazón cuesta de verdad:** con seis veces más tabla, el p50 se multiplica por 2.5 y el p95 sube un 28 %. Pero
   **no por 4**: la hipótesis queda **refutada como causa** de la serie retirada.
2. **`VACUUM` no devuelve el espacio al disco.** Después de aspirar, las tuplas muertas son 0 y la tabla sigue pesando
   244 MB: `VACUUM` marca el espacio como reutilizable **dentro** del archivo. Solo `VACUUM FULL` lo devuelve (37 MB), y
   **bloquea la tabla entera** mientras la reescribe, así que en producción no se hace a la ligera.
3. Por eso el p95 tras el `VACUUM` (124.5 ms) **no vuelve** a la referencia (106.8 ms): el archivo sigue grande.

### Lo que no se pudo explicar

La serie de 150 VU retirada daba, en 5 corridas internamente consistentes, p50 147 ms, p95 464 ms y 253 req/s sin índices.
La remedida da, en 4 corridas igual de consistentes, p50 4.1 ms, p95 107 ms y 352 req/s **con los mismos datos, el mismo
escenario y el mismo número de usuarios**. Dos mediciones estables que se contradicen: la diferencia es **sistemática**, de
estado, no ruido. Se descartó la hinchazón (arriba). No se identificó la causa.

**Y hay un detalle que lo vuelve más raro, no menos: se movieron LOS DOS lados, en direcciones opuestas.** No es que el
"antes" saliera mal y el "después" coincidiera:

| Lado | Serie retirada | Remedida | |
|---|---|---|---|
| Sin índices (p95) | 464 ms | 107 ms | el "antes" **bajó** 4.3× |
| Con índices (p95) | 14.5 ms | 97.9 ms | el "después" **subió** 6.8× |

Si solo se hubiera movido el "antes", la sospecha natural sería algo que penaliza el recorrido de filas (hinchazón, caché
fría). Pero el "después" también cambió, y **en el sentido contrario**. Es decir: en la serie retirada el índice parecía
decisivo, y en la remedida apenas importa. Lo que cambió entre una y otra **no es el estado de un lado: es el régimen
completo de la medición**, y no se ha identificado qué lo fija. Mientras no se sepa, **ninguna cifra de 150 VU de la
primera tanda sirve para nada**, ni siquiera como cota. Las dos candidatas que quedan sin probar son
el estado de la caché de Postgres y de la VM de Docker en ese momento, y la carga externa de la máquina (durante esa serie
corrían otros procesos de trabajo pesados, entre ellos una subida de 322 KB a un servicio en la nube) — pero como la serie
de **400 VU se midió en esa misma ventana y sí reproduce**, la carga externa **no basta** como explicación.

**La regla que queda, y es la lección de la sesión:** una medición que no se reproduce **no es un dato, es una anécdota**.
Antes de enseñar un número o apoyar una decisión en él, se repite en condiciones controladas, **intercalando** los dos
lados que se comparan. Las cifras de 400 VU pasaron esa prueba; las de 150 VU de la primera tanda, no, y por eso se van.

---

## 11. Benchmarks de Go y `benchstat`

Los benchmarks viven junto al código (`internal/{repository,httpapi,service}/bench_test.go`). Se corren con
`go test <paquete> -run '^$' -bench . -benchmem -count 10`: `-run '^$'` no corre pruebas normales; `-benchmem` agrega
**B/op** (bytes pedidos por operación) y **allocs/op** (veces que se pidió memoria al recolector); `-count 10` repite
10 veces porque `benchstat` necesita varias muestras para decir cuánto de una diferencia es ruido (el `± n %`). **Se
corrieron con la máquina ociosa** (después de la medición inicial y antes de la final; nunca durante una prueba de
carga). Tabla literal de `benchstat` sobre las 10 muestras (`carga/resultados/benchstat_todo.txt`; el sufijo `-10` es
`GOMAXPROCS`):

```text
goos: darwin
goarch: arm64
pkg: github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi
cpu: Apple M1 Pro
                                                │ bench_todo.txt │
                                                │     sec/op     │
ResponderJSON/tareas_1-10                            806.8n ± 1%
ResponderJSON/tareas_20-10                           12.04µ ± 2%
ResponderJSON/tareas_100-10                          58.25µ ± 2%
MiddlewareObservabilidad/base_sin_middleware-10      262.6n ± 3%
MiddlewareObservabilidad/con_observabilidad-10       5.062µ ± 2%
CostoObservarSin-10                                  1.502µ ± 1%
CostoObservarCon-10                                  5.540µ ± 1%
geomean                                              3.486µ

                                                │ bench_todo.txt │
                                                │      B/op      │
ResponderJSON/tareas_1-10                             481.0 ± 0%
ResponderJSON/tareas_20-10                          7.198Ki ± 0%
ResponderJSON/tareas_100-10                         36.17Ki ± 0%
MiddlewareObservabilidad/base_sin_middleware-10       704.0 ± 0%
MiddlewareObservabilidad/con_observabilidad-10      2.462Ki ± 0%
CostoObservarSin-10                                 2.188Ki ± 0%
CostoObservarCon-10                                 3.561Ki ± 0%
geomean                                             2.872Ki

                                                │ bench_todo.txt │
                                                │   allocs/op    │
ResponderJSON/tareas_1-10                             6.000 ± 0%
ResponderJSON/tareas_20-10                            44.00 ± 0%
ResponderJSON/tareas_100-10                           204.0 ± 0%
MiddlewareObservabilidad/base_sin_middleware-10       4.000 ± 0%
MiddlewareObservabilidad/con_observabilidad-10        68.00 ± 0%
CostoObservarSin-10                                   21.00 ± 0%
CostoObservarCon-10                                   78.00 ± 0%
geomean                                               30.40

pkg: github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository
                                                 │ bench_todo.txt │
                                                 │     sec/op     │
ConstruirConsultasListado/sin_filtros-10              345.0n ± 1%
ConstruirConsultasListado/estado_orden_pagina-10      427.1n ± 1%
ConstruirConsultasListado/con_texto_acentuado-10      1.914µ ± 2%
ResumenPostgres/una_consulta_FILTER-10                1.214m ± 1%
ResumenPostgres/cuatro_COUNT-10                       3.236m ± 3%
geomean                                               16.18µ

                                                 │ bench_todo.txt │
                                                 │      B/op      │
ConstruirConsultasListado/sin_filtros-10               400.0 ± 0%
ConstruirConsultasListado/estado_orden_pagina-10       608.0 ± 0%
ConstruirConsultasListado/con_texto_acentuado-10     8.592Ki ± 0%
ResumenPostgres/una_consulta_FILTER-10                 597.0 ± 0%
ResumenPostgres/cuatro_COUNT-10                      1.677Ki ± 1%
geomean                                              1.143Ki

                                                 │ bench_todo.txt │
                                                 │   allocs/op    │
ConstruirConsultasListado/sin_filtros-10               9.000 ± 0%
ConstruirConsultasListado/estado_orden_pagina-10       12.00 ± 0%
ConstruirConsultasListado/con_texto_acentuado-10       26.00 ± 0%
ResumenPostgres/una_consulta_FILTER-10                 7.000 ± 0%
ResumenPostgres/cuatro_COUNT-10                        25.00 ± 0%
geomean                                                13.75

pkg: github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service
                                               │ bench_todo.txt │
                                               │     sec/op     │
ResumenServicio/acierto_de_cache-10                 13.84n ± 1%
ResumenServicio/fallo_de_cache_va_a_la_base-10      69.89n ± 4%
geomean                                             31.10n

                                               │ bench_todo.txt │
                                               │      B/op      │
ResumenServicio/acierto_de_cache-10                0.000 ± 0%
ResumenServicio/fallo_de_cache_va_a_la_base-10     44.00 ± 2%
geomean                                                       ¹
¹ summaries must be >0 to compute geomean

                                               │ bench_todo.txt │
                                               │   allocs/op    │
ResumenServicio/acierto_de_cache-10                0.000 ± 0%
ResumenServicio/fallo_de_cache_va_a_la_base-10     0.000 ± 0%
geomean                                                       ¹
¹ summaries must be >0 to compute geomean
```

Qué miden y qué enseñan:

| Benchmark | Qué mide | Resultado y lectura |
|---|---|---|
| `ConstruirConsultasListado` | armar el SQL del listado (sin base de datos) | 0.35 µs sin filtros, 0.43 µs con estado y orden, **1.9 µs con texto acentuado (8.6 KiB, 26 asignaciones)**: normalizar, escapar el `LIKE`, `fmt.Sprintf` |
| `ResponderJSON` | `json.Marshal` + escribir una página | 0.8 µs (1 tarea), **12 µs (20 tareas, 7.2 KiB, 44 asignaciones)**, 58 µs (100): crece de forma lineal |
| `MiddlewareObservabilidad` | RequestID + cronómetro + histograma de Prometheus + línea de log JSON | **5.1 µs contra 0.26 µs de la misma ruta sin middleware**: la instrumentación cuesta ~4.8 µs y 68 asignaciones por petición |
| `CostoObservarSin/Con` | benchmark del paso 4 (ya existía) | 1.5 µs contra 5.5 µs, coherente con el anterior |
| `ResumenPostgres` | el resumen con **una** consulta `FILTER` contra **cuatro** `COUNT`, con 10 000 tareas | **1.21 ms contra 3.24 ms (2.7 veces más rápida)**, 7 contra 25 asignaciones: comprueba con números lo que afirma el comentario de `TareaRepoPG.Resumen` |
| `ResumenServicio` | el camino cache-aside del servicio con dobles en memoria | 13.8 ns con acierto de caché, 69.9 ns con fallo: la lógica del servicio es **despreciable**; el costo real del resumen es Redis/Postgres |

**La lección de las escalas:** todo lo que mide un benchmark de Go aquí está en **nanosegundos y microsegundos** (0.3 µs a
58 µs); lo que dominaba la prueba de carga estaba en **decenas de milisegundos** (80 ms de un `COUNT`), es decir **mil veces
más**. Optimizar el armado del SQL no habría movido ni una décima del p95. Un benchmark responde "¿cuánto cuesta *esta
función*?"; la prueba de carga y el perfil responden "¿qué le pasa al *sistema*?". Se necesitan las dos preguntas, en ese orden.

### `benchstat` antes/después: una micro-optimización real que **no** se aplicó

`escaparLike` crea un `strings.NewReplacer` en **cada llamada** (caro: arma tablas internas). Se probó moverlo a una variable
de paquete y se comparó con `benchstat` (10 muestras cada lado; el diff está en `carga/resultados/microopt.diff`):

```diff
diff --git a/private/tmp/claude-501/s/312913408810/scratchpad/tarea_repo.go.bak b/internal/repository/tarea_repo.go
index 65a4b20..152112d 100644
--- a/private/tmp/claude-501/s/312913408810/scratchpad/tarea_repo.go.bak
+++ b/internal/repository/tarea_repo.go
@@ -304,7 +304,9 @@ func normalizarTexto(s string) string {
 	return reemplazoAcentos.Replace(strings.ToLower(strings.TrimSpace(s)))
 }
 
+// reemplazoLike se crea UNA vez: strings.NewReplacer arma tablas internas y es caro.
+var reemplazoLike = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
+
 func escaparLike(s string) string {
-	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
-	return r.Replace(s)
+	return reemplazoLike.Replace(s)
 }
```

```text
goos: darwin
goarch: arm64
pkg: github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository
cpu: Apple M1 Pro
                                                 │ carga/resultados/bench_antes_listado.txt │ carga/resultados/bench_despues_microopt.txt │
                                                 │                  sec/op                  │       sec/op         vs base                │
ConstruirConsultasListado/sin_filtros-10                                        345.0n ± 1%           343.3n ± 2%   -0.49% (p=0.027 n=10)
ConstruirConsultasListado/estado_orden_pagina-10                                427.1n ± 1%           427.2n ± 1%        ~ (p=0.424 n=10)
ConstruirConsultasListado/con_texto_acentuado-10                                1.914µ ± 2%           1.031µ ± 0%  -46.16% (p=0.000 n=10)
geomean                                                                         655.8n                532.7n       -18.78%

                                                 │ carga/resultados/bench_antes_listado.txt │ carga/resultados/bench_despues_microopt.txt │
                                                 │                   B/op                   │       B/op         vs base                  │
ConstruirConsultasListado/sin_filtros-10                                         400.0 ± 0%          400.0 ± 0%        ~ (p=1.000 n=10) ¹
ConstruirConsultasListado/estado_orden_pagina-10                                 608.0 ± 0%          608.0 ± 0%        ~ (p=1.000 n=10) ¹
ConstruirConsultasListado/con_texto_acentuado-10                               8.592Ki ± 0%        1.985Ki ± 0%  -76.89% (p=0.000 n=10)
geomean                                                                        1.258Ki               790.7       -38.64%
¹ all samples are equal

                                                 │ carga/resultados/bench_antes_listado.txt │ carga/resultados/bench_despues_microopt.txt │
                                                 │                allocs/op                 │     allocs/op      vs base                  │
ConstruirConsultasListado/sin_filtros-10                                         9.000 ± 0%          9.000 ± 0%        ~ (p=1.000 n=10) ¹
ConstruirConsultasListado/estado_orden_pagina-10                                 12.00 ± 0%          12.00 ± 0%        ~ (p=1.000 n=10) ¹
ConstruirConsultasListado/con_texto_acentuado-10                                 26.00 ± 0%          19.00 ± 0%  -26.92% (p=0.000 n=10)
geomean                                                                          14.11               12.71        -9.93%
¹ all samples are equal
```

Con texto acentuado: **-46 % de tiempo (1.914 µs a 1.031 µs, p=0.000), -77 % de memoria (8.6 KiB a 2.0 KiB) y -7
asignaciones**; los casos sin texto no cambian (`~`, "no hay diferencia estadística"). Es una mejora **real y medida**,
pero de **0.9 microsegundos** en una petición que tarda decenas de milisegundos. **Se revirtió** para no mezclarla con el
cambio medido en la prueba de carga (la regla es un cambio aislado por medición); queda aquí como ejemplo de cómo se lee
`benchstat` (columnas, `± %`, valor `p`, y `~` cuando la diferencia no es significativa) y de por qué una optimización
puede ser correcta y aun así irrelevante.

---

## 12. Pruebas, formato y congelado

El cambio medido es SQL (migración) y la API no cambió su comportamiento. Sí se tocó código Go (pprof, el refactor de
`Listar` y los benchmarks), así que se corrió **todo**: `gofmt -l .`, `go vet ./...` y `go test -count=1 -v ./...` con
`DATABASE_URL_PRUEBAS` y `REDIS_URL_PRUEBAS` (SQL y Redis reales). Nota: `down -v` borra también la base `pruebas`; hubo que
recrearla con `CREATE DATABASE pruebas OWNER tareas` (lo hace el paso 5 de `montar_laboratorio.sh`) y una primera corrida sin
ella dio 12 `FAIL` en `repository` por no conectar, que desaparecieron al crearla:

```text
$ gofmt -l . ; echo "gofmt rc=$?"; go vet ./... ; echo "vet rc=$?"
gofmt rc=0
vet rc=0
```

```text
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth	2.228s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache	0.835s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config	0.612s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/diagnostico	1.128s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain	1.333s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi	5.631s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador	1.208s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad	1.605s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository	2.213s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service	2.181s
pruebas de nivel superior que pasaron: 200
con subpruebas (PASS): 342
SKIP: 0
FAIL: 0
```

`shasum -a 256 -c PRUEBAS.sha256` (las pruebas congeladas del paso 4 no se editaron):

```text
$ shasum -a 256 -c PRUEBAS.sha256
internal/auth/bcrypt_costo_test.go: OK
internal/auth/bcrypt_test.go: OK
internal/auth/jwt_test.go: OK
internal/cache/resumen_redis_test.go: OK
internal/config/config_bcrypt_test.go: OK
internal/config/config_paso4_test.go: OK
internal/config/config_test.go: OK
internal/domain/tarea_test.go: OK
internal/domain/usuario_test.go: OK
internal/httpapi/auth_handler_test.go: OK
internal/httpapi/costo_observabilidad_bench_test.go: OK
internal/httpapi/entorno_test.go: OK
internal/httpapi/limite_login_test.go: OK
internal/httpapi/observabilidad_helpers_test.go: OK
internal/httpapi/observabilidad_test.go: OK
internal/httpapi/recuperar_test.go: OK
internal/httpapi/salud_paso4_test.go: OK
internal/httpapi/salud_test.go: OK
internal/httpapi/tareas_handler_test.go: OK
internal/httpapi/tareas_seguridad_test.go: OK
internal/limitador/memoria_test.go: OK
internal/limitador/redis_test.go: OK
internal/limitador/respaldo_test.go: OK
internal/observabilidad/metricas_metodo_test.go: OK
internal/observabilidad/metricas_test.go: OK
internal/observabilidad/registro_test.go: OK
internal/repository/aislamiento_repo_test.go: OK
internal/repository/tarea_repo_test.go: OK
internal/service/auth_service_test.go: OK
internal/service/resumen_cache_test.go: OK
internal/service/resumen_sospechoso_test.go: OK
internal/service/tarea_service_test.go: OK
```

Prueba de humo de los endpoints sobre el laboratorio reconstruido desde cero (`./scripts/probar_api.sh`, última línea):

```text
Resumen: 109 correctas, 0 fallidas
```

---

## 13. Hallazgos para el guion de clase

1. **El perfil de CPU de Go no encontró el cuello de botella; la base sí.** El proceso estaba al 23 % de un núcleo y la base
   al 827 %. Enseñar a mirar `docker stats` (o `top`) **antes** de abrir pprof: "¿quién tiene el CPU?".
2. **El volumen manda:** con 27 tareas nada se ve lento. Con 200 000, un `COUNT` con un `LIKE '%x%'` cuesta 80 ms.
3. **La misma condición no cuesta lo mismo en el listado que en el `COUNT`:** el `LIMIT` deja detenerse al listado (1.5 ms); el
   `COUNT` debe recorrerlo todo (80 ms). Es la razón por la que el `COUNT` de cada página es sospechoso.
4. **Muestrear, no adivinar:** `pg_stat_activity` cada 0.1 s dio la cifra (85 %) sin instalar extensiones.
5. **Un índice no es gratis:** +21 MB y escrituras 2-3 veces más lentas.
6. **Una optimización correcta puede no mover el p95:** la mediana bajó 20 veces y el p95 solo 9 %. Al quitar un cuello, otro
   ocupa su lugar (aquí: todas las consultas de lectura, el pool de 10 conexiones). Los umbrales (`thresholds`) sirvieron
   justo para eso: **siguieron fallando y lo dijeron**.
7. **Modelo de carga cerrado vs. abierto:** con 400 VU fijos que reintentan al instante, más capacidad se llena con más
   carga y la cola reaparece. Para medir "¿aguanta X peticiones por segundo?" se usa un ejecutor de **tasa de llegada
   constante** (`constant-arrival-rate` en k6); no se hizo aquí (ver sección 14).
8. **`net/http/pprof` se registra solo en `DefaultServeMux`** con solo importarlo (sección 2).
9. **Un benchmark de Go y una prueba de carga miden cosas a escalas mil veces distintas** (sección 11).
10. **El `-trimpath` del Dockerfile** hace que pprof vea las rutas como `internal/repository/tarea_repo.go` (sin el prefijo
    del módulo en disco); para `-list` hay que dar `-source_path` y `-trim_path`, y el código debe ser **el mismo** con el que
    se compiló la imagen (por eso aquí se tomó de `HEAD`).

---

## 14. Lo que NO se pudo verificar

- **`./montar_laboratorio.sh` no se pudo correr completo:** se detiene en el paso 2 porque el puerto **5173** lo ocupa un
  servidor de desarrollo de Vite ajeno (PID 33544) y no se debe matar un proceso que no es de esta tarea. En su lugar se
  repitieron a mano sus pasos 3 y 5 y la prueba de humo: `docker compose down -v` + `up -d --build` (arranque limpio y
  montaje de la migración 3 comprobados), `go test` completo, `shasum -c` y `scripts/probar_api.sh` (109 correctas, 0 fallidas).
  No se probaron sus pasos 4, 6 y 7 (semilla de 25 tareas, log, `/metrics`) tal como los ejecuta ese script.
- **Una sola máquina, todo en la misma VM:** k6, la API, Postgres y Redis compiten por 10 CPU; no es un despliegue real ni
  hay red real entre los componentes. Las cifras absolutas no se pueden extrapolar; la comparación antes/después sí es
  válida porque se hizo en las mismas condiciones.
- **El perfil de CPU de Go se tomó una vez** (no cinco): es una descripción de dónde se va el tiempo, no una cifra que se
  publique con dispersión. Lo mismo el muestreo de `pg_stat_activity` (antes y después, una corrida diagnóstica cada uno) y
  `docker stats` (una lectura por momento).
- **`pg_stat_statements` no se usó** (exige reiniciar Postgres con `shared_preload_libraries`); el muestreo de
  `pg_stat_activity` es una aproximación estadística, y el reparto en porcentajes depende de cuántas conexiones estaban
  activas en cada instante.
- **La discrepancia de la serie de 150 VU SÍ se investigó el 12-dic, y no se resolvió.** La corrida que aquí figuraba como
  "exploratoria" (p50 3.8 ms, p95 113 ms) resultó ser **la reproducible**: cuatro corridas nuevas con la máquina en reposo
  dan p50 4.1 ms y p95 107 ms. La serie "antes" de 150 VU (p50 147 ms, p95 464 ms) **se retiró** del documento. Se probó la
  hipótesis de la hinchazón de la tabla y **se refutó** (explica un 28 % del p95, no un 400 %). La causa sigue sin
  identificar; la carga externa de la máquina tampoco basta, porque la serie de 400 VU se midió en la misma ventana y sí
  reproduce. Ver, en la sección 10, "La hinchazón de la tabla: la hipótesis que se probó y no alcanzó" y "Lo que no se pudo explicar".
- **No se probó un ejecutor de tasa de llegada constante** (modelo abierto), que sería la medición correcta de "peticiones por
  segundo sostenibles" y de la latencia sin el efecto de la cola de un modelo cerrado.
- **No se midió el siguiente cuello de botella ni se aplicó ningún segundo cambio.** Las causas probables del p95 que no bajó
  (el pool de 10 conexiones, el índice `(usuario_id, titulo)` del caso E, el `COUNT` sin texto en cada página, el listado con
  `orden=-prioridad`) son **hipótesis sin probar**; solo el muestreo de la sección 10 las señala.
- **El `EXPLAIN ANALYZE` de la sección 7 se hizo con literales** (plan "a medida"), no con los `$n` exactos que manda pgx; se
  añadió la comprobación con `PREPARE`/`EXECUTE` solo para la búsqueda. Las demás consultas no se repitieron con parámetros.
- **Los planes y los tiempos de EXPLAIN de las secciones 7, 9 y 10 se obtuvieron en la base reconstruida** (se hizo
  `down -v` para comprobar el montaje de la migración y se recargó el mismo volumen con el mismo script); las 5 corridas de
  k6 "antes"/"después" a 400 VU y los perfiles se tomaron en la primera encarnación de la base, con los mismos datos (el
  script es determinista) pero otros identificadores de usuario. No hubo cambio de esquema entre ellas.
- **No se midió el efecto de los índices en `INSERT`/`UPDATE` desde la API** (solo con SQL directo, sección 9); en el
  escenario de k6 el `PATCH` de `completada` mejoró su p50 (de 415 a 12 ms) porque la base dejó de estar saturada, a pesar
  del costo extra por escritura.
- **El cliente React no se ejecutó** (congelado) ni se probó pprof detrás de Render u otro proveedor: el puerto aparte
  presupone que se controla qué puertos se publican.
- **No se midió memoria (heap), goroutines ni bloqueos** con pprof: solo CPU. `block` y `mutex` exigirían activar
  `runtime.SetBlockProfileRate` y `SetMutexProfileFraction`, que no se activan.
