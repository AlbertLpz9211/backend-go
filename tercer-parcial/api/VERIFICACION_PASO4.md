# Verificación del paso 4 (sesión 22): registro estructurado, métricas, salud profunda y límite de tasa

Este archivo reúne la **evidencia literal** de la verificación del paso 4 de la API de Tareas («la API lista
para producción», tema oficial 5.3). Todo se ejecutó el 8-dic-2026 en macOS (Darwin 25.5, arm64, Apple M1 Pro,
10 núcleos) con Go 1.26.5, Docker Compose v5.3.1, `postgres:17-alpine`, `redis:7-alpine` y
`prometheus/client_golang v1.24.1`. Las salidas están pegadas tal cual; solo se recortó el ruido de compilación
de Docker (líneas `#NN ...`) y, cuando se dice, se filtró con `grep` (el filtro se muestra). Los tiempos son de
**una** máquina en **una** sesión: sirven para comparar entre sí, no como medida absoluta. Los ids de petición y
las marcas de tiempo cambian en cada corrida.

Índice: 1. TDD y cambios a pruebas congeladas · 2. Formato y vet · 3. Levantar desde cero · 4. Pruebas de Go ·
5. Congelado (`shasum -c`) · 6. Prueba de humo (2 corridas) · 7. El log: trazabilidad y redacción · 8. `/metrics`
y cardinalidad · 9. `/salud`: vivo vs. listo, 503 y plazo · 10. Límite de tasa: 429 y `Retry-After` · 11. Dos
réplicas · 12. Herencia del paso 3: resumen obsoleto tras caída de Redis · 13. Costo de la instrumentación ·
14. Costo de bcrypt (10 vs. 12) · 15. `montar_laboratorio.sh` · 16. Tabla endpoint → código · 17. Decisiones y
hallazgos para el guion de clase · 18. Lo que NO se verificó.

---

## 1. TDD y cambios a pruebas congeladas

**Orden real del trabajo:** (1) esqueletos (firmas y tipos que compilan pero no hacen nada); (2) pruebas;
(3) correrlas y comprobar que **fallan por aserción** (sin errores de compilación); (4) congelarlas con
`shasum -a 256` en `PRUEBAS.sha256`; (5) implementar sin editar las pruebas, salvo lo que se declara aquí abajo.

**Fase roja** (`go test -count=1 -v ./...` con `DATABASE_URL_PRUEBAS` y `REDIS_URL_PRUEBAS`): **62 pruebas de
nivel superior fallaron, 127 pasaron (las del paso 3 y algunas del paso 4 que ya se cumplían con el esqueleto, ver
nota), 0 `SKIP`**. Los paquetes nuevos o tocados terminaron en `FAIL`, ninguno por compilación:

```text
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth	1.124s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache	2.743s
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config	1.449s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain	2.687s
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi	6.418s
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador	3.868s
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad	7.769s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository	6.783s
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service	5.246s
```

Todas las fallas de la fase roja:

```text
--- FAIL: TestPaso4ValoresPorOmision (0.00s)
--- FAIL: TestPaso4ValoresExplicitos (0.00s)
--- FAIL: TestPaso4LogFormatoSobreescribeAlEntorno (0.00s)
--- FAIL: TestPaso4NivelesDeLog (0.00s)
--- FAIL: TestPaso4ValoresInvalidosNombranLaVariable (0.00s)
--- FAIL: TestLoginLosPrimeros5FallosSon401YElSextoEs429ConRetryAfter (0.01s)
--- FAIL: TestLoginBloqueadoNoDejaPasarNiConLaContrasenaCorrecta (0.01s)
--- FAIL: TestLoginRetryAfterDescuentaElTiempoQuePasa (0.01s)
--- FAIL: TestLoginElLimiteEsPorCorreoYPorIP (0.01s)
--- FAIL: TestLoginElCorreoSeNormalizaAntesDeContar (0.01s)
--- FAIL: TestLoginTambienCuentanLosCorreosQueNoExisten (0.01s)
--- FAIL: TestLoginRespetaLosLimitesConfigurados (0.01s)
--- FAIL: TestLoginElBloqueoSeRegistraSinCorreoCompletoYConElMismoRequestID (0.01s)
--- FAIL: TestLoginSiElLimitadorFallaElLoginSigueFuncionandoYSeAvisa (0.01s)
--- FAIL: TestLoginSinLimitadorConfiguradoUsaUnoEnMemoria (0.01s)
--- FAIL: TestRetryAfterEstaExpuestoPorCORSEnLaRespuestaReal429 (0.01s)
--- FAIL: TestRegistroUnaLineaPorPeticionConPatronDeRutaYRequestID (0.00s)
--- FAIL: TestRegistroSinSesionNoInventaUsuario (0.00s)
--- FAIL: TestRegistroElNivelDependeDelCodigo (0.00s)
--- FAIL: TestRegistroContabilizaLosBytesEscritos (0.00s)
--- FAIL: TestRegistroUnPanicSeVuelve500ErrorYQuedaRegistrado (0.00s)
--- FAIL: TestRegistroRutaInexistenteUsaUnaEtiquetaFijaNoLaRutaCrudaDelAtacante (0.00s)
--- FAIL: TestRegistroLasRutasDeInfraestructuraSoloSalenEnDebug (0.01s)
--- FAIL: TestRegistroElGaugeDePeticionesEnVueloSubeYBaja (0.00s)
--- FAIL: TestRequestIDSeRespetaSiEsSeguroYSeRegeneraSiNo (0.00s)
--- FAIL: TestElLogNuncaContieneSecretos (0.02s)
--- FAIL: TestMetricasExponeLasCuatroSenalesYControlaLaCardinalidad (0.00s)
--- FAIL: TestMetricasCuentaErrores5xxConSuPropioContador (0.00s)
--- FAIL: TestMetricasNoEsPublicoEnNingunEntornoSalvoDesarrollo (0.04s)
--- FAIL: TestMetricasElTokenNoSeEscribeEnElLog (0.00s)
--- FAIL: TestSaludVivoNoTocaLasDependencias (0.00s)
--- FAIL: TestSaludRespetaElPlazoConfiguradoCuandoLaBaseSeCuelga (1.01s)
--- FAIL: TestSaludSinPlazoConfiguradoUsaDosSegundos (1.01s)
--- FAIL: TestSaludRegistraLosCambiosDeEstadoUnaSolaVez (0.00s)
--- FAIL: TestMemoriaCuentaFallosYMideLaVentana (0.00s)
--- FAIL: TestMemoriaLaVentanaEsFijaYUnFalloNuevoNoLaExtiende (0.00s)
--- FAIL: TestMemoriaLaVentanaSeCierraSola (0.00s)
--- FAIL: TestMemoriaLimpiarYClavesIndependientes (0.00s)
--- FAIL: TestMemoriaEsSeguraConConcurrencia (0.00s)
--- FAIL: TestRedisCuentaFallosConVentanaReal (0.01s)
--- FAIL: TestRedisLaVentanaNoSeExtiendeConNuevosFallos (0.31s)
--- FAIL: TestRedisCaidoDevuelveError (0.00s)
--- FAIL: TestRespaldoDegradaAMemoriaYLoDiceUnaSolaVez (0.00s)
--- FAIL: TestRespaldoVuelveAlPrincipalYLoDice (0.00s)
--- FAIL: TestMetricasTraficoPorPatronMetodoYCodigo (0.00s)
--- FAIL: TestMetricasLatenciaEsUnHistogramaConLasCubetasDeclaradas (0.00s)
--- FAIL: TestMetricasErroresSoloCuentan5xx (0.00s)
--- FAIL: TestMetricasPeticionesEnVuelo (0.00s)
--- FAIL: TestMetricasIncluyenElRuntimeDeGo (0.00s)
--- FAIL: TestMetricasCadaInstanciaTieneSuPropioRegistro (0.00s)
--- FAIL: TestEnmascararCorreo (0.00s)
--- FAIL: TestRedactorOcultaAtributosSensiblesPorNombre (0.00s)
--- FAIL: TestRedactorEnmascaraCorreosEnAtributosYEnTexto (0.00s)
--- FAIL: TestRedactorLimpiaSecretosDentroDeTextoLibre (0.00s)
--- FAIL: TestRedactorAlcanzaGruposYAtributosPersistentes (0.00s)
--- FAIL: TestContextoAgregaRequestIDALasLineasDeLaPeticion (0.00s)
--- FAIL: TestNuevoLoggerJSONFiltraPorNivelYRedacta (0.00s)
--- FAIL: TestNuevoLoggerTextoEsLegibleYTambienRedacta (0.00s)
--- FAIL: TestResumenTrasFalloDeInvalidacionNoSirveElDatoViejo (0.00s)
--- FAIL: TestSiRedisSigueCaidoLaSospechaSeMantiene (0.00s)
--- FAIL: TestLaSospechaCaducaConElTTLPorqueLaClaveViejaYaNoExiste (0.00s)
--- FAIL: TestLaSospechaYSuReparacionSeRegistranConElRequestID (0.00s)
```

Muestra de los mensajes de aserción (no hay errores de compilación; el único `panic` del texto es el
`panic("explota")` que la propia prueba del Recoverer provoca a propósito):

```text
    config_paso4_test.go:30: Entorno por omision = "", se esperaba produccion
    config_paso4_test.go:73: LogNivel = INFO, se esperaba DEBUG
    config_paso4_test.go:113: LOG_NIVEL=warn -> INFO, se esperaba WARN
    config_paso4_test.go:138: LOGIN_INTENTOS_MAX="-2" debio dar error
    limite_login_test.go:30: el SEXTO intento debe ser 429, fue 401
    limite_login_test.go:186: la peticion bloqueada debe dejar la linea del bloqueo Y la de acceso con el MISMO request_id:
    observabilidad_test.go:129: se esperaba 1 linea 'peticion', hay 0
    observabilidad_test.go:259: "con espacios y\ttab" no es un id seguro: debia generarse uno nuevo de 32 hex y volvio "con espacios y\ttab"
    observabilidad_test.go:383: desarrollo con token y sin cabecera: pide credenciales: esperado 401, obtenido 404
    observabilidad_test.go:410: debian registrarse las 2 peticiones a /metrics (hay 0)
    memoria_test.go:94: ventana nueva: n=0 restante=0s
    respaldo_test.go:79: con respaldo NO debe propagarse el error del principal: connection refused
    metricas_test.go:107: Content-Type de Prometheus esperado text/plain, obtenido ""
    registro_test.go:28: EnmascararCorreo("sin-arroba") = "sin-arroba", se esperaba "***"
    registro_test.go:47: el atributo "CONTRASENA_NUEVA" se filtro al log: {"time":"2026-12-08T12:16:49.415467-07:00","level":"INFO","msg":"evento","CONTRASENA_NUEVA":"valor-super-secreto-123"}
    registro_test.go:50: el atributo "access_token" debe quedar como [REDACTADO]: {"time":"2026-12-08T12:16:49.415523-07:00","level":"INFO","msg":"evento","access_token":"valor-super-secreto-123"}
    registro_test.go:47: el atributo "secreto" se filtro al log: {"time":"2026-12-08T12:16:49.415656-07:00","level":"INFO","msg":"evento","secreto":"valor-super-secreto-123"}
    registro_test.go:50: el atributo "api_key" debe quedar como [REDACTADO]: {"time":"2026-12-08T12:16:49.415715-07:00","level":"INFO","msg":"evento","api_key":"valor-super-secreto-123"}
    registro_test.go:80: falta el correo enmascarado b***b@ung.mx: {"time":"2026-12-08T12:16:49.416067-07:00","level":"WARN","msg":"login fallido","correo":"ana@ung.mx","email":"bob@ung.mx"}
    registro_test.go:107: la redaccion no llego a With/grupos: {"time":"2026-12-08T12:16:49.416309-07:00","level":"INFO","msg":"hola","password":"persistente-123","peticion":{"cuerpo":{"contrasena":"anidada-456","nombre":"Ana"}}}
    resumen_sospechoso_test.go:170: faltan el aviso de sospecha o el de reparacion en el log:
```

Nota honesta sobre las pruebas que **ya pasaban en rojo**: fijan comportamiento que el esqueleto cumple por
casualidad (por ejemplo, `Limpiar` de una clave inexistente no es error, o `/salud` con la base caída ya daba 503
desde el paso 3). Sirven de red contra regresiones, no demuestran el trabajo nuevo. Las pruebas de tipo «no aparece X
en el log» llevan una condición previa («sí hay al menos N líneas») para que **no pasen vacías** con un log vacío.

**Cambios a pruebas ya congeladas (declarados, con motivo):**

1. **Corregida:** `TestRegistroRutaInexistenteUsaUnaEtiquetaFijaNoLaRutaCrudaDelAtacante`
   (`internal/httpapi/observabilidad_test.go`). La versión congelada esperaba `"ruta":"sin_ruta"` también para una
   ruta basura bajo `/api/tareas/...`. Al implementar se vio que ahí el middleware de autenticación responde 401
   **antes** de que el subenrutador resuelva la ruta, y el patrón que chi conoce en ese instante es el comodín del
   grupo, `/api/tareas/*`. Esconderlo como `sin_ruta` habría mentido (un `DELETE /api/tareas/1` sin token se vería como
   «ruta inexistente»). La prueba corregida exige una etiqueta **acotada** (`sin_ruta` o `/api/tareas/*`) y que la ruta
   cruda no aparezca. El resto del archivo no se tocó.
2. **Agregadas después del congelado inicial** (archivos nuevos; ninguna línea del paso 3 ni del congelado cambió):
   - `internal/config/config_bcrypt_test.go` y `internal/auth/bcrypt_costo_test.go`: costo de bcrypt configurable
     (encargo posterior). Las de config sí se corrieron en rojo y fallaron por aserción (`BcryptCosto por omision = 0,
     se esperaba 12`; 6 valores inválidos que «debieron impedir el arranque»). Las de `auth` pasan desde el inicio
     porque `NuevoBcrypt` ya recibía el costo por parámetro.
   - `internal/observabilidad/metricas_metodo_test.go` (métodos HTTP raros se agrupan en `OTRO`) y
     `internal/httpapi/recuperar_test.go` (el panic sale por `slog`, con `request_id` y redactado): **se escribieron
     después de la implementación que cubren** (descubiertas al revisar cardinalidad y el `stderr` del Recoverer de
     chi); por eso pasaron a la primera. Se declaran así para no venderlas como TDD.
   - `internal/httpapi/costo_observabilidad_bench_test.go`: micro-benchmark (no es una prueba).
3. `PRUEBAS.sha256` se regeneró con `ls internal/*/*_test.go | xargs shasum -a 256 > PRUEBAS.sha256`. Se comprobó que
   **ninguna** de las 16 líneas del paso 3 cambió (comparación contra el archivo anterior: 0 líneas distintas).

---

## 2. Formato y análisis estático

```text
$ gofmt -l .
(vacio)
$ go vet ./...
(sin salida: limpio)
```

---

## 3. Levantar desde cero (postgres + redis + api)

```text
$ docker compose down -v && docker compose up -d --build
 Container api-redis-1 Removed 
 Container api-db-1 Stopped 
 Container api-db-1 Removing 
 Container api-db-1 Removed 
 Volume api_pgdata Removing 
 Network api_default Removing 
 Volume api_pgdata Removed 
 Network api_default Removed 
 Container api-redis-1 Creating 
 Container api-redis-1 Created 
 Container api-db-1 Created 
 Container api-api-1 Creating 
 Container api-api-1 Created 
 Container api-db-1 Starting 
 Container api-redis-1 Starting 
 Container api-redis-1 Started 
 Container api-db-1 Started 
 Container api-redis-1 Waiting 
 Container api-db-1 Waiting 
 Container api-redis-1 Healthy 
 Container api-db-1 Healthy 
 Container api-api-1 Starting 
 Container api-api-1 Started 
SERVICE   STATUS                           PORTS
api       Up 1 second (health: starting)   0.0.0.0:8080->8080/tcp, [::]:8080->8080/tcp
db        Up 6 seconds (healthy)           0.0.0.0:5432->5432/tcp, [::]:5432->5432/tcp
redis     Up 6 seconds (healthy)           0.0.0.0:6379->6379/tcp, [::]:6379->6379/tcp
```

---

## 4. Pruebas de Go con SQL real y Redis real

`DATABASE_URL_PRUEBAS=postgres://tareas:tareas@127.0.0.1:5432/pruebas?sslmode=disable` y
`REDIS_URL_PRUEBAS=redis://127.0.0.1:6379/1` definidas. `go test -count=1 -v ./...` (resumen por paquete):

```text
?   	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/cmd/api	[no test files]
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth	2.610s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache	1.369s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config	1.242s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain	0.614s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi	6.479s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/limitador	3.075s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/observabilidad	1.081s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository	2.198s
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service	2.671s
```

| Conteo | Valor |
| --- | --- |
| Pruebas de nivel superior que pasaron (`^--- PASS`) | **197** |
| Con subpruebas incluidas (`^\s*--- PASS`) | **339** (el mismo número que imprime `montar_laboratorio.sh`: «pruebas que pasaron: 339») |
| `--- FAIL` | **0** |
| `--- SKIP` (en toda la salida) | **0** |

Por paquete (nivel superior):

| Paquete | Pruebas |
| --- | --- |
| auth | 12 |
| cache | 11 |
| config | 11 |
| domain | 7 |
| httpapi | 79 |
| limitador | 14 |
| observabilidad | 16 |
| repository | 12 |
| service | 35 |

Pruebas con **Postgres real**: las **12** del paquete `repository` (`tarea_repo_test.go` 2 + `aislamiento_repo_test.go`
10). Pruebas con **Redis real**: **15** (11 de `cache` + 4 del limitador: cuenta con ventana real, ventana que no se
extiende, ventana que caduca de verdad y `Limpiar`). Comprobación de que **no hay `SKIP`** (cada paquete por separado,
con `-v`):

```text
repository: 12 PASS, 0 SKIP
cache: 11 PASS, 0 SKIP
limitador: 14 PASS, 0 SKIP
```

Con el detector de carreras (`go test -race ./internal/limitador/ ./internal/observabilidad/ ./internal/httpapi/
./internal/service/`): los cuatro paquetes `ok`.

---

## 5. Congelado de las pruebas (`shasum -c`)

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

(32 archivos, todos `OK`: 16 del paso 3 intactos y 16 del paso 4, incluido el micro-benchmark.)

---

## 6. Prueba de humo, dos corridas seguidas (idempotencia)

`./scripts/probar_api.sh` contra la API recién montada, **dos veces seguidas** sobre la misma base. Ahora incluye
salud (vivo y listo), `X-Request-ID` respetado, `/metrics` con cardinalidad, y el **429 al sexto intento fallido con
`Retry-After`** (usa un correo nuevo en cada corrida, así que no depende de lo que dejó la anterior).

### Corrida 1

```text
Esperando a http://localhost:8080/salud (maximo 60 s)...

== Salud ==
✔ GET /salud (200)
✔ /salud trae estado ok
✔ /salud trae bd ok
✔ GET /salud/vivo (el proceso respira) (200)
✔ /salud/vivo dice vivo
✔ la respuesta trae X-Request-ID
✔ X-Request-ID del cliente respetado

== /metrics (abierto solo en desarrollo; con METRICS_TOKEN pide credencial; si no, 404) ==
✔ GET /metrics (200)
✔ /metrics trae http_peticiones_total
✔ /metrics trae http_duracion_segundos_bucket
✔ /metrics trae http_en_vuelo
✔ /metrics trae go_goroutines
✔ cardinalidad controlada: ninguna etiqueta por id

== Registro ==
✔ POST /api/auth/registro usuario A (201)
✔ el registro devuelve el correo
✔ el registro no devuelve contrasena ni hash
✔ POST /api/auth/registro usuario B (201)
✔ POST /api/auth/registro correo repetido (409)
✔ POST /api/auth/registro datos invalidos (422)
✔ el 422 trae campos por campo
✔ POST /api/auth/registro JSON roto (400)

== Login y usuario actual ==
✔ POST /api/auth/login usuario A (200)
✔ el login trae expira_en
✔ token de A obtenido
✔ POST /api/auth/login usuario B (200)
✔ POST /api/auth/login contrasena mala (401)
✔ POST /api/auth/login correo inexistente (401)
✔ mismo mensaje para correo inexistente y contrasena mala
✔ POST /api/auth/login JSON roto (400)
✔ GET /api/auth/yo con token (200)
✔ yo devuelve a A
✔ GET /api/auth/yo sin token (401)
✔ GET /api/auth/yo token basura (401)
✔ GET /api/auth/yo firma alterada (401)

== Rutas de tareas protegidas (sin token = 401) ==
✔ GET /api/tareas sin token (401)
✔ GET /api/tareas/resumen sin token (401)
✔ POST /api/tareas sin token (401)
✔ GET /api/tareas/1 sin token (401)
✔ DELETE /api/tareas/1 sin token (401)

== Usuario nuevo: sin tareas ==
✔ GET /api/tareas (A, vacio) (200)
✔ A empieza con total 0
✔ GET /api/tareas/resumen (A, vacio) (200)
✔ resumen en ceros

== Crear (ids tomados de Location) ==
✔ POST /api/tareas valido (201)
✔ cabecera Location legible: /api/tareas/32
✔ POST /api/tareas vencida (fecha pasada) (201)
✔ POST /api/tareas ya completable (201)
✔ PATCH /api/tareas/34 completada (200)
✔ POST /api/tareas titulo corto (422)
✔ POST /api/tareas JSON roto (400)

== Resumen (con cache) ==
✔ GET /api/tareas/resumen (frio) (200)
✔ resumen: 3 tareas, 2 pendientes, 1 completada, 1 vencida
✔ GET /api/tareas/resumen (caliente) (200)
✔ resumen identico desde la cache
✔ POST /api/tareas (invalida la cache) (201)
✔ GET /api/tareas/resumen tras escribir (200)
✔ el resumen refleja la escritura (cache invalidada)

== Leer y listar ==
✔ GET /api/tareas (listar) (200)
✔ GET /api/tareas?estado=pendiente (200)
✔ GET /api/tareas?q=prueba (200)
✔ GET /api/tareas?orden=-prioridad (200)
✔ GET /api/tareas?limite=100 (200)
✔ GET /api/tareas?estado=cualquiera (400)
✔ GET /api/tareas?orden=raro (400)
✔ GET /api/tareas?pagina=0 (400)
✔ GET /api/tareas?limite=101 (400)
✔ GET /api/tareas?limite=abc (400)
✔ GET /api/tareas/32 (200)
✔ GET /api/tareas/999999999 inexistente (404)
✔ GET /api/tareas/abc (400)

== Aislamiento por usuario (IDOR/BOLA): B no puede tocar lo de A ==
✔ GET /api/tareas/32 como B (404)
✔ PUT /api/tareas/32 como B (404)
✔ PATCH /api/tareas/32 como B (404)
✔ DELETE /api/tareas/32 como B (404)
✔ GET /api/tareas como B (lista vacia) (200)
✔ B no ve las tareas de A (total 0)
✔ GET /api/tareas/resumen como B (200)
✔ el resumen de B esta en ceros
✔ GET /api/tareas/32 como A (sigue intacta) (200)
✔ la tarea de A conserva su titulo

== Actualizar y borrar ==
✔ PUT /api/tareas/32 completo (200)
✔ PUT /api/tareas/999999999 inexistente (404)
✔ PUT /api/tareas/32 sin prioridad (422)
✔ PATCH /api/tareas/32 completada (200)
✔ PATCH /api/tareas/999999999 inexistente (404)
✔ PATCH /api/tareas/32 titulo vacio (422)
✔ DELETE /api/tareas/32 (204)
✔ DELETE /api/tareas/32 repetido (404)
✔ DELETE /api/tareas/35 (204)
✔ GET /api/tareas/resumen tras borrar (200)
✔ el resumen refleja los borrados (cache invalidada)

== Usuario de la semilla (solo si la base se inicializo con semilla.sql) ==
✔ POST /api/auth/login demo@ung.mx (200)
✔ GET /api/tareas/27 (tarea de otro@ung.mx) como demo (404)
✔ GET /api/tareas?limite=1 como demo (200)
✔ demo ve sus 25 tareas de semilla (no las 27)

== Limite de tasa del login (429 al sexto intento fallido, con Retry-After) ==
✔ login fallido 1/5 (401)
✔ login fallido 2/5 (401)
✔ login fallido 3/5 (401)
✔ login fallido 4/5 (401)
✔ login fallido 5/5 (401)
✔ login fallido 6 -> bloqueado (429)
✔ el 429 trae Retry-After en segundos enteros (899)
✔ el 429 explica el motivo
✔ login 7 sigue bloqueado (429)
✔ Access-Control-Expose-Headers contiene Retry-After en el 429
✔ otro correo no esta bloqueado (401)
✔ login correcto de A (limpia su contador) (200)

== CORS ==
✔ Preflight OPTIONS /api/tareas sin token (200)
✔ Access-Control-Expose-Headers contiene Location

Resumen: 109 correctas, 0 fallidas
```

### Corrida 2

```text
Esperando a http://localhost:8080/salud (maximo 60 s)...

== Salud ==
✔ GET /salud (200)
✔ /salud trae estado ok
✔ /salud trae bd ok
✔ GET /salud/vivo (el proceso respira) (200)
✔ /salud/vivo dice vivo
✔ la respuesta trae X-Request-ID
✔ X-Request-ID del cliente respetado

== /metrics (abierto solo en desarrollo; con METRICS_TOKEN pide credencial; si no, 404) ==
✔ GET /metrics (200)
✔ /metrics trae http_peticiones_total
✔ /metrics trae http_duracion_segundos_bucket
✔ /metrics trae http_en_vuelo
✔ /metrics trae go_goroutines
✔ cardinalidad controlada: ninguna etiqueta por id

== Registro ==
✔ POST /api/auth/registro usuario A (201)
✔ el registro devuelve el correo
✔ el registro no devuelve contrasena ni hash
✔ POST /api/auth/registro usuario B (201)
✔ POST /api/auth/registro correo repetido (409)
✔ POST /api/auth/registro datos invalidos (422)
✔ el 422 trae campos por campo
✔ POST /api/auth/registro JSON roto (400)

== Login y usuario actual ==
✔ POST /api/auth/login usuario A (200)
✔ el login trae expira_en
✔ token de A obtenido
✔ POST /api/auth/login usuario B (200)
✔ POST /api/auth/login contrasena mala (401)
✔ POST /api/auth/login correo inexistente (401)
✔ mismo mensaje para correo inexistente y contrasena mala
✔ POST /api/auth/login JSON roto (400)
✔ GET /api/auth/yo con token (200)
✔ yo devuelve a A
✔ GET /api/auth/yo sin token (401)
✔ GET /api/auth/yo token basura (401)
✔ GET /api/auth/yo firma alterada (401)

== Rutas de tareas protegidas (sin token = 401) ==
✔ GET /api/tareas sin token (401)
✔ GET /api/tareas/resumen sin token (401)
✔ POST /api/tareas sin token (401)
✔ GET /api/tareas/1 sin token (401)
✔ DELETE /api/tareas/1 sin token (401)

== Usuario nuevo: sin tareas ==
✔ GET /api/tareas (A, vacio) (200)
✔ A empieza con total 0
✔ GET /api/tareas/resumen (A, vacio) (200)
✔ resumen en ceros

== Crear (ids tomados de Location) ==
✔ POST /api/tareas valido (201)
✔ cabecera Location legible: /api/tareas/36
✔ POST /api/tareas vencida (fecha pasada) (201)
✔ POST /api/tareas ya completable (201)
✔ PATCH /api/tareas/38 completada (200)
✔ POST /api/tareas titulo corto (422)
✔ POST /api/tareas JSON roto (400)

== Resumen (con cache) ==
✔ GET /api/tareas/resumen (frio) (200)
✔ resumen: 3 tareas, 2 pendientes, 1 completada, 1 vencida
✔ GET /api/tareas/resumen (caliente) (200)
✔ resumen identico desde la cache
✔ POST /api/tareas (invalida la cache) (201)
✔ GET /api/tareas/resumen tras escribir (200)
✔ el resumen refleja la escritura (cache invalidada)

== Leer y listar ==
✔ GET /api/tareas (listar) (200)
✔ GET /api/tareas?estado=pendiente (200)
✔ GET /api/tareas?q=prueba (200)
✔ GET /api/tareas?orden=-prioridad (200)
✔ GET /api/tareas?limite=100 (200)
✔ GET /api/tareas?estado=cualquiera (400)
✔ GET /api/tareas?orden=raro (400)
✔ GET /api/tareas?pagina=0 (400)
✔ GET /api/tareas?limite=101 (400)
✔ GET /api/tareas?limite=abc (400)
✔ GET /api/tareas/36 (200)
✔ GET /api/tareas/999999999 inexistente (404)
✔ GET /api/tareas/abc (400)

== Aislamiento por usuario (IDOR/BOLA): B no puede tocar lo de A ==
✔ GET /api/tareas/36 como B (404)
✔ PUT /api/tareas/36 como B (404)
✔ PATCH /api/tareas/36 como B (404)
✔ DELETE /api/tareas/36 como B (404)
✔ GET /api/tareas como B (lista vacia) (200)
✔ B no ve las tareas de A (total 0)
✔ GET /api/tareas/resumen como B (200)
✔ el resumen de B esta en ceros
✔ GET /api/tareas/36 como A (sigue intacta) (200)
✔ la tarea de A conserva su titulo

== Actualizar y borrar ==
✔ PUT /api/tareas/36 completo (200)
✔ PUT /api/tareas/999999999 inexistente (404)
✔ PUT /api/tareas/36 sin prioridad (422)
✔ PATCH /api/tareas/36 completada (200)
✔ PATCH /api/tareas/999999999 inexistente (404)
✔ PATCH /api/tareas/36 titulo vacio (422)
✔ DELETE /api/tareas/36 (204)
✔ DELETE /api/tareas/36 repetido (404)
✔ DELETE /api/tareas/39 (204)
✔ GET /api/tareas/resumen tras borrar (200)
✔ el resumen refleja los borrados (cache invalidada)

== Usuario de la semilla (solo si la base se inicializo con semilla.sql) ==
✔ POST /api/auth/login demo@ung.mx (200)
✔ GET /api/tareas/27 (tarea de otro@ung.mx) como demo (404)
✔ GET /api/tareas?limite=1 como demo (200)
✔ demo ve sus 25 tareas de semilla (no las 27)

== Limite de tasa del login (429 al sexto intento fallido, con Retry-After) ==
✔ login fallido 1/5 (401)
✔ login fallido 2/5 (401)
✔ login fallido 3/5 (401)
✔ login fallido 4/5 (401)
✔ login fallido 5/5 (401)
✔ login fallido 6 -> bloqueado (429)
✔ el 429 trae Retry-After en segundos enteros (899)
✔ el 429 explica el motivo
✔ login 7 sigue bloqueado (429)
✔ Access-Control-Expose-Headers contiene Retry-After en el 429
✔ otro correo no esta bloqueado (401)
✔ login correcto de A (limpia su contador) (200)

== CORS ==
✔ Preflight OPTIONS /api/tareas sin token (200)
✔ Access-Control-Expose-Headers contiene Location

Resumen: 109 correctas, 0 fallidas
```

Resultado: **109 correctas, 0 fallidas** en las dos corridas.

---

## 7. El log: trazabilidad y redacción

Formato en el laboratorio: JSON (`LOG_FORMATO=json`, aunque `ENTORNO=desarrollo`). Una línea por petición con
`request_id`, `metodo`, `ruta` (**patrón**), `estado`, `duracion_ms`, `bytes`, `ip` y, con sesión, `usuario_id`.
Nivel `ERROR` para 5xx, `WARN` para 4xx e `INFO` para el resto; los sondeos de `/salud` y `/metrics` con 200 van a
`DEBUG` para no tapar el log real.

```text
$ curl -s localhost:8080/api/tareas/99999 -H "Authorization: Bearer $TOKEN" -H "X-Request-ID: prueba-de-clase-123" -o /dev/null -w "%{http_code}"
404

$ docker compose logs --no-log-prefix api | grep prueba-de-clase-123
{"time":"2026-12-08T19:28:49.66450784Z","level":"WARN","msg":"peticion","request_id":"prueba-de-clase-123","metodo":"GET","ruta":"/api/tareas/{id}","estado":404,"duracion_ms":0.363,"bytes":69,"ip":"192.168.65.1","usuario_id":1}
{"time":"2026-12-08T19:29:46.729034713Z","level":"WARN","msg":"peticion","request_id":"prueba-de-clase-123","metodo":"GET","ruta":"/api/tareas/{id}","estado":404,"duracion_ms":1.703,"bytes":69,"ip":"192.168.65.1","usuario_id":1}

$ docker compose logs --no-log-prefix api | grep -c "/api/tareas/99999"   # la ruta concreta NO debe aparecer
0

$ muestra de lineas del log (arranque, 200, 401, 429, bloqueo)
{"time":"2026-12-08T19:28:33.667866722Z","level":"INFO","msg":"configuracion de operacion","entorno":"desarrollo","log_formato":"json","log_nivel":"INFO","metrics":"abierto (desarrollo, sin METRICS_TOKEN)","login_intentos_max":5,"login_ventana":"15m0s","salud_timeout":"2s","bcrypt_costo":12}
{"time":"2026-12-08T19:28:48.551173673Z","level":"WARN","msg":"peticion","request_id":"f5bdf8ba5ebdf3aebbf6d71930293131","metodo":"POST","ruta":"/api/auth/login","estado":401,"duracion_ms":303.644,"bytes":91,"ip":"192.168.65.1"}
{"time":"2026-12-08T19:28:53.895443717Z","level":"INFO","msg":"peticion","request_id":"91c24e81c708a6efa43664a4fe71104a","metodo":"PUT","ruta":"/api/tareas/{id}","estado":200,"duracion_ms":2.309,"bytes":217,"ip":"192.168.65.1","usuario_id":6}
{"time":"2026-12-08T19:28:59.340986636Z","level":"INFO","msg":"peticion","request_id":"8e9aa5a10eb3f0aeb58567f28df45405","metodo":"GET","ruta":"/api/tareas","estado":200,"duracion_ms":0.57,"bytes":646,"ip":"192.168.65.1","usuario_id":9}

$ docker compose logs api | grep -i -E "contrasena|password|\$2[aby]\$|Bearer [A-Za-z0-9_-]{20,}"   # esperado: NADA
(codigo de salida de grep: 1; 1 = ninguna coincidencia)

$ correos que aparecen en el log (todos enmascarados)
   3 l***8@ung.mx
   3 l***4@ung.mx
   3 l***1@ung.mx

$ lineas con ruta=sin_ruta o comodin (401 antes de resolver la ruta)
{"time":"2026-12-08T19:28:59.155885553Z","level":"WARN","msg":"peticion","request_id":"32e8b3e3d7e766fc1ccf4caf75ef95e0","metodo":"DELETE","ruta":"/api/tareas/*","estado":401,"duracion_ms":0.027,"bytes":95,"ip":"192.168.65.1"}
{"time":"2026-12-08T19:29:02.211843929Z","level":"INFO","msg":"peticion","request_id":"a2ee110b0c0442f02adae3968efb825f","metodo":"OPTIONS","ruta":"sin_ruta","estado":200,"duracion_ms":0.008,"bytes":0,"ip":"192.168.65.1"}

$ lineas de nivel ERROR: 
0
```

Lectura:
- La línea con `prueba-de-clase-123` **sí está** y trae `"ruta":"/api/tareas/{id}"` (nunca `99999`); aparece dos veces
  porque la petición se hizo dos veces (la primera, dentro de `montar_laboratorio.sh`).
- El `grep` de secretos devuelve **código 1: ninguna coincidencia** (ni `contrasena`, ni `password`, ni hashes bcrypt
  `$2a$`, ni `Bearer <token largo>`), después de cientos de peticiones que incluyen registros y logins.
- Los correos que aparecen están **enmascarados** (`l***8@ung.mx`), y solo en las líneas de «login bloqueado».
- Un `DELETE` sin token cae en `"ruta":"/api/tareas/*"` (ver §1, punto 1) y el preflight `OPTIONS` en `sin_ruta`: ambas
  etiquetas son constantes, no dependen de lo que escriba el cliente.

---

## 8. `/metrics` y cardinalidad

```text
$ curl -s localhost:8080/metrics | grep -E "^(http_peticiones_total|http_duracion_segundos_count|http_en_vuelo|go_goroutines|http_errores_5xx_total)" | head -14
go_goroutines 10
http_duracion_segundos_count{metodo="DELETE",ruta="/api/tareas/*"} 3
http_duracion_segundos_count{metodo="DELETE",ruta="/api/tareas/{id}"} 12
http_duracion_segundos_count{metodo="GET",ruta="/api/auth/yo"} 12
http_duracion_segundos_count{metodo="GET",ruta="/api/tareas"} 46
http_duracion_segundos_count{metodo="GET",ruta="/api/tareas/*"} 6
http_duracion_segundos_count{metodo="GET",ruta="/api/tareas/resumen"} 18
http_duracion_segundos_count{metodo="GET",ruta="/api/tareas/{id}"} 20
http_duracion_segundos_count{metodo="GET",ruta="/metrics"} 4
http_duracion_segundos_count{metodo="GET",ruta="/salud"} 8
http_duracion_segundos_count{metodo="GET",ruta="/salud/vivo"} 14
http_duracion_segundos_count{metodo="OPTIONS",ruta="sin_ruta"} 3
http_duracion_segundos_count{metodo="PATCH",ruta="/api/tareas/{id}"} 15
http_duracion_segundos_count{metodo="POST",ruta="/api/auth/login"} 50

$ curl -s localhost:8080/metrics | grep -E "^# TYPE (http_|go_goroutines)"
# TYPE go_goroutines gauge
# TYPE go_memstats_alloc_bytes gauge
# TYPE http_duracion_segundos histogram
# TYPE http_en_vuelo gauge
# TYPE http_peticiones_total counter

$ histograma de GET /api/tareas (cubetas)

$ curl -s localhost:8080/metrics | grep -c 'ruta="/api/tareas/[0-9]'   # cardinalidad: esperado 0
0

$ curl -s localhost:8080/metrics | grep -o 'ruta="[^"]*"' | sort -u
ruta="/api/auth/login"
ruta="/api/auth/registro"
ruta="/api/auth/yo"
ruta="/api/tareas"
ruta="/api/tareas/{id}"
ruta="/api/tareas/*"
ruta="/api/tareas/resumen"
ruta="/metrics"
ruta="/salud"
ruta="/salud/vivo"
ruta="sin_ruta"

$ curl -s -o /dev/null -w "%{http_code}" localhost:8080/metrics   (ENTORNO=desarrollo, sin token)
200
```

Las cuatro señales doradas: **latencia** (`http_duracion_segundos`, histograma), **tráfico** (`http_peticiones_total`
por `ruta`, `metodo`, `codigo`), **errores** (`http_errores_5xx_total`, que aparece al ocurrir el primer 5xx; se ve
en §9) y **saturación** (`http_en_vuelo` + `go_goroutines`, `go_memstats_*`...). **Cardinalidad:
`grep -c 'ruta="/api/tareas/[0-9]'` → 0**; las rutas distintas son 11 etiquetas fijas, no una por id. (La línea
«histograma de GET /api/tareas» salió vacía por un patrón mal escrito en esa corrida —buscaba una barra final—; las
cubetas están en `http_duracion_segundos_bucket`, declaradas y probadas en `metricas_test.go`.)

**Acceso a `/metrics`** (`TestMetricasNoEsPublicoEnNingunEntornoSalvoDesarrollo`, 12 casos): con `METRICS_TOKEN` exige
`Authorization: Bearer <token>` (401 + `WWW-Authenticate` si falta o está mal); sin token y `ENTORNO=desarrollo`, abierto;
sin token en cualquier otro entorno (incluido vacío o desconocido), **404 con el mismo cuerpo que una ruta inexistente**
(no 403: no se anuncia lo que no se expone). El token se compara en tiempo constante. El laboratorio de Docker corre con
`ENTORNO=desarrollo` y sin token, por eso aquí devolvió 200.

---

## 9. `/salud`: vivo vs. listo, 503 y plazo

`/salud/vivo` = «el proceso respira» (no toca dependencias; lo usan el `healthcheck` de compose y el `healthCheckPath`
de Render). `/salud` = «listo» (revisa base y caché, cada una con su plazo `SALUD_TIMEOUT`, 2 s). El contrato del
cliente no cambió: `{"estado","bd","cache"}`, 200 con todo arriba, caché caída = 200 degradado (el cliente pinta «API
degradada»), base caída = 503.

### Redis detenido y base detenida (`docker compose stop`)

```text
$ curl -s -w "
HTTP %{http_code} en %{time_total}s
" localhost:8080/salud   (todo arriba)
{"bd":"ok","cache":"ok","estado":"ok"}
HTTP 200 en 0.003213s
{"estado":"vivo"}
HTTP 200 en 0.001863s

=== docker compose stop redis ===
 Container api-redis-1 Stopped 
$ curl /salud
{"bd":"ok","cache":"error","estado":"ok"}
HTTP 200 en 0.007659s
$ curl /salud/vivo
{"estado":"vivo"}
HTTP 200 en 0.001277s
$ curl /salud (segunda vez: el log no se repite)
{"bd":"ok","cache":"error","estado":"ok"}
HTTP 200 en 0.005156s
--- log: cambios de estado de salud
{"time":"2026-12-08T19:30:00.129695053Z","level":"WARN","msg":"componente de salud en error","request_id":"ed7785856353a4825750d7ca3ed7c040","componente":"cache","error":"dial tcp: lookup redis on 127.0.0.11:53: no such host"}

=== docker compose start redis ===
 Container api-redis-1 Started 
{"bd":"ok","cache":"ok","estado":"ok"}
HTTP 200 en 0.008325s
--- log tras recuperar
{"time":"2026-12-08T19:30:00.129695053Z","level":"WARN","msg":"componente de salud en error","request_id":"ed7785856353a4825750d7ca3ed7c040","componente":"cache","error":"dial tcp: lookup redis on 127.0.0.11:53: no such host"}
{"time":"2026-12-08T19:30:03.482980221Z","level":"INFO","msg":"componente de salud recuperado","request_id":"5d3b747b5cb3026c3dd0b89b7d422bb6","componente":"cache"}

=== docker compose stop db ===
 Container api-db-1 Stopped 
$ curl /salud
{"bd":"error","cache":"ok","estado":"error"}
HTTP 503 en 0.001981s
$ curl /salud/vivo
{"estado":"vivo"}
HTTP 200 en 0.001401s
$ GET /api/tareas con la base caida (5xx)
(login con la base caida: 500)
--- metrica de 5xx
http_errores_5xx_total{metodo="GET",ruta="/salud"} 1
http_errores_5xx_total{metodo="POST",ruta="/api/auth/login"} 2
--- log ERROR/WARN reciente
{"time":"2026-12-08T19:30:03.94023668Z","level":"ERROR","msg":"peticion","request_id":"0e31092398cacdab5168f623a2b6056b","metodo":"GET","ruta":"/salud","estado":503,"duracion_ms":0.515,"bytes":45,"ip":"192.168.65.1"}
{"time":"2026-12-08T19:30:04.043414472Z","level":"ERROR","msg":"peticion","request_id":"ab16eb7a9540c44e5c72cff725c1612a","metodo":"POST","ruta":"/api/auth/login","estado":500,"duracion_ms":76.715,"bytes":76,"ip":"192.168.65.1"}
{"time":"2026-12-08T19:30:04.072269305Z","level":"ERROR","msg":"peticion","request_id":"05e7d3798433658faca07c58f7a2fbe1","metodo":"POST","ruta":"/api/auth/login","estado":500,"duracion_ms":4.252,"bytes":76,"ip":"192.168.65.1"}

=== docker compose start db ===
 Container api-db-1 Started 
{"bd":"ok","cache":"ok","estado":"ok"}
HTTP 200 en 0.001882s
```

### Base **colgada** (`docker compose pause db`): el chequeo respeta el plazo

```text
=== docker compose pause db  (la base se CUELGA: acepta conexiones pero no contesta) ===
 Container api-db-1 Paused 
$ curl -s -w "HTTP %{http_code} en %{time_total}s" localhost:8080/salud
{"bd":"error","cache":"ok","estado":"error"}
HTTP 503 en 2.011407s
$ curl /salud/vivo (durante la base colgada)
{"estado":"vivo"}
HTTP 200 en 0.006943s
$ de nuevo /salud (segunda medicion)
{"bd":"error","cache":"ok","estado":"error"}
HTTP 503 en 2.009137s
--- linea del log de esa peticion (duracion_ms ~ 2000)
{"time":"2026-12-08T19:30:17.010248714Z","level":"ERROR","msg":"peticion","request_id":"0cec6195aef89849bfed2e21366f0817","metodo":"GET","ruta":"/salud","estado":503,"duracion_ms":2002.394,"bytes":45,"ip":"192.168.65.1"}
--- cambio de estado registrado
{"time":"2026-12-08T19:30:05.418232125Z","level":"INFO","msg":"componente de salud recuperado","request_id":"8d64f0b798dace77fe5715aaf6ebf6ee","componente":"bd"}
{"time":"2026-12-08T19:30:14.934709338Z","level":"WARN","msg":"componente de salud en error","request_id":"4b88b2f3d327d76a9332b4827901cac9","componente":"bd","error":"context deadline exceeded"}

=== docker compose unpause db ===
 Container api-db-1 Unpaused 
{"bd":"ok","cache":"ok","estado":"ok"}
HTTP 200 en 0.005354s
{"time":"2026-12-08T19:30:17.324840297Z","level":"INFO","msg":"componente de salud recuperado","request_id":"75fbccc478f79fb5c63457891b6642fc","componente":"bd"}
```

| Situación | `/salud` | `/salud/vivo` | Tiempo de `/salud` |
| --- | --- | --- | --- |
| Todo arriba | 200 `{"bd":"ok","cache":"ok","estado":"ok"}` | 200 | 3 ms |
| Redis detenido | **200** `"cache":"error"` (degradado) | 200 | 8 ms |
| Base detenida | **503** `"bd":"error","estado":"error"` | 200 | 2 ms (conexión rechazada al instante) |
| Base **colgada** (`pause`) | **503** `"bd":"error","estado":"error"` | 200 | **2.011 s y 2.009 s**: el plazo de 2 s, no se cuelga |

- Las respuestas llevan solo `ok`/`error`; el **motivo** (`context deadline exceeded`, `no such host`...) va al log, y
  solo cuando el estado **cambia** (una línea al caer, otra al recuperarse; los sondeos del cliente cada 10 s no llenan
  el log).
- Con la base caída se vio la métrica de **errores 5xx**: `http_errores_5xx_total{metodo="POST",ruta="/api/auth/login"} 2`
  y `http_errores_5xx_total{metodo="GET",ruta="/salud"} 1`, y líneas de nivel `ERROR` en el log.
- Un login con la base caída da 500 y **no** cuenta como intento fallido (solo cuentan las credenciales inválidas).

---

## 10. Límite de tasa del login: 429 y `Retry-After`

Ocho intentos fallidos seguidos contra el mismo correo y la misma IP, con `LOGIN_INTENTOS_MAX=5` y
`LOGIN_VENTANA=15m`. El **sexto** es el primero bloqueado. Se muestra que el contador vive en Redis (la clave lleva el
correo como hash, no en claro) y la prueba de CORS:

```text
$ for i in 1..8: POST /api/auth/login {"correo":"ocho@ung.mx","contrasena":"mala"}  (-D- para ver cabeceras)
intento 1 -> 401   (sin Retry-After)
intento 2 -> 401   (sin Retry-After)
intento 3 -> 401   (sin Retry-After)
intento 4 -> 401   (sin Retry-After)
intento 5 -> 401   (sin Retry-After)
intento 6 -> 429   Retry-After: 899
intento 7 -> 429   Retry-After: 899
intento 8 -> 429   Retry-After: 899

$ cuerpo del 429
HTTP/1.1 429 Too Many Requests
Content-Type: application/json; charset=utf-8
Retry-After: 899
Vary: Origin
X-Request-Id: a472892ffce135930db46583414b36f0
Date: Tue, 08 Dec 2026 19:30:29 GMT
Content-Length: 134

{"error":{"codigo":"demasiados_intentos","mensaje":"demasiados intentos fallidos: espera 899 segundos antes de volver a intentarlo"}}

$ con la contrasena CORRECTA estando bloqueado
HTTP 429

$ otro correo, misma IP: no bloqueado
HTTP 401

$ redis-cli --scan --pattern "login:fallos:*"  (el contador vive en Redis; el correo va como hash)
login:fallos:87bd4f59ec60905a3f0caa27a88ef24b|192.168.65.1
login:fallos:b2787d6d8d4861e84ad1d54a9753c2d5|192.168.65.1
login:fallos:ee5ae724045b99f45d868db980970c79|192.168.65.1
GET: 5  PTTL(ms): 803863

=== Retry-After y CORS: el navegador solo lo lee si esta en Access-Control-Expose-Headers ===
$ OPTIONS (preflight) POST /api/auth/login con Origin
HTTP/1.1 200 OK
Access-Control-Allow-Methods: POST
Access-Control-Allow-Origin: http://localhost:5173
Access-Control-Max-Age: 300
Vary: Origin
Vary: Access-Control-Request-Method
Vary: Access-Control-Request-Headers
X-Request-Id: 82549e969f64078169412dd9bfe2474a
Date: Tue, 08 Dec 2026 19:30:30 GMT
Content-Length: 0

$ POST real (429) con Origin
HTTP/1.1 429 Too Many Requests
Access-Control-Allow-Origin: http://localhost:5173
Access-Control-Expose-Headers: Location, X-Request-Id, Retry-After
Content-Type: application/json; charset=utf-8
Retry-After: 898
Vary: Origin
X-Request-Id: 2fa8dfc604c50c9a7de888577cdb1a35
Date: Tue, 08 Dec 2026 19:30:30 GMT
Content-Length: 134
```

Lectura:
- Secuencia real: **401 401 401 401 401 429 429 429**; `Retry-After: 899` (la ventana de 900 s ya llevaba ~1 s).
- Con la contraseña **correcta** estando bloqueado también da 429 (si entrara, el límite no frenaría nada); otro correo
  desde la misma IP **no** queda bloqueado.
- **`Retry-After` en CORS:** `Access-Control-Expose-Headers: Location, X-Request-Id, Retry-After` está en la respuesta
  **real** (el 429). Hallazgo: **la respuesta al `OPTIONS` (preflight) NO trae `Access-Control-Expose-Headers`**: esa
  cabecera solo viaja en la petición real (así funciona `go-chi/cors` y el estándar CORS). Por eso el caso H de
  `ENTREGABLES_POR_SESION.md` §6.2 (`OPTIONS ... | grep access-control-expose-headers`) **no encontrará nada** aunque todo
  esté bien; la comprobación válida es un `POST` real con `Origin`, como arriba. Lo fija
  `TestRetryAfterEstaExpuestoPorCORSEnLaRespuestaReal429`.
- Ventana fija: un fallo nuevo no la extiende (`Retry-After` baja con el tiempo; probado con reloj falso). Un login
  exitoso limpia el contador. Mayúsculas y espacios en el correo cuentan igual (se normaliza); los correos inexistentes
  también cuentan (si no, el 429 delataría qué cuentas existen).

---

## 11. Dos réplicas: el límite aguanta `--scale api=2`

```text
$ docker compose -f compose.yaml -f compose.escalado.yaml up -d --scale api=2
 Container api-api-2 Created 
 Container api-api-1 Recreated 
 Container api-api-2 Starting 
 Container api-api-2 Started 
 Container api-api-1 Starting 
 Container api-api-1 Started 
replica 1 -> puerto 8084 ; replica 2 -> puerto 8083

$ 8 intentos fallidos ALTERNANDO entre replicas (impar -> replica 1, par -> replica 2)
intento 1 -> replica 1 (:8084) -> 401   
intento 2 -> replica 2 (:8083) -> 401   
intento 3 -> replica 1 (:8084) -> 401   
intento 4 -> replica 2 (:8083) -> 401   
intento 5 -> replica 1 (:8084) -> 401   
intento 6 -> replica 2 (:8083) -> 429   Retry-After: 899
intento 7 -> replica 1 (:8084) -> 429   Retry-After: 899
intento 8 -> replica 2 (:8083) -> 429   Retry-After: 899

$ el sexto lo recibio una replica que solo habia visto 2 intentos propios: el contador es compartido (Redis)
$ login correcto desde la otra replica mientras esta bloqueado:
replica 1: HTTP 429
replica 2: HTTP 429

$ docker compose logs: lineas "login bloqueado" por contenedor
api-1  | {"time":"2026-12-08T19:30:57.96714226Z","level":"WARN","msg":"login bloqueado por demasiados intentos fallidos","request_id":"60307fec6c52500fe990bc07e54944aa","correo":"r***s@ung.mx","ip":"192.168.65.1","reintentar_en_s":899}
api-1  | {"time":"2026-12-08T19:30:58.014519761Z","level":"WARN","msg":"login bloqueado por demasiados intentos fallidos","request_id":"888e5fcda5bf4ef5c4bcfbd21f5253b0","correo":"r***s@ung.mx","ip":"192.168.65.1","reintentar_en_s":899}
api-2  | {"time":"2026-12-08T19:30:57.94173526Z","level":"WARN","msg":"login bloqueado por demasiados intentos fallidos","request_id":"73f5e8e0a2665183559e1e02c2c77e2e","correo":"r***s@ung.mx","ip":"192.168.65.1","reintentar_en_s":899}
api-2  | {"time":"2026-12-08T19:30:57.991804594Z","level":"WARN","msg":"login bloqueado por demasiados intentos fallidos","request_id":"0d4975528294af0d0162c3a989317217","correo":"r***s@ung.mx","ip":"192.168.65.1","reintentar_en_s":899}
api-2  | {"time":"2026-12-08T19:30:58.025301636Z","level":"WARN","msg":"login bloqueado por demasiados intentos fallidos","request_id":"1befe78bf40bb53e7c9e2500b80298e2","correo":"r***s@ung.mx","ip":"192.168.65.1","reintentar_en_s":899}

$ intentos recibidos por replica (lineas de acceso POST /api/auth/login con estado 401/429 de ese correo no se pueden filtrar; se cuenta por contenedor)
   5 api-1
   5 api-2
```

Los ocho intentos se **alternaron** entre las dos réplicas; el sexto (que cayó en la réplica 2, con solo 2 intentos
propios) fue 429: el contador es compartido porque vive en Redis. Ambas réplicas siguieron en 429 después, incluso con la
contraseña correcta. (El conteo final, 5 y 5, son las 10 respuestas 401/429 de esta prueba, repartidas por igual.) Si
Redis cae, el limitador **degrada a memoria y lo dice en el log una sola vez** (`respaldo_test.go`), pero entonces cada
réplica cuenta por su lado.

---

## 12. Herencia del paso 3: resumen obsoleto tras caída de Redis

El informe del paso 3 observó que, tras una caída de Redis, el resumen quedaba **obsoleto hasta que vencía el TTL** (la
invalidación falla con Redis caído y al volver reaparece la clave vieja). En el paso 4 **se ve** y se **mitiga**:

- **Se ve:** el log marca el fallo de invalidación (`cache_sospechosa:true`, con `request_id`); `/salud` pone
  `"cache":"error"` mientras haya resúmenes sospechosos (aunque Redis ya conteste) y el log registra el cambio de estado.
- **Se mitiga (sencillo y honesto):** el servicio recuerda en memoria el usuario cuya invalidación falló. Mientras la
  marca viva, ese usuario **no lee de la caché**: lee de Postgres y **sobrescribe** la clave vieja; entonces la marca se
  levanta. La marca caduca al cabo de un TTL (una clave vieja no puede vivir más que eso).

Escenario real: caché llena → `stop redis` → se escribe una tarea → `start redis` (Redis recarga su copia en disco con
el dato viejo) → se pide el resumen.

```text
1) resumen (llena la cache)
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
   en Redis:
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}

2) docker compose stop redis, y se escribe una tarea (la invalidacion falla)
 Container api-redis-1 Stopped 
POST -> HTTP 201
   log de la invalidacion fallida:
{"time":"2026-12-08T19:30:39.37335021Z","level":"WARN","msg":"no se pudo invalidar el resumen en cache; se marca sospechoso y se leera de Postgres hasta repararlo","request_id":"260274a6cad455f32d81603ea5b67063","usuario_id":1,"cache_sospechosa":true,"error":"redis DEL: dial tcp: lookup redis on 127.0.0.11:53: no such host"}

3) docker compose start redis (recarga su copia en disco: la clave VIEJA reaparece)
 Container api-redis-1 Started 
   en Redis (dato viejo, total 25):
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
   /salud (la sospecha SE VE; sigue 200 = degradado):
{"bd":"ok","cache":"error","estado":"ok"}
 HTTP 200
   log del cambio de estado:
{"time":"2026-12-08T19:30:03.482980221Z","level":"INFO","msg":"componente de salud recuperado","request_id":"5d3b747b5cb3026c3dd0b89b7d422bb6","componente":"cache"}
{"time":"2026-12-08T19:30:42.86059942Z","level":"WARN","msg":"componente de salud en error","request_id":"b2ffc337b046afb1f146d369870e3a5b","componente":"cache","error":"1 resumen(es) en cache posiblemente obsoleto(s) tras un fallo de invalidacion"}

4) GET resumen: debe dar 26 (Postgres), no 25 (dato obsoleto)
{"total":26,"pendientes":16,"completadas":10,"vencidas":3}
   en Redis ahora (reparado):
{"total":26,"pendientes":16,"completadas":10,"vencidas":3}
   log de la reparacion:
{"time":"2026-12-08T19:30:42.969194378Z","level":"INFO","msg":"cache del resumen reparada desde Postgres: se sobrescribio el dato posiblemente obsoleto","request_id":"19962815e738dc0e0d5a175d2735bb23","usuario_id":1}
   /salud tras reparar:
{"bd":"ok","cache":"ok","estado":"ok"}
 HTTP 200

5) limpieza
DELETE /api/tareas/40 -> 204
```

Resultado: Redis volvió con `total 25` (obsoleto), `/salud` lo marcó, y la primera lectura devolvió **26** (el dato real)
y dejó la clave reparada. **Límites que hay que decir en clase:** (1) la marca vive en la memoria de **esa réplica**: otra
réplica que no vio el fallo no la conoce; (2) se pierde si el proceso se reinicia; (3) solo cubre escrituras hechas **con
Redis caído**. El TTL sigue siendo la red de seguridad final. Pruebas: `resumen_sospechoso_test.go` (sirve el dato real,
no afecta a otros usuarios, persiste si Redis sigue caído, caduca con el TTL, sin caché no hay sospechas, y los avisos
llevan `request_id`).

---

## 13. Costo de la instrumentación (observar no es gratis)

**(a) De punta a punta.** Dos binarios de la misma API (uno con el middleware de observabilidad —registro JSON redactado
y métricas— y otro sin él; ambos con la salida a `/dev/null`) contra el mismo Postgres, `GET /api/tareas?limite=10` con
token, 3 000 peticiones secuenciales por corrida (300 de calentamiento), 5 corridas **intercaladas** de cada uno:

```text
# Equipo: Apple M1 Pro, 10 nucleos, Go go1.26.5; API y Postgres (Docker) en la misma maquina; 3000 peticiones secuenciales por corrida, 300 de calentamiento, conexion keep-alive
corrida 1  CON  instrumentacion: media=509us p50=498us p95=617us p99=741us
corrida 1  SIN  instrumentacion: media=527us p50=500us p95=688us p99=999us
corrida 2  CON  instrumentacion: media=555us p50=524us p95=724us p99=1056us
corrida 2  SIN  instrumentacion: media=520us p50=508us p95=634us p99=727us
corrida 3  CON  instrumentacion: media=521us p50=508us p95=627us p99=732us
corrida 3  SIN  instrumentacion: media=513us p50=502us p95=603us p99=761us
corrida 4  CON  instrumentacion: media=538us p50=510us p95=696us p99=981us
corrida 4  SIN  instrumentacion: media=520us p50=504us p95=635us p99=789us
corrida 5  CON  instrumentacion: media=520us p50=506us p95=635us p99=804us
corrida 5  SIN  instrumentacion: media=511us p50=503us p95=601us p99=703us
```

| | media de las 5 medias | p50 típico |
| --- | --- | --- |
| **Con** instrumentación | 529 µs | ~509 µs |
| **Sin** instrumentación | 518 µs | ~503 µs |

Diferencia: **~11 µs en la media (≈ 2 %)**, del orden del ruido entre corridas (las medias «sin» oscilan 511–527 µs y las
«con» 509–555 µs). En una petición real que toca la base, **el costo es casi invisible**.

**(b) Aislado** (`go test -run xxx -bench CostoObservar -benchmem -count 5 ./internal/httpapi/`): una ruta que no hace
trabajo, con y sin el middleware. Aquí sí se ve el costo puro:

```text
cpu: Apple M1 Pro
BenchmarkCostoObservarSin-10    	  660271	      1742 ns/op	    2241 B/op	      21 allocs/op
BenchmarkCostoObservarSin-10    	  688400	      1804 ns/op	    2241 B/op	      21 allocs/op
BenchmarkCostoObservarSin-10    	  689457	      1750 ns/op	    2241 B/op	      21 allocs/op
BenchmarkCostoObservarSin-10    	  684110	      1779 ns/op	    2241 B/op	      21 allocs/op
BenchmarkCostoObservarSin-10    	  676645	      1758 ns/op	    2241 B/op	      21 allocs/op
BenchmarkCostoObservarCon-10    	  184921	      6527 ns/op	    3642 B/op	      78 allocs/op
BenchmarkCostoObservarCon-10    	  186999	      6510 ns/op	    3637 B/op	      78 allocs/op
BenchmarkCostoObservarCon-10    	  187890	      6538 ns/op	    3644 B/op	      78 allocs/op
BenchmarkCostoObservarCon-10    	  181119	      6535 ns/op	    3641 B/op	      78 allocs/op
BenchmarkCostoObservarCon-10    	  181276	      6642 ns/op	    3643 B/op	      78 allocs/op
```

| | ns/op (típico) | bytes/op | allocs/op |
| --- | --- | --- | --- |
| Sin | ~1 760 | 2 241 | 21 |
| Con | ~6 530 | 3 642 | 78 |

La instrumentación cuesta **≈ 4.8 µs y 57 asignaciones por petición** (sobre todo armar y escribir la línea JSON
redactada). No es gratis: frente a ~500 µs de una consulta con base es ≈ 1 %, pero a miles de peticiones por segundo por
réplica se nota en CPU y en el recolector de basura. Por eso los sondeos repetitivos van a `DEBUG` y las etiquetas de las
métricas son acotadas (cada serie extra también se paga en memoria y en el servidor de métricas).

---

## 14. Costo de bcrypt (10 vs. 12)

La API toma el costo de `BCRYPT_COSTO` (por omisión **12**; fuera de 4 a 31 no arranca; por debajo de 12 arranca con un
`slog.Warn`). El de Go por omisión (`bcrypt.DefaultCost`) es 10. Medición en esta máquina (`TestMedirCostoBcrypt`: 3
hashes de cada costo por corrida; se corrió 4 veces):

```text
=== RUN   TestMedirCostoBcrypt
    bcrypt_costo_test.go:57: MEDICION bcrypt costo=10 corrida=1 tiempo=93.760833ms
    bcrypt_costo_test.go:57: MEDICION bcrypt costo=10 corrida=2 tiempo=75.333542ms
    bcrypt_costo_test.go:57: MEDICION bcrypt costo=10 corrida=3 tiempo=75.357792ms
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=10 media=81.484055ms
    bcrypt_costo_test.go:57: MEDICION bcrypt costo=12 corrida=1 tiempo=311.0575ms
    bcrypt_costo_test.go:57: MEDICION bcrypt costo=12 corrida=2 tiempo=301.604916ms
    bcrypt_costo_test.go:57: MEDICION bcrypt costo=12 corrida=3 tiempo=300.762ms
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=12 media=304.474805ms
--- PASS: TestMedirCostoBcrypt (1.16s)
PASS
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth	1.569s
```

Medias de las otras tres corridas del mismo test:

```text
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=10 media=81.221667ms
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=12 media=301.727833ms
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=10 media=81.944722ms
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=12 media=301.2465ms
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=10 media=82.636819ms
    bcrypt_costo_test.go:60: MEDICION bcrypt costo=12 media=301.041264ms
```

| Costo | Tiempo de un hash (media de 3) | En las 4 corridas |
| --- | --- | --- |
| 10 (`DefaultCost`) | **≈ 81 ms** | 81.5, 81.2, 81.9, 82.6 ms |
| 12 (nuevo por omisión) | **≈ 302 ms** | 304.5, 301.7, 301.2, 301.0 ms |

Cada +1 de costo **duplica** el trabajo: 12 tarda ≈ **3.7×** lo que 10 (teóricamente 4×). En el laboratorio con Docker se
ve en el login: `"duracion_ms":303.6` para un `POST /api/auth/login` fallido (un bcrypt a costo 12, incluso para correos
inexistentes, por el hash ficticio contra la enumeración de usuarios). Un hash de costo 10 del paso 3 **sigue
verificándose** con un hasher de costo 12 (`TestBcryptHashesAntiguosSiguenVigentes`): el costo viaja dentro del hash. El
costo se elige midiendo: el más alto que el servidor aguante sin que el login se sienta lento. Las pruebas siguen usando
`bcrypt.MinCost` inyectado por parámetro.

---

## 15. `montar_laboratorio.sh` (de cero a verificado en un solo comando)

El script hace `down -v`, levanta, corre las pruebas de Go (falla si hay `SKIP`), `shasum -c`, la prueba de humo y,
nuevo, comprueba el **log** (JSON, patrón de ruta, `X-Request-ID` respetado, sin secretos), `/salud/vivo` y la
cardinalidad. Se corrió completo (exit 0). Fragmentos de la salida literal:

```text
== 1. Herramientas ==
== 2. Puertos libres (8080, 5432, 6379, 5173) ==
== 3. Levantando db + redis + api desde cero (se BORRAN los datos anteriores) ==
== 4. Semilla ==
== 5. Pruebas de Go (incluidas las de SQL real y Redis real) ==
  pruebas que pasaron: 339   saltadas: 0
== 6. Prueba de humo de los endpoints ==
== Salud ==
== /metrics (abierto solo en desarrollo; con METRICS_TOKEN pide credencial; si no, 404) ==
== Registro ==
== Login y usuario actual ==
== Rutas de tareas protegidas (sin token = 401) ==
== Usuario nuevo: sin tareas ==
== Crear (ids tomados de Location) ==
== Resumen (con cache) ==
== Leer y listar ==
== Aislamiento por usuario (IDOR/BOLA): B no puede tocar lo de A ==
== Actualizar y borrar ==
== Usuario de la semilla (solo si la base se inicializo con semilla.sql) ==
== Limite de tasa del login (429 al sexto intento fallido, con Retry-After) ==
== CORS ==
Resumen: 109 correctas, 0 fallidas
== 7. Observabilidad: el log de la API ==
  {"time":"2026-12-08T19:28:49.66450784Z","level":"WARN","msg":"peticion","request_id":"prueba-de-clase-123","metodo":"GET","ruta":"/api/tareas/{id}","estado":404,"duracion_ms":0.363,"bytes":69,"ip":"192.168.65.1","usuario_id":1}
  log verificado: JSON, patrón de ruta, X-Request-ID respetado, sin secretos
  /salud/vivo 200; /metrics sin etiquetas por id (cardinalidad 0)
[32mLaboratorio montado y verificado.[0m
```

El script conserva la detección de puertos con `{{.Ports}}` de Compose v5.

---

## 16. Tabla final: endpoint → código obtenido

Códigos observados en la prueba de humo (`probar_api.sh`, 109/109 en las dos corridas) y en las pruebas en vivo de este
documento.

| Endpoint | Caso | Código |
| --- | --- | --- |
| `GET /salud` | todo arriba | 200 |
| `GET /salud` | Redis detenido (degradado) | 200 (`cache:"error"`) |
| `GET /salud` | base detenida | 503 |
| `GET /salud` | base colgada (plazo 2 s) | 503 en 2.01 s |
| `GET /salud/vivo` | siempre, incluso sin base ni Redis | 200 |
| `GET /metrics` | desarrollo sin token | 200 |
| `GET /metrics` | con token mal o ausente (pruebas) | 401 |
| `GET /metrics` | producción sin token (pruebas) | 404 |
| `POST /api/auth/registro` | válido / correo repetido / inválido / JSON roto | 201 / 409 / 422 / 400 |
| `POST /api/auth/login` | correcto | 200 |
| `POST /api/auth/login` | contraseña mala o correo inexistente (intentos 1 a 5) | 401 |
| `POST /api/auth/login` | **intentos 6, 7 y 8 fallidos** | **429 + `Retry-After: 899`** |
| `POST /api/auth/login` | contraseña correcta con el correo bloqueado | 429 |
| `POST /api/auth/login` | JSON roto | 400 |
| `POST /api/auth/login` | base detenida | 500 |
| `GET /api/auth/yo` | con token / sin token / basura / firma alterada | 200 / 401 / 401 / 401 |
| `GET /api/tareas`, `/resumen`, `POST`, `GET/DELETE /{id}` | sin token | 401 |
| `GET /api/tareas` | con token | 200 |
| `GET /api/tareas?estado=cualquiera`, `orden=raro`, `pagina=0`, `limite=101`, `limite=abc` | filtros inválidos | 400 |
| `POST /api/tareas` | válido / título corto / JSON roto | 201 / 422 / 400 |
| `GET /api/tareas/resumen` | con y sin caché; tras escribir | 200 (valores correctos, caché invalidada) |
| `GET /api/tareas/{id}` | propia / inexistente / `abc` / de otro usuario | 200 / 404 / 400 / 404 |
| `PUT /api/tareas/{id}` | válido / inexistente / sin prioridad / de otro usuario | 200 / 404 / 422 / 404 |
| `PATCH /api/tareas/{id}` | válido / inexistente / título vacío / de otro usuario | 200 / 404 / 422 / 404 |
| `DELETE /api/tareas/{id}` | propia / repetida / de otro usuario | 204 / 404 / 404 |
| `OPTIONS /api/tareas` y `/api/auth/login` | preflight | 200 (sin `Expose-Headers`, ver §10) |
| Respuesta real con `Origin` | `Expose-Headers` | `Location, X-Request-Id, Retry-After` |

---

## 17. Decisiones y hallazgos para el guion de clase

1. **Ruta por patrón y cuándo leerla.** chi solo llena `RoutePattern()` **después** de enrutar; el middleware la lee en un
   `defer` al terminar. Error clásico: leerla al principio da siempre vacío. Una ruta que no existe sale como `sin_ruta`
   (constante, no la ruta cruda del atacante); un 401 del grupo protegido, como `/api/tareas/*`.
2. **`usuario_id` en el log** exige una «libreta» compartida en el contexto: el middleware de autenticación crea un
   contexto nuevo hacia adentro, pero el de afuera (el que escribe el log) no lo ve. Un puntero compartido lo resuelve.
3. **Todas las líneas de una petición comparten `request_id`**, también las de la capa de servicio (pasan `ctx` a
   `slog.*Context`). El `X-Request-ID` del cliente solo se acepta si es seguro (letras, dígitos, `.`, `_`, `-`, ≤128); si
   no, se genera uno (evita inflar el log o falsificar líneas).
4. **Redacción por nombre y por contenido**, en un `slog.Handler` envolvente: nombre de atributo (contrasena, password,
   token, authorization, secreto, hash, cookie, clave...), enmascarado de correos y limpieza de texto libre (hashes bcrypt,
   `Bearer ...`, JWT, correos dentro de mensajes de error).
5. **El panic** sale por `slog` (con pila, `request_id` y redactado), no por el Recoverer de chi (que imprime texto a `stderr`).
6. **Cubetas del histograma** declaradas y justificadas en `internal/observabilidad/metricas.go`. Los **métodos HTTP raros**
   se agrupan en `OTRO` (Go acepta cualquier palabra como método: sin esto, una etiqueta por cada rareza).
7. **`/metrics` cerrado por omisión.** Sin `ENTORNO=desarrollo` ni token, 404. Sin `ENTORNO` se asume `produccion`.
8. **`LOG_FORMATO`** (no estaba en el encargo): permite JSON en `desarrollo`. Hace falta porque el laboratorio necesita
   `/metrics` abierto (`ENTORNO=desarrollo`) **y** el JSON que piden los casos A y B de las autoverificaciones.
9. **El caso H de `ENTREGABLES_POR_SESION.md` (§6.2) no funciona con `OPTIONS`**: el preflight no lleva
   `Access-Control-Expose-Headers`; hay que comprobarlo con una petición real con `Origin` (§10). Conviene corregir ese
   documento.
10. **Límite de tasa:** ventana fija, `Retry-After` redondeado hacia arriba, clave = hash del correo + IP, fail-open si el
    contador falla, degradación Redis → memoria con aviso único. **No se lee `X-Forwarded-For`** (lo escribe el cliente y
    se falsifica); detrás de Render la IP es la del balanceador, así que en la práctica el límite funciona por correo.
11. **`render.yaml` usa `/salud/vivo`** como `healthCheckPath` (Render reinicia si falla; con `/salud` una base lenta
    provocaría reinicios en cadena). `compose.yaml` agrega un `healthcheck` de la API con `wget` a `/salud/vivo`.
12. **`/salud` con Redis caído sigue siendo 200** (decisión del paso 3, fijada por pruebas congeladas y esperada por el
    cliente: «API degradada»). El encargo decía «503 o `cache:"error"`»: se cumple la segunda.
13. **bcrypt a costo 12** (≈ 300 ms por hash aquí) hace visible por qué el login es lento a propósito y por qué importa el
    limitador: cada intento cuesta 300 ms de CPU (por eso el 429 se responde **antes** de comparar la contraseña).

---

## 18. Lo que NO se verificó

- **No se desplegó nada** (Render, Neon, Upstash): `DESPLIEGUE.md` §4 solo documenta el procedimiento. No se probó
  `/metrics` con `METRICS_TOKEN` real contra un Prometheus ni en la nube (el acceso con token se verificó con pruebas de
  unidad, 12 casos), ni `render.yaml` con su `generateValue`.
- **El cliente React no se ejecutó** contra esta API en un navegador: no se vio la cuenta regresiva del login ni el aviso
  con el `X-Request-ID`. Se comprobó lo que el cliente necesita (`Retry-After` entero en segundos y expuesto por CORS en la
  respuesta real; `X-Request-ID` en cada respuesta; el objeto `{estado,bd,cache}` de `/salud`).
- **La mitigación del resumen obsoleto** se probó con una réplica; con dos, la marca de una no la ve la otra (límite
  declarado en §12). No se probó con Redis con TLS (`rediss://`).
- **El costo de la instrumentación** se midió con un binario nativo contra Postgres en Docker en la misma máquina,
  secuencial y con una sola conexión; no es una prueba de carga concurrente ni con red real.
- `--scale api=2` se probó con un solo cliente (curl) desde la misma máquina: la IP de origen es la misma
  (`192.168.65.1`, la pasarela de Docker Desktop).
- No se probó `LOG_NIVEL=debug` en el contenedor (sí en pruebas: los sondeos salen en `DEBUG`).

