# Verificación del paso 3 (sesión 21): JWT, aislamiento por usuario y resumen con Redis

Este archivo reúne la **evidencia literal** de la verificación del paso 3 de la API de Tareas. Todo se
ejecutó el 8-dic-2026 en macOS (Darwin 25.5, arm64) con Go 1.26.5, Docker Compose v5.3.1,
`postgres:17-alpine` y `redis:7-alpine`. Las salidas están pegadas tal cual; solo se recortó el ruido de
la compilación de Docker (líneas `#NN ...`) y, cuando se dice, se filtró con `grep` (el filtro se muestra).
Los tiempos son de **una** máquina en **una** sesión: sirven para comparar entre sí, no como medida absoluta.

Índice: 1. TDD · 2. Formato y vet · 3. Levantar desde cero · 4. Esquema y semilla · 5. Pruebas de Go ·
6. Congelado de pruebas · 7. Prueba de humo (2 corridas) · 8. Degradación sin Redis · 9. Latencia de la caché ·
10. `--scale api=2` · 11. Configuración y arranque · 12. `montar_laboratorio.sh` · 13. Tabla endpoint → código ·
14. Hallazgos y cosas que conviene saber · 15. Lo que NO se verificó.

---

## 1. TDD: fase roja, congelado y fase verde

**Orden real del trabajo:** (1) se dejaron los *esqueletos* (firmas y tipos con cuerpos vacíos o que devuelven
`no implementado`, para que todo compile); (2) se escribieron las pruebas; (3) se corrieron y **fallaron**
(sin errores de compilación ni `panic`); (4) se congelaron con `shasum -a 256` en `PRUEBAS.sha256`; (5) se
implementó capa por capa, de abajo hacia arriba, **sin editar las pruebas** (salvo la excepción de §6).

Fase roja, primera corrida de todo el módulo con `DATABASE_URL_PRUEBAS` y `REDIS_URL_PRUEBAS` definidas
(`go test -count=1 -v ./...`, filtrada con `grep -E '^(--- FAIL|FAIL|ok)'`): 82 pruebas de nivel superior
fallaron (108 contando subpruebas), 31 pasaron (las del paso 2 que no dependían de lo nuevo) y los 7 paquetes
terminaron en `FAIL`:

```text
--- FAIL: TestBcryptHashearYComparar (0.00s)
--- FAIL: TestBcryptUsaSalDistintaCadaVez (0.00s)
--- FAIL: TestBcryptRespetaElCosteInyectado (0.00s)
--- FAIL: TestEmitirYValidarIdaYVuelta (0.00s)
--- FAIL: TestEmitirClaimsYAlgoritmo (0.00s)
--- FAIL: TestValidarTokenExpirado (0.00s)
--- FAIL: TestValidarRechazaTokensMalos (0.00s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth	0.358s
--- FAIL: TestResumenRedisGuardarYObtener (0.01s)
--- FAIL: TestResumenRedisTTLConfigurado (0.00s)
--- FAIL: TestResumenRedisExpiraDeVerdad (0.00s)
--- FAIL: TestResumenRedisCadaUsuarioTieneSuClave (0.00s)
--- FAIL: TestResumenRedisInvalidarSoloBorraAlUsuario (0.00s)
--- FAIL: TestResumenRedisValorCorruptoDaError (0.00s)
--- FAIL: TestResumenRedisGuardarExigeTTLPositivo (0.00s)
--- FAIL: TestResumenRedisInalcanzableDaErrorRapido (0.00s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache	1.161s
--- FAIL: TestCargarValoresPorOmision (0.00s)
--- FAIL: TestCargarValoresExplicitos (0.00s)
--- FAIL: TestCargarErroresClaros (0.00s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config	0.714s
--- FAIL: TestRegistroValidarCampoPorCampo (0.00s)
--- FAIL: TestRegistroValidarAcumulaTodosLosErrores (0.00s)
--- FAIL: TestNormalizarCorreo (0.00s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain	0.392s
--- FAIL: TestRegistro201 (0.00s)
--- FAIL: TestRegistro409CorreoRepetido (0.00s)
--- FAIL: TestRegistro422ValidacionPorCampo (0.00s)
--- FAIL: TestRegistro400JSONInvalido (0.00s)
--- FAIL: TestRegistroNoRequiereToken (0.00s)
--- FAIL: TestLogin200 (0.00s)
--- FAIL: TestLoginElTokenEmitidoSirveEnLasRutasProtegidas (0.00s)
--- FAIL: TestLogin401NoRevelaQueFallo (0.00s)
--- FAIL: TestLogin400JSONInvalido (0.00s)
--- FAIL: TestYo200 (0.00s)
--- FAIL: TestYo401ConTodasLasFormasDeNoAutenticado (0.00s)
--- FAIL: TestYoEsquemaBearerNoDistingueMayusculas (0.00s)
--- FAIL: TestYoTokenValidoDeUsuarioBorradoEs401 (0.00s)
--- FAIL: TestYoMetodoNoPermitido (0.00s)
--- FAIL: TestMiddlewareAutenticacionPoneElUsuarioEnElContexto (0.00s)
--- FAIL: TestMiddlewareAutenticacionBloqueaSinLlamarAlHandler (0.00s)
--- FAIL: TestMiddlewareIgnoraCabecerasQueIntentanSuplantarAlUsuario (0.00s)
--- FAIL: TestPreflightCORSNoPideToken (0.00s)
--- FAIL: TestSaludConSondasTodasBien (0.00s)
--- FAIL: TestSaludConRedisCaidoSigueEn200PeroLoDice (0.00s)
--- FAIL: TestSaludConBaseDeDatosCaidaEs503 (0.00s)
--- FAIL: TestSaludUnaSondaColgadaNoCuelgaLaRespuesta (0.00s)
--- FAIL: TestSalud (0.00s)
--- FAIL: TestMiddlewareRequestID (0.00s)
--- FAIL: TestCORSYPreflight (0.00s)
--- FAIL: TestCrearTareaPOST (0.00s)
--- FAIL: TestObtenerTareaGET (0.00s)
--- FAIL: TestListarTareasFiltrosOrdenPaginacion (0.00s)
--- FAIL: TestActualizarPUT (0.00s)
--- FAIL: TestActualizarParcialPATCH (0.00s)
--- FAIL: TestEliminarDELETE (0.00s)
--- FAIL: TestTodasLasRutasDeTareasExigenToken (0.00s)
--- FAIL: TestSaludYAuthPublicasNoExigenToken (0.00s)
--- FAIL: TestAislamientoPorUsuarioHTTP (0.00s)
--- FAIL: TestListaYResumenSoloMuestranLoPropio (0.00s)
--- FAIL: TestSuplantarAlUsuarioPorCabeceraOParametroNoFunciona (0.00s)
--- FAIL: TestCrearAsignaLaTareaAlUsuarioDelTokenIgnorandoElCuerpo (0.00s)
--- FAIL: TestResumenContadoresYForma (0.00s)
--- FAIL: TestResumenDeUsuarioSinTareasEsCeros (0.00s)
--- FAIL: TestResumenNoSeConfundeConLaRutaConId (0.00s)
--- FAIL: TestExpirarElTokenCortaElAccesoATareas (0.00s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi	2.062s
--- FAIL: TestAislamientoPorUsuarioEnTodasLasOperaciones (0.05s)
--- FAIL: TestListarYContarSoloTareasDelUsuario (0.03s)
--- FAIL: TestResumenContadoresYVencidas (0.03s)
--- FAIL: TestUsuarioRepoCrearYBuscar (0.02s)
--- FAIL: TestUsuarioRepoCorreoDuplicadoEsErrDuplicado (0.02s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository	1.819s
--- FAIL: TestRegistrarCreaUsuarioConHashBcrypt (0.00s)
--- FAIL: TestRegistrarValidaYNoGuarda (0.00s)
--- FAIL: TestRegistrarCorreoRepetidoEsDuplicado (0.00s)
--- FAIL: TestIniciarSesionCorrecto (0.00s)
--- FAIL: TestIniciarSesionCredencialesMalasNoRevelanQueFallo (0.00s)
--- FAIL: TestIniciarSesionSiempreHaceUnaComparacionBcrypt (0.00s)
--- FAIL: TestIniciarSesionUsuarioSinHashValidoNoEntra (0.00s)
--- FAIL: TestIniciarSesionCamposVaciosSonCredencialesInvalidas (0.00s)
--- FAIL: TestUsuarioActual (0.00s)
--- FAIL: TestValidarToken (0.00s)
--- FAIL: TestNuevoAuthServicePropagaFalloDelHasher (0.00s)
--- FAIL: TestResumenFallaEnCacheLuegoAcierta (0.00s)
--- FAIL: TestResumenDegradaSiRedisFalla (0.00s)
--- FAIL: TestEscriturasInvalidanLaCacheDelUsuario (0.00s)
--- FAIL: TestFalloAlInvalidarNoRompeLaEscritura (0.00s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service	1.748s
```

Ejemplos de fallos de esa corrida (valores concretos esperados vs. obtenidos; salida literal, sin duplicados):

```text
aislamiento_repo_test.go:183: resumen de A: obtenido {Total:0 Pendientes:0 Completadas:0 Vencidas:0}, esperado {Total:6 Pendientes:4 Completadas:2 Vencidas:1}
aislamiento_repo_test.go:208: Crear fallo: no implementado
aislamiento_repo_test.go:241: no implementado
aislamiento_repo_test.go:32: Obtener ajena: se esperaba ErrNoEncontrado, se obtuvo <nil>
aislamiento_repo_test.go:35: Actualizar ajena: se esperaba ErrNoEncontrado, se obtuvo <nil>
aislamiento_repo_test.go:38: Eliminar ajena: se esperaba ErrNoEncontrado, se obtuvo <nil>
aislamiento_repo_test.go:44: la tarea de A debe seguir existiendo: recurso no encontrado
aislamiento_repo_test.go:75: A: total esperado 3 con 2 filas en la pagina; obtenido total=5 filas=2
auth_service_test.go:103: Registrar fallo: no implementado
auth_service_test.go:127: se esperaba ErroresValidacion, se obtuvo *errors.errorString (no implementado)
auth_service_test.go:141: no implementado
auth_service_test.go:168: IniciarSesion fallo: no implementado
auth_service_test.go:190: contrasena mala: se esperaba ErrCredencialesInvalidas, se obtuvo no implementado
auth_service_test.go:216: contrasena mala: se esperaba exactamente 1 comparacion bcrypt, hubo 0
auth_service_test.go:216: correo inexistente: se esperaba exactamente 1 comparacion bcrypt, hubo 0
auth_service_test.go:216: credenciales ok: se esperaba exactamente 1 comparacion bcrypt, hubo 0
auth_service_test.go:227: se esperaba ErrCredencialesInvalidas, se obtuvo no implementado
auth_service_test.go:245: {Correo: Contrasena:x}: se esperaba ErrCredencialesInvalidas, se obtuvo no implementado
auth_service_test.go:245: {Correo: Contrasena:}: se esperaba ErrCredencialesInvalidas, se obtuvo no implementado
auth_service_test.go:245: {Correo:ana@ung.mx Contrasena:}: se esperaba ErrCredencialesInvalidas, se obtuvo no implementado
auth_service_test.go:256: usuario actual inesperado: {ID:0 Nombre: Correo: HashContrasena: Creada:0001-01-01 00:00:00 +0000 UTC} err=no implementado
auth_service_test.go:270: ValidarToken: id=0 err=no implementado
auth_service_test.go:280: si el hasher no puede preparar el hash ficticio, el constructor debe devolver el error
resumen_cache_test.go:117: tras el fallo se esperaba 1 lectura de BD y 1 guardado; BD=1 guardados=0
resumen_cache_test.go:186: el fallo debe registrarse como WARN con la causa; log: ""
resumen_cache_test.go:224: la cache del usuario que escribio debe invalidarse
resumen_cache_test.go:272: el fallo de invalidacion debe registrarse; log: ""
```

Honestidad sobre la fase roja: parte de los fallos de servicio/autenticación dicen `no implementado` porque el
esqueleto devolvía ese error (la prueba falla porque no recibe lo esperado, pero no es una aserción numérica).
Las pruebas de **aislamiento de repositorio** sí fallaron por aserción pura contra SQL real
(`Obtener ajena: se esperaba ErrNoEncontrado, se obtuvo <nil>`; `total esperado 3 ... obtenido total=5`).
Además, las pruebas de migración (`TestMigracion2*`), `TestCrearConUsuarioInexistenteFalla` y
`TestBorrarUsuarioBorraSusTareasEnCascada` **nacieron verdes**: la migración SQL se escribió antes que sus
pruebas, así que no hubo fase roja para ellas.

Para que la capa HTTP se viera en rojo contra servicios **reales** (no contra el esqueleto de `AuthService`),
se implementaron primero domain, config, auth, cache, service y repository y se corrió solo `internal/httpapi`
antes de escribir los manejadores: 31 pruebas de nivel superior fallaron y 11 pasaron.

```text
--- FAIL: TestRegistro201 (0.01s)
--- FAIL: TestRegistro409CorreoRepetido (0.01s)
--- FAIL: TestRegistro422ValidacionPorCampo (0.01s)
--- FAIL: TestRegistro400JSONInvalido (0.01s)
--- PASS: TestRegistroNoRequiereToken (0.01s)
--- FAIL: TestLogin200 (0.01s)
--- FAIL: TestLoginElTokenEmitidoSirveEnLasRutasProtegidas (0.01s)
--- FAIL: TestLogin401NoRevelaQueFallo (0.01s)
--- FAIL: TestLogin400JSONInvalido (0.01s)
--- FAIL: TestYo200 (0.01s)
--- FAIL: TestYo401ConTodasLasFormasDeNoAutenticado (0.01s)
--- FAIL: TestYoEsquemaBearerNoDistingueMayusculas (0.01s)
--- FAIL: TestYoTokenValidoDeUsuarioBorradoEs401 (0.01s)
--- FAIL: TestYoMetodoNoPermitido (0.01s)
--- FAIL: TestMiddlewareAutenticacionPoneElUsuarioEnElContexto (0.00s)
--- FAIL: TestMiddlewareAutenticacionBloqueaSinLlamarAlHandler (0.00s)
--- FAIL: TestMiddlewareIgnoraCabecerasQueIntentanSuplantarAlUsuario (0.00s)
--- PASS: TestUsuarioIDDesdeContextoUsaClaveDeTipoPropio (0.00s)
--- PASS: TestPreflightCORSNoPideToken (0.01s)
--- FAIL: TestSaludConSondasTodasBien (0.01s)
--- FAIL: TestSaludConRedisCaidoSigueEn200PeroLoDice (0.01s)
--- FAIL: TestSaludConBaseDeDatosCaidaEs503 (0.01s)
--- FAIL: TestSaludUnaSondaColgadaNoCuelgaLaRespuesta (0.01s)
--- PASS: TestSalud (0.01s)
--- PASS: TestMiddlewareRequestID (0.01s)
--- PASS: TestCORSYPreflight (0.01s)
--- PASS: TestCrearTareaPOST (0.01s)
--- FAIL: TestObtenerTareaGET (0.01s)
--- FAIL: TestListarTareasFiltrosOrdenPaginacion (0.01s)
--- FAIL: TestActualizarPUT (0.01s)
--- FAIL: TestActualizarParcialPATCH (0.01s)
--- FAIL: TestEliminarDELETE (0.01s)
--- FAIL: TestTodasLasRutasDeTareasExigenToken (0.01s)
--- PASS: TestSaludYAuthPublicasNoExigenToken (0.01s)
--- FAIL: TestAislamientoPorUsuarioHTTP (0.01s)
--- FAIL: TestListaYResumenSoloMuestranLoPropio (0.01s)
--- FAIL: TestSuplantarAlUsuarioPorCabeceraOParametroNoFunciona (0.01s)
--- FAIL: TestCrearAsignaLaTareaAlUsuarioDelTokenIgnorandoElCuerpo (0.01s)
--- PASS: TestResumenContadoresYForma (0.01s)
--- PASS: TestResumenDeUsuarioSinTareasEsCeros (0.01s)
--- PASS: TestResumenNoSeConfundeConLaRutaConId (0.01s)
--- FAIL: TestExpirarElTokenCortaElAccesoATareas (0.01s)
FAIL	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi	0.687s
```

Fase verde: ver §5 (255/255, 0 saltadas).

---

## 2. Formato y análisis estático

```text
$ gofmt -l .
(sin salida: ningun archivo por formatear)
$ go vet ./...
(sin salida: limpio)
```

---

## 3. Levantar desde cero (postgres + redis + api)

```text
$ docker compose down -v && docker compose up -d --build
 Container api-api-1 Stopping 
 Container api-api-1 Stopped 
 Container api-api-1 Removing 
 Container api-api-1 Removed 
 Container api-redis-1 Stopping 
 Container api-db-1 Stopping 
 Container api-db-1 Stopped 
 Container api-db-1 Removing 
 Container api-db-1 Removed 
 Container api-redis-1 Stopped 
 Container api-redis-1 Removing 
 Container api-redis-1 Removed 
 Network api_default Removing 
 Volume api_pgdata Removing 
 Volume api_pgdata Removed 
 Network api_default Removed 
 Image api-api Building 
















 Image api-api Built 
 Network api_default Creating 
 Network api_default Created 
 Volume api_pgdata Creating 
 Volume api_pgdata Created 
 Container api-db-1 Creating 
 Container api-redis-1 Creating 
 Container api-db-1 Created 
 Container api-redis-1 Created 
 Container api-api-1 Creating 
 Container api-api-1 Created 
 Container api-redis-1 Starting 
 Container api-db-1 Starting 
 Container api-db-1 Started 
 Container api-redis-1 Started 
 Container api-redis-1 Waiting 
 Container api-db-1 Waiting 
 Container api-redis-1 Healthy 
 Container api-db-1 Healthy 
 Container api-api-1 Starting 
 Container api-api-1 Started 

$ docker compose ps
NAME          IMAGE                STATUS                   PORTS
api-api-1     api-api              Up 4 seconds             0.0.0.0:8080->8080/tcp, [::]:8080->8080/tcp
api-db-1      postgres:17-alpine   Up 9 seconds (healthy)   0.0.0.0:5432->5432/tcp, [::]:5432->5432/tcp
api-redis-1   redis:7-alpine       Up 9 seconds (healthy)   0.0.0.0:6379->6379/tcp, [::]:6379->6379/tcp

$ docker compose logs api
api-1  | 2026/12/08 19:00:48 INFO cache Redis conectada ttl_resumen=1m0s
api-1  | 2026/12/08 19:00:48 INFO servidor HTTP escuchando puerto=8080
```

---

## 4. Esquema y semilla (los aplica Postgres en el primer arranque del volumen vacío)

```text
$ docker exec api-db-1 psql ... CREATE DATABASE pruebas
CREATE DATABASE

$ psql: tablas, usuarios y tareas por usuario (migraciones + semilla aplicadas por initdb)
         List of relations
 Schema |   Name   | Type  | Owner  
--------+----------+-------+--------
 public | tareas   | table | tareas
 public | usuarios | table | tareas
(2 rows)

 id |        nombre        |   correo    | prefijo_hash 
----+----------------------+-------------+--------------
  1 | Usuario Demostración | demo@ung.mx | $2a$10$
  2 | Otro Usuario         | otro@ung.mx | $2a$10$
(2 rows)

 usuario_id | count 
------------+-------
          1 |    25
          2 |     2
(2 rows)
```

Recordatorio para el aula: los archivos de `docker-entrypoint-initdb.d` **solo corren con el volumen vacío**;
si ya existía el volumen del paso 2, hay que hacer `docker compose down -v`.

---

## 5. Pruebas de Go con SQL real y Redis real

Variables definidas (sin ellas, las pruebas de repositorio y de caché se **saltan** y `go test` igual imprime `ok`):

```text
export DATABASE_URL_PRUEBAS="postgres://tareas:tareas@127.0.0.1:5432/pruebas?sslmode=disable"
export REDIS_URL_PRUEBAS="redis://127.0.0.1:6379/1"
$ go test -count=1 -v ./...
```

Salida filtrada con `grep -E '^\s*--- (PASS|FAIL|SKIP)|^(ok|FAIL|\?)\s'` (línea literal de cada prueba y
subprueba, más la línea de cada paquete; se omiten solo las líneas `=== RUN` y los mensajes de log):

```text
?   	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/cmd/api	[no test files]
--- PASS: TestBcryptHashearYComparar (0.01s)
--- PASS: TestBcryptUsaSalDistintaCadaVez (0.01s)
--- PASS: TestBcryptRespetaElCosteInyectado (0.09s)
--- PASS: TestBcryptContrasenaDemasiadoLargaDaError (0.00s)
--- PASS: TestBcryptCompararConHashInvalido (0.00s)
--- PASS: TestEmitirYValidarIdaYVuelta (0.00s)
--- PASS: TestEmitirClaimsYAlgoritmo (0.00s)
--- PASS: TestValidarTokenExpirado (0.00s)
--- PASS: TestValidarRechazaTokensMalos (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/cadena_vacia (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/basura (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/dos_partes (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/algoritmo_HS512 (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/cuerpo_manipulado (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/sub_no_numerico (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/sub_cero (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/sub_negativo (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/firma_de_otro_secreto (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/alg_none_sin_firma (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/sin_exp (0.00s)
    --- PASS: TestValidarRechazaTokensMalos/sin_sub (0.00s)
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/auth	0.659s
--- PASS: TestResumenRedisGuardarYObtener (0.01s)
--- PASS: TestResumenRedisFalloDeCacheEsAusenciaSinError (0.01s)
--- PASS: TestResumenRedisTTLConfigurado (0.00s)
--- PASS: TestResumenRedisExpiraDeVerdad (0.41s)
--- PASS: TestResumenRedisCadaUsuarioTieneSuClave (0.00s)
--- PASS: TestResumenRedisInvalidarSoloBorraAlUsuario (0.00s)
--- PASS: TestResumenRedisValorCorruptoDaError (0.00s)
--- PASS: TestResumenRedisSonda (0.01s)
--- PASS: TestResumenRedisGuardarExigeTTLPositivo (0.00s)
--- PASS: TestResumenRedisInalcanzableDaErrorRapido (0.00s)
--- PASS: TestAbrirRedisURLInvalida (0.00s)
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/cache	1.193s
--- PASS: TestCargarValoresPorOmision (0.00s)
--- PASS: TestCargarValoresExplicitos (0.00s)
--- PASS: TestCargarErroresClaros (0.00s)
    --- PASS: TestCargarErroresClaros/falta_JWT_SECRETO (0.00s)
    --- PASS: TestCargarErroresClaros/JWT_SECRETO_demasiado_corto (0.00s)
    --- PASS: TestCargarErroresClaros/falta_DATABASE_URL (0.00s)
    --- PASS: TestCargarErroresClaros/JWT_DURACION_ilegible (0.00s)
    --- PASS: TestCargarErroresClaros/JWT_DURACION_cero (0.00s)
    --- PASS: TestCargarErroresClaros/JWT_DURACION_negativa (0.00s)
    --- PASS: TestCargarErroresClaros/RESUMEN_TTL_ilegible (0.00s)
    --- PASS: TestCargarErroresClaros/RESUMEN_TTL_cero (0.00s)
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/config	1.024s
--- PASS: TestTareaValidar (0.00s)
    --- PASS: TestTareaValidar/valida_minima_con_vence_nulo (0.00s)
    --- PASS: TestTareaValidar/valida_titulo_de_3_caracteres_tras_recortar_espacios (0.00s)
    --- PASS: TestTareaValidar/valida_titulo_de_exactamente_120_caracteres (0.00s)
    --- PASS: TestTareaValidar/valida_titulo_de_120_runas_con_acentos (0.00s)
    --- PASS: TestTareaValidar/valida_descripcion_de_exactamente_2000_caracteres (0.00s)
    --- PASS: TestTareaValidar/invalida_titulo_vacio (0.00s)
    --- PASS: TestTareaValidar/invalida_titulo_solo_espacios (0.00s)
    --- PASS: TestTareaValidar/invalida_titulo_de_2_caracteres (0.00s)
    --- PASS: TestTareaValidar/invalida_titulo_de_2_caracteres_tras_recortar_espacios (0.00s)
    --- PASS: TestTareaValidar/invalida_titulo_de_121_caracteres (0.00s)
    --- PASS: TestTareaValidar/invalida_descripcion_de_2001_caracteres (0.00s)
    --- PASS: TestTareaValidar/invalida_prioridad_desconocida (0.00s)
    --- PASS: TestTareaValidar/invalida_prioridad_vacia (0.00s)
    --- PASS: TestTareaValidar/invalida_fecha_con_formato_incorrecto (0.00s)
    --- PASS: TestTareaValidar/invalida_fecha_inexistente_en_calendario (0.00s)
    --- PASS: TestTareaValidar/invalida_fecha_cadena_vacia (0.00s)
--- PASS: TestTareaValidarMultiplesCampos (0.00s)
--- PASS: TestRegistroValidoNoDaError (0.00s)
--- PASS: TestRegistroValidarCampoPorCampo (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/nombre_vacio (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/nombre_solo_espacios (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/nombre_demasiado_largo (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/correo_vacio (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/correo_sin_arroba (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/correo_sin_dominio (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/correo_sin_punto_en_el_dominio (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/correo_con_espacios (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/correo_con_nombre_visible (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/contrasena_vacia (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/contrasena_de_7_caracteres (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/contrasena_de_7_caracteres_multibyte (0.00s)
    --- PASS: TestRegistroValidarCampoPorCampo/contrasena_de_73_bytes_(limite_de_bcrypt) (0.00s)
--- PASS: TestRegistroValidarLimitesAceptados (0.00s)
    --- PASS: TestRegistroValidarLimitesAceptados/contrasena_de_exactamente_8_caracteres (0.00s)
    --- PASS: TestRegistroValidarLimitesAceptados/contrasena_de_8_caracteres_multibyte (0.00s)
    --- PASS: TestRegistroValidarLimitesAceptados/contrasena_de_exactamente_72_bytes (0.00s)
--- PASS: TestRegistroValidarAcumulaTodosLosErrores (0.00s)
--- PASS: TestNormalizarCorreo (0.00s)
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain	1.331s
--- PASS: TestRegistro201 (0.01s)
--- PASS: TestRegistro409CorreoRepetido (0.01s)
--- PASS: TestRegistro422ValidacionPorCampo (0.01s)
--- PASS: TestRegistro400JSONInvalido (0.01s)
--- PASS: TestRegistroNoRequiereToken (0.01s)
--- PASS: TestLogin200 (0.01s)
--- PASS: TestLoginElTokenEmitidoSirveEnLasRutasProtegidas (0.01s)
--- PASS: TestLogin401NoRevelaQueFallo (0.01s)
--- PASS: TestLogin400JSONInvalido (0.01s)
--- PASS: TestYo200 (0.01s)
--- PASS: TestYo401ConTodasLasFormasDeNoAutenticado (0.01s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/sin_cabecera (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/Bearer_sin_token (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/token_basura (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/firma_alterada (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/firmado_con_otro_secreto (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/Bearer_con_token_vacio (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/esquema_Basic (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/token_sin_esquema (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/token_mal_formado (0.00s)
    --- PASS: TestYo401ConTodasLasFormasDeNoAutenticado/token_expirado (0.00s)
--- PASS: TestYoEsquemaBearerNoDistingueMayusculas (0.01s)
--- PASS: TestYoTokenValidoDeUsuarioBorradoEs401 (0.01s)
--- PASS: TestYoMetodoNoPermitido (0.01s)
--- PASS: TestMiddlewareAutenticacionPoneElUsuarioEnElContexto (0.00s)
--- PASS: TestMiddlewareAutenticacionBloqueaSinLlamarAlHandler (0.00s)
--- PASS: TestMiddlewareIgnoraCabecerasQueIntentanSuplantarAlUsuario (0.00s)
--- PASS: TestUsuarioIDDesdeContextoUsaClaveDeTipoPropio (0.00s)
--- PASS: TestPreflightCORSNoPideToken (0.01s)
--- PASS: TestSaludConSondasTodasBien (0.01s)
--- PASS: TestSaludConRedisCaidoSigueEn200PeroLoDice (0.01s)
--- PASS: TestSaludConBaseDeDatosCaidaEs503 (0.01s)
--- PASS: TestSaludUnaSondaColgadaNoCuelgaLaRespuesta (1.01s)
--- PASS: TestSalud (0.01s)
--- PASS: TestMiddlewareRequestID (0.01s)
--- PASS: TestCORSYPreflight (0.01s)
--- PASS: TestCrearTareaPOST (0.01s)
--- PASS: TestObtenerTareaGET (0.01s)
--- PASS: TestListarTareasFiltrosOrdenPaginacion (0.01s)
--- PASS: TestActualizarPUT (0.01s)
--- PASS: TestActualizarParcialPATCH (0.01s)
--- PASS: TestEliminarDELETE (0.01s)
--- PASS: TestTodasLasRutasDeTareasExigenToken (0.01s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_sin_cabecera (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_Bearer_sin_token (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_Bearer_con_token_vacio (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_token_sin_esquema (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_token_mal_formado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_esquema_Basic (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_token_basura (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_firma_alterada (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_firmado_con_otro_secreto (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas_/_token_expirado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_firmado_con_otro_secreto (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_Bearer_sin_token (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_esquema_Basic (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_token_expirado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_sin_cabecera (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_Bearer_con_token_vacio (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_token_sin_esquema (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_token_basura (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_token_mal_formado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/POST_/api/tareas_/_firma_alterada (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_sin_cabecera (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_Bearer_sin_token (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_Bearer_con_token_vacio (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_esquema_Basic (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_token_sin_esquema (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_token_mal_formado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_firma_alterada (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_token_expirado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_token_basura (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/resumen_/_firmado_con_otro_secreto (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_sin_cabecera (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_Bearer_sin_token (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_Bearer_con_token_vacio (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_token_basura (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_firmado_con_otro_secreto (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_esquema_Basic (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_token_sin_esquema (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_token_mal_formado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_firma_alterada (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/GET_/api/tareas/1_/_token_expirado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_token_sin_esquema (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_token_basura (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_token_mal_formado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_sin_cabecera (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_Bearer_sin_token (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_firma_alterada (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_firmado_con_otro_secreto (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_token_expirado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_Bearer_con_token_vacio (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PUT_/api/tareas/1_/_esquema_Basic (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_firmado_con_otro_secreto (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_sin_cabecera (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_Bearer_con_token_vacio (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_esquema_Basic (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_token_sin_esquema (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_token_basura (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_token_expirado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_Bearer_sin_token (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_token_mal_formado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/PATCH_/api/tareas/1_/_firma_alterada (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_sin_cabecera (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_Bearer_sin_token (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_token_sin_esquema (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_token_basura (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_firmado_con_otro_secreto (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_Bearer_con_token_vacio (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_esquema_Basic (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_token_mal_formado (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_firma_alterada (0.00s)
    --- PASS: TestTodasLasRutasDeTareasExigenToken/DELETE_/api/tareas/1_/_token_expirado (0.00s)
--- PASS: TestSaludYAuthPublicasNoExigenToken (0.01s)
--- PASS: TestAislamientoPorUsuarioHTTP (0.01s)
    --- PASS: TestAislamientoPorUsuarioHTTP/GET (0.00s)
    --- PASS: TestAislamientoPorUsuarioHTTP/PUT (0.00s)
    --- PASS: TestAislamientoPorUsuarioHTTP/PATCH (0.00s)
    --- PASS: TestAislamientoPorUsuarioHTTP/DELETE (0.00s)
--- PASS: TestListaYResumenSoloMuestranLoPropio (0.01s)
--- PASS: TestSuplantarAlUsuarioPorCabeceraOParametroNoFunciona (0.01s)
--- PASS: TestCrearAsignaLaTareaAlUsuarioDelTokenIgnorandoElCuerpo (0.01s)
--- PASS: TestResumenContadoresYForma (0.01s)
--- PASS: TestResumenDeUsuarioSinTareasEsCeros (0.01s)
--- PASS: TestResumenNoSeConfundeConLaRutaConId (0.01s)
--- PASS: TestExpirarElTokenCortaElAccesoATareas (0.01s)
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/httpapi	2.988s
--- PASS: TestAislamientoPorUsuarioEnTodasLasOperaciones (0.05s)
--- PASS: TestListarYContarSoloTareasDelUsuario (0.03s)
--- PASS: TestCrearConUsuarioInexistenteFalla (0.02s)
--- PASS: TestBorrarUsuarioBorraSusTareasEnCascada (0.03s)
--- PASS: TestResumenContadoresYVencidas (0.03s)
--- PASS: TestUsuarioRepoCrearYBuscar (0.02s)
--- PASS: TestUsuarioRepoCorreoDuplicadoEsErrDuplicado (0.02s)
--- PASS: TestMigracion2ConservaTareasPreexistentesAsignandolasAUnUsuarioHuerfano (0.04s)
--- PASS: TestMigracion2EnBaseVaciaNoCreaUsuarios (0.02s)
--- PASS: TestMigracion2DownYDeNuevoUp (0.03s)
--- PASS: TestRepoPGCRUD (0.02s)
--- PASS: TestRepoPGListarFiltrosOrdenYPaginacion (0.02s)
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/repository	2.412s
--- PASS: TestRegistrarCreaUsuarioConHashBcrypt (0.00s)
--- PASS: TestRegistrarValidaYNoGuarda (0.00s)
--- PASS: TestRegistrarCorreoRepetidoEsDuplicado (0.00s)
--- PASS: TestRegistrarPropagaErroresInesperadosDelRepositorio (0.00s)
--- PASS: TestIniciarSesionCorrecto (0.00s)
--- PASS: TestIniciarSesionCredencialesMalasNoRevelanQueFallo (0.00s)
--- PASS: TestIniciarSesionSiempreHaceUnaComparacionBcrypt (0.01s)
--- PASS: TestIniciarSesionUsuarioSinHashValidoNoEntra (0.00s)
--- PASS: TestIniciarSesionErrorDeBaseDeDatosNoSeDisfrazaDeCredencialesMalas (0.00s)
--- PASS: TestIniciarSesionCamposVaciosSonCredencialesInvalidas (0.00s)
--- PASS: TestUsuarioActual (0.00s)
--- PASS: TestValidarToken (0.00s)
--- PASS: TestNuevoAuthServicePropagaFalloDelHasher (0.00s)
--- PASS: TestResumenSinCacheLeeSiempreDelRepositorio (0.00s)
--- PASS: TestResumenFallaEnCacheLuegoAcierta (0.00s)
--- PASS: TestResumenLaCacheEsPorUsuario (0.00s)
--- PASS: TestResumenDegradaSiRedisFalla (0.00s)
    --- PASS: TestResumenDegradaSiRedisFalla/falla_la_lectura (0.00s)
    --- PASS: TestResumenDegradaSiRedisFalla/falla_la_escritura (0.00s)
--- PASS: TestEscriturasInvalidanLaCacheDelUsuario (0.00s)
    --- PASS: TestEscriturasInvalidanLaCacheDelUsuario/ActualizarParcial (0.00s)
    --- PASS: TestEscriturasInvalidanLaCacheDelUsuario/Eliminar (0.00s)
    --- PASS: TestEscriturasInvalidanLaCacheDelUsuario/Crear (0.00s)
    --- PASS: TestEscriturasInvalidanLaCacheDelUsuario/Actualizar (0.00s)
--- PASS: TestEscrituraFallidaNoInvalida (0.00s)
--- PASS: TestFalloAlInvalidarNoRompeLaEscritura (0.00s)
--- PASS: TestElServicioPasaElUsuarioAlRepositorioEnTodasLasOperaciones (0.00s)
--- PASS: TestAislamientoEntreUsuariosEnElServicio (0.00s)
--- PASS: TestCrearPonePrioridadMediaPorDefecto (0.00s)
--- PASS: TestCrearRechazaDatosInvalidos (0.00s)
--- PASS: TestListarAplicaFiltrosOrdenYPaginacion (0.00s)
--- PASS: TestObtenerNoEncontrado (0.00s)
--- PASS: TestActualizarCompleto (0.00s)
--- PASS: TestActualizarParcialNoBorraCamposAusentesYDistinguirNull (0.00s)
--- PASS: TestEliminar (0.00s)
ok  	github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/service	2.410s
```

Conteo exacto (`go test -json`, contado con un script corto):

```text
paquete  pruebas_de_nivel_superior  con_subpruebas  acciones
domain         7                  39   fail=0 skip=0
config         3                  11   fail=0 skip=0
auth           9                  21   fail=0 skip=0
cache         11                  11   fail=0 skip=0
service       29                  35   fail=0 skip=0
repository    12                  12   fail=0 skip=0
httpapi       42                 126   fail=0 skip=0
TOTAL        113                 255
```

- **113 pruebas de nivel superior, 255 contando subpruebas, 0 fallidas, 0 saltadas.**
- **Con SQL real (Postgres 17):** las 12 de `internal/repository` (`0 SKIP`, aparecen con `--- PASS` en la lista).
- **Con Redis real:** 8 de `internal/cache` (`TestResumenRedisGuardarYObtener`, `...FalloDeCacheEsAusenciaSinError`,
  `...TTLConfigurado`, `...ExpiraDeVerdad`, `...CadaUsuarioTieneSuClave`, `...InvalidarSoloBorraAlUsuario`,
  `...ValorCorruptoDaError`, `...Sonda`). Las otras 3 de `cache` (TTL positivo, Redis inalcanzable da error
  rápido, URL inválida) no necesitan Redis.
- El resto corre en memoria (dobles de **puertos**; JWT y bcrypt son reales, bcrypt con `MinCost` inyectado por parámetro).

---

## 6. Congelado de las pruebas (`shasum -c`)

```text
$ shasum -a 256 -c PRUEBAS.sha256
internal/auth/bcrypt_test.go: OK
internal/auth/jwt_test.go: OK
internal/cache/resumen_redis_test.go: OK
internal/config/config_test.go: OK
internal/domain/tarea_test.go: OK
internal/domain/usuario_test.go: OK
internal/httpapi/auth_handler_test.go: OK
internal/httpapi/entorno_test.go: OK
internal/httpapi/salud_test.go: OK
internal/httpapi/tareas_handler_test.go: OK
internal/httpapi/tareas_seguridad_test.go: OK
internal/repository/aislamiento_repo_test.go: OK
internal/repository/tarea_repo_test.go: OK
internal/service/auth_service_test.go: OK
internal/service/resumen_cache_test.go: OK
internal/service/tarea_service_test.go: OK
```

**Una excepción, dicha sin adornos:** `internal/httpapi/auth_handler_test.go` se corrigió **una vez**, después
del congelado inicial y antes de implementar los manejadores HTTP. La prueba «firma alterada» cambiaba el
*último* carácter de la firma del JWT; en base64url ese carácter solo aporta 4 bits útiles, y alterar los 2 bits
sobrantes decodifica a los mismos bytes, así que el token «alterado» seguía siendo válido y el servidor lo
aceptaba. Era un defecto de la prueba, no del servidor: ahora altera el *primer* carácter de la firma (con un
comentario que explica el porqué). Se volvió a congelar `PRUEBAS.sha256`. Ninguna otra prueba se tocó tras el congelado.

Nota: `gofmt` quitó una línea en blanco final a 4 archivos del paso 2 (`domain/tarea.go`,
`domain/tarea_test.go`, `httpapi/errores.go`, `httpapi/middleware.go`); por eso cambió el hash de `tarea_test.go`.

---

## 7. Prueba de humo, dos corridas seguidas (idempotencia)

`./scripts/probar_api.sh` (cada corrida registra dos usuarios nuevos y toma los ids de la cabecera `Location`).

### Corrida 1

```text
$ ./scripts/probar_api.sh
Esperando a http://localhost:8080/salud (maximo 60 s)...

== Salud ==
✔ GET /salud (200)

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
✔ cabecera Location legible: /api/tareas/28
✔ POST /api/tareas vencida (fecha pasada) (201)
✔ POST /api/tareas ya completable (201)
✔ PATCH /api/tareas/30 completada (200)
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
✔ GET /api/tareas/28 (200)
✔ GET /api/tareas/999999999 inexistente (404)
✔ GET /api/tareas/abc (400)

== Aislamiento por usuario (IDOR/BOLA): B no puede tocar lo de A ==
✔ GET /api/tareas/28 como B (404)
✔ PUT /api/tareas/28 como B (404)
✔ PATCH /api/tareas/28 como B (404)
✔ DELETE /api/tareas/28 como B (404)
✔ GET /api/tareas como B (lista vacia) (200)
✔ B no ve las tareas de A (total 0)
✔ GET /api/tareas/resumen como B (200)
✔ el resumen de B esta en ceros
✔ GET /api/tareas/28 como A (sigue intacta) (200)
✔ la tarea de A conserva su titulo

== Actualizar y borrar ==
✔ PUT /api/tareas/28 completo (200)
✔ PUT /api/tareas/999999999 inexistente (404)
✔ PUT /api/tareas/28 sin prioridad (422)
✔ PATCH /api/tareas/28 completada (200)
✔ PATCH /api/tareas/999999999 inexistente (404)
✔ PATCH /api/tareas/28 titulo vacio (422)
✔ DELETE /api/tareas/28 (204)
✔ DELETE /api/tareas/28 repetido (404)
✔ DELETE /api/tareas/31 (204)
✔ GET /api/tareas/resumen tras borrar (200)
✔ el resumen refleja los borrados (cache invalidada)

== Usuario de la semilla (solo si la base se inicializo con semilla.sql) ==
✔ POST /api/auth/login demo@ung.mx (200)
✔ GET /api/tareas/27 (tarea de otro@ung.mx) como demo (404)
✔ GET /api/tareas?limite=1 como demo (200)
✔ demo ve sus 25 tareas de semilla (no las 27)

== CORS ==
✔ Preflight OPTIONS /api/tareas sin token (200)
✔ Access-Control-Expose-Headers contiene Location

Resumen: 85 correctas, 0 fallidas
(codigo de salida 0)
```

### Corrida 2 (inmediatamente después, sobre la misma base)

```text
$ ./scripts/probar_api.sh
Esperando a http://localhost:8080/salud (maximo 60 s)...

== Salud ==
✔ GET /salud (200)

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

== CORS ==
✔ Preflight OPTIONS /api/tareas sin token (200)
✔ Access-Control-Expose-Headers contiene Location

Resumen: 85 correctas, 0 fallidas
(codigo de salida 0)
```

**85/85 y 85/85.**

---

## 8. Degradación sin Redis (`docker compose stop redis`)

La API sigue respondiendo 200 desde Postgres, `/salud` marca `"cache":"error"` (el cliente muestra «API
degradada»), el aviso queda en el log, la escritura de tareas funciona y, al volver Redis, todo se recupera sin reiniciar la API.

```text
$ curl -s -w "HTTP %{http_code}  %{time_total}s
" localhost:8080/salud            (Redis ENCENDIDO)
{"bd":"ok","cache":"ok","estado":"ok"}
HTTP 200  0.001342s
$ curl -s -w ... -H "Authorization: Bearer $TOKEN" localhost:8080/api/tareas/resumen
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
HTTP 200  0.002032s

$ docker compose stop redis
 Container api-redis-1 Stopping 
 Container api-redis-1 Stopped 

$ curl .../api/tareas/resumen   (Redis APAGADO) x3
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
HTTP 200  0.011057s
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
HTTP 200  0.009193s
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
HTTP 200  0.010410s

$ curl localhost:8080/salud   (Redis APAGADO)
{"bd":"ok","cache":"error","estado":"ok"}
HTTP 200  0.005999s

$ POST /api/tareas con Redis apagado (la escritura funciona aunque no se pueda invalidar)
HTTP/1.1 201 Created
Location: /api/tareas/36

$ docker compose logs api --tail 6
api-1  | 2026/12/08 19:01:20 WARN cache del resumen no disponible al leer; se usa Postgres usuario_id=1 error="redis GET: dial tcp: lookup redis on 127.0.0.11:53: no such host"
api-1  | redis: 2026/12/08 19:01:20 pool.go:914: redis: connection pool: failed to dial after 1 attempts: dial tcp: lookup redis on 127.0.0.11:53: no such host
api-1  | 2026/12/08 19:01:20 WARN cache del resumen no disponible al guardar usuario_id=1 error="redis SET: dial tcp: lookup redis on 127.0.0.11:53: no such host"
api-1  | redis: 2026/12/08 19:01:20 pool.go:914: redis: connection pool: failed to dial after 1 attempts: dial tcp: lookup redis on 127.0.0.11:53: no such host
api-1  | redis: 2026/12/08 19:01:20 pool.go:914: redis: connection pool: failed to dial after 1 attempts: dial tcp: lookup redis on 127.0.0.11:53: no such host
api-1  | 2026/12/08 19:01:20 WARN no se pudo invalidar el resumen en cache; vencera por TTL usuario_id=1 error="redis DEL: dial tcp: lookup redis on 127.0.0.11:53: no such host"

$ docker compose start redis
 Container api-redis-1 Starting 
 Container api-redis-1 Started 

$ curl localhost:8080/salud   (Redis de vuelta)
{"bd":"ok","cache":"ok","estado":"ok"}
HTTP 200  0.008620s

$ curl .../api/tareas/resumen (Redis de vuelta) x2
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
HTTP 200  0.005587s
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
HTTP 200  0.004334s

$ curl .../api/tareas?limite=1  (dato REAL de Postgres, para comparar con el resumen)
total real=26
$ redis-cli TTL tareas:resumen:1
56

$ esperar a que la clave venza (TTL) y volver a pedir el resumen
{"total":26,"pendientes":16,"completadas":10,"vencidas":3}
HTTP 200

$ limpieza: DELETE /api/tareas/36 (se restauran las 25 tareas de la semilla)
HTTP 204
```

Lectura de esta salida:
- Con Redis apagado, `/api/tareas/resumen` respondió **200** las 3 veces (≈ 9–11 ms vs. ≈ 2 ms con Redis).
- **Hallazgo (importante para la clase):** al volver Redis, el resumen seguía mostrando `total=25` aunque
  Postgres ya tenía 26 tareas. La invalidación falló mientras Redis estaba caído y, al volver, Redis recargó su
  copia en disco con la clave vieja. El dato quedó **obsoleto hasta que venció el TTL** (60 s) y después se corrigió
  solo. Es la razón de que el TTL sea la red de seguridad de toda caché con invalidación; con un TTL largo, un fallo
  de invalidación duraría mucho más. (Ver §14.)

---

## 9. Latencia de la caché (para el reporte T3-05)

Comando por corrida: `curl -s -o /dev/null -w '%{http_code}  %{time_total}\n' -H "Authorization: Bearer $TOKEN" localhost:8080/api/tareas/resumen`
(`time_total` viene en segundos; la tabla lo muestra en milisegundos). «En frío» = se borra la clave con
`redis-cli DEL tareas:resumen:<id>` antes de cada corrida (Postgres + `SET`); «en caliente» = acierto de caché (solo Redis).

| Caso | c1 (ms) | c2 | c3 | c4 | c5 | promedio (ms) |
|---|---|---|---|---|---|---|
| A) 25 tareas, EN FRÍO (Postgres + SET) | 1.86 | 1.80 | 1.89 | 1.69 | 1.81 | **1.81** |
| A) 25 tareas, EN CALIENTE (Redis) | 1.18 | 1.28 | 1.30 | 1.11 | 1.25 | **1.22** |
| B) 500 000 tareas, EN FRÍO (Postgres + SET) | 25.68 | 25.89 | 25.94 | 25.12 | 25.32 | **25.59** |
| B) 500 000 tareas, EN CALIENTE (Redis) | 1.21 | 1.29 | 1.16 | 1.13 | 1.16 | **1.19** |

Cocientes de promedios: **A) 1.48×** y **B) 21.5×**. Lectura honesta: con las 25 tareas de la semilla la caché ahorra apenas ≈ 0.6 ms (la consulta de Postgres ya cuesta casi nada y el tiempo lo domina el viaje HTTP); el beneficio se hace visible cuando la consulta pesa (500 000 tareas: ≈ 26 ms → ≈ 1.2 ms). El experimento B se hizo con un usuario temporal que se borró al terminar.

Salida cruda (comandos y respuestas):

```text
$ curl -s -o /dev/null -w "%{http_code}  %{time_total}
" -H "Authorization: Bearer $TOKEN" localhost:8080/api/tareas/resumen
(time_total en segundos)
--- A) demo@ung.mx, 25 tareas ---
EN FRIO (se borra la clave antes de cada corrida: Postgres + SET en Redis):
  corrida 1: 200  0.001859
  corrida 2: 200  0.001801
  corrida 3: 200  0.001885
  corrida 4: 200  0.001692
  corrida 5: 200  0.001813
EN CALIENTE (acierto de cache: solo Redis):
  corrida 1: 200  0.001176
  corrida 2: 200  0.001280
  corrida 3: 200  0.001296
  corrida 4: 200  0.001114
  corrida 5: 200  0.001253

$ Experimento B (aparte): un usuario con 500 000 tareas, para ver el efecto cuando la consulta SI pesa
{"id":9,"nombre":"Carga","correo":"carga@ung.mx"}
INSERT 0 500000
{"total":500000,"pendientes":333334,"completadas":166666,"vencidas":166668}

--- B) carga@ung.mx, 500 000 tareas ---
EN FRIO (se borra la clave antes de cada corrida: Postgres + SET en Redis):
  corrida 1: 200  0.025678
  corrida 2: 200  0.025890
  corrida 3: 200  0.025941
  corrida 4: 200  0.025120
  corrida 5: 200  0.025320
EN CALIENTE (acierto de cache: solo Redis):
  corrida 1: 200  0.001207
  corrida 2: 200  0.001290
  corrida 3: 200  0.001163
  corrida 4: 200  0.001134
  corrida 5: 200  0.001162

$ limpieza: se borra el usuario de carga (ON DELETE CASCADE borra sus 500 000 tareas)
DELETE 1
 tareas_restantes 
------------------
                0
(1 row)
```

---

## 10. `docker compose up --scale api=2`

**Resultado: funciona, pero NO con el puerto fijo.** Con `ports: "8080:8080"` la segunda réplica no arranca
(`Bind for 0.0.0.0:8080 failed: port is already allocated`). El ajuste exacto es el archivo
`compose.escalado.yaml`, que **reemplaza** (`!override`) la lista de puertos por el rango `8081-8089:8080`:

```text
docker compose -f compose.yaml -f compose.escalado.yaml up -d --scale api=2
docker compose port --index 1 api 8080     # puerto de la réplica 1
docker compose port --index 2 api 8080     # puerto de la réplica 2
```

(Un primer intento con el rango `8080-8089:8080` directamente en `compose.yaml` se descartó: Docker no asigna
«el primer puerto libre» sino el siguiente al último usado, y tras escalar a 2 y volver a 1 la API quedó en el
8082 en vez del 8080, lo que rompe al cliente. Por eso el puerto fijo se queda en `compose.yaml`.)

Lo que se demuestra: un token emitido por la réplica 1 lo acepta la réplica 2 (el JWT no necesita memoria compartida
del servidor), la caché de Redis y su invalidación son comunes a ambas réplicas, y la prueba de humo completa
pasa 85/85 contra la réplica 2.

```text
$ docker compose up -d --scale api=2        (SOLO con compose.yaml: puerto fijo 8080)
 Container api-db-1 Waiting 
 Container api-redis-1 Waiting 
 Container api-db-1 Healthy 
 Container api-redis-1 Healthy 
 Container api-api-2 Starting 
Error response from daemon: failed to set up container networking: driver failed programming external connectivity on endpoint api-api-2 (c1340ca70857d4a8b5e648cce076f50d5eb4274cb9f0e516c260ff39af2eb000): Bind for 0.0.0.0:8080 failed: port is already allocated

$ docker compose ps  (la 2.a replica no pudo arrancar por el puerto fijo)
NAME          STATUS                        PORTS
api-api-1     Up 2 minutes                  0.0.0.0:8080->8080/tcp, [::]:8080->8080/tcp
api-api-2     Created                       
api-db-1      Up 2 minutes (healthy)        0.0.0.0:5432->5432/tcp, [::]:5432->5432/tcp
api-redis-1   Up About a minute (healthy)   0.0.0.0:6379->6379/tcp, [::]:6379->6379/tcp

$ docker compose up -d --scale api=1 ; docker compose rm -f -s api   (se limpia el intento fallido)
 Container api-redis-1 Healthy 
 Container api-db-1 Healthy 

$ docker compose -f compose.yaml -f compose.escalado.yaml up -d --scale api=2
 Container api-api-2 Created 
 Container api-api-1 Created 
 Container api-db-1 Waiting 
 Container api-redis-1 Waiting 
 Container api-db-1 Healthy 
 Container api-redis-1 Healthy 
 Container api-api-1 Starting 
 Container api-api-1 Started 
 Container api-api-2 Starting 
 Container api-api-2 Started 

$ docker compose ps
NAME          STATUS                        PORTS
api-api-1     Up 4 seconds                  0.0.0.0:8081->8080/tcp, [::]:8081->8080/tcp
api-api-2     Up 4 seconds                  0.0.0.0:8082->8080/tcp, [::]:8082->8080/tcp
api-db-1      Up 2 minutes (healthy)        0.0.0.0:5432->5432/tcp, [::]:5432->5432/tcp
api-redis-1   Up About a minute (healthy)   0.0.0.0:6379->6379/tcp, [::]:6379->6379/tcp

$ docker compose port --index 1 api 8080  -> puerto 8081 ;  --index 2 -> puerto 8082

$ curl localhost:8081/salud ; curl localhost:8082/salud
{"bd":"ok","cache":"ok","estado":"ok"}
 HTTP 200
{"bd":"ok","cache":"ok","estado":"ok"}
 HTTP 200

$ login en la replica 1 (puerto 8081) y /api/auth/yo con ESE token en la replica 2 (puerto 8082)
{"id":1,"nombre":"Usuario Demostración","correo":"demo@ung.mx"}
 HTTP 200

$ cache compartida: resumen en replica 2, escribir en replica 1, resumen otra vez en replica 2
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
 HTTP 200
creada /api/tareas/500037 via replica 1
{"total":26,"pendientes":16,"completadas":10,"vencidas":3}
 HTTP 200
DELETE /api/tareas/500037 via replica 2: HTTP 204

$ API=http://localhost:8082 ./scripts/probar_api.sh   (prueba de humo completa contra la replica 2)
Resumen: 85 correctas, 0 fallidas

$ docker compose -f compose.yaml -f compose.escalado.yaml down ; docker compose up -d   (de vuelta a una replica en el 8080)
 Container api-redis-1 Healthy 
 Container api-api-1 Starting 
 Container api-api-1 Started 
NAME          STATUS                   PORTS
api-api-1     Up 4 seconds             0.0.0.0:8080->8080/tcp, [::]:8080->8080/tcp
api-db-1      Up 9 seconds (healthy)   0.0.0.0:5432->5432/tcp, [::]:5432->5432/tcp
api-redis-1   Up 9 seconds (healthy)   0.0.0.0:6379->6379/tcp, [::]:6379->6379/tcp
{"bd":"ok","cache":"ok","estado":"ok"}
 HTTP 200
```

---

## 11. Configuración obligatoria y arranque con/sin Redis

Binario compilado (`go build ./cmd/api`) con entorno mínimo (`env -i`):

```text
$ (sin JWT_SECRETO)  DATABASE_URL=... ./api
2026/12/08 12:03:39 ERROR error fatal al ejecutar la api error="configuracion invalida: la variable de entorno JWT_SECRETO es obligatoria (genera una con: openssl rand -base64 48)"
codigo de salida=1

$ (JWT_SECRETO corto)  JWT_SECRETO=corto ./api
2026/12/08 12:03:39 ERROR error fatal al ejecutar la api error="configuracion invalida: JWT_SECRETO debe tener al menos 32 caracteres (HS256 pide una clave de 256 bits)"
codigo de salida=1

$ (sin REDIS_URL) PORT=18081 ./api   y  GET /salud
2026/12/08 12:03:39 INFO REDIS_URL no definida: la API corre sin cache
2026/12/08 12:03:39 INFO servidor HTTP escuchando puerto=18081
{"bd":"ok","estado":"ok"}
 HTTP 200
2026/12/08 12:03:40 INFO señal de apagado recibida, cerrando servidor
2026/12/08 12:03:40 INFO servidor detenido correctamente

$ (REDIS_URL apuntando a un Redis inexistente) PORT=18082 ./api   -> arranca igual
redis: 2026/12/08 12:03:40 pool.go:914: redis: connection pool: failed to dial after 1 attempts: dial tcp 127.0.0.1:1: connect: connection refused
2026/12/08 12:03:40 WARN Redis no responde al arrancar; la API funciona sin cache hasta que vuelva error="dial tcp 127.0.0.1:1: connect: connection refused"
2026/12/08 12:03:40 INFO servidor HTTP escuchando puerto=18082
redis: 2026/12/08 12:03:43 pool.go:914: redis: connection pool: failed to dial after 1 attempts: dial tcp 127.0.0.1:1: connect: connection refused
{"bd":"ok","cache":"error","estado":"ok"}
 HTTP 200
redis: 2026/12/08 12:03:43 pool.go:914: redis: connection pool: failed to dial after 1 attempts: dial tcp 127.0.0.1:1: connect: connection refused
2026/12/08 12:03:43 WARN cache del resumen no disponible al leer; se usa Postgres usuario_id=1 error="redis GET: dial tcp 127.0.0.1:1: connect: connection refused"
redis: 2026/12/08 12:03:43 pool.go:914: redis: connection pool: failed to dial after 1 attempts: dial tcp 127.0.0.1:1: connect: connection refused
2026/12/08 12:03:43 WARN cache del resumen no disponible al guardar usuario_id=1 error="redis SET: dial tcp 127.0.0.1:1: connect: connection refused"
{"total":25,"pendientes":15,"completadas":10,"vencidas":3}
 HTTP 200
2026/12/08 12:03:43 INFO señal de apagado recibida, cerrando servidor
2026/12/08 12:03:43 INFO servidor detenido correctamente
```

---

## 12. `montar_laboratorio.sh` (de cero a verificado en un solo comando)

El script baja y levanta todo (`down -v`), comprueba la semilla, crea la base `pruebas`, exporta las dos variables,
corre `go test -v ./...` **y falla si hay alguna prueba saltada**, verifica `shasum -c` y corre la prueba de humo.
Salida (sin las líneas de construcción de Docker ni las ✔ individuales de la prueba de humo, ya mostradas en §7):

```text
== 1. Herramientas ==
go version go1.26.5 darwin/arm64
Docker Compose version v5.3.1
== 2. Puertos libres (8080, 5432, 6379, 5173) ==
  8080 ocupado por este laboratorio (se reinicia)
  5432 ocupado por este laboratorio (se reinicia)
  6379 ocupado por este laboratorio (se reinicia)
  5173 libre
== 3. Levantando db + redis + api desde cero (se BORRAN los datos anteriores) ==
  esperando a que la API conteste...
{"bd":"ok","cache":"ok","estado":"ok"}
== 4. Semilla ==
  tareas de demo@ung.mx: 25
== 5. Pruebas de Go (incluidas las de SQL real y Redis real) ==
  pruebas que pasaron: 255   saltadas: 0
internal/auth/bcrypt_test.go: OK
internal/auth/jwt_test.go: OK
internal/cache/resumen_redis_test.go: OK
internal/config/config_test.go: OK
internal/domain/tarea_test.go: OK
internal/domain/usuario_test.go: OK
internal/httpapi/auth_handler_test.go: OK
internal/httpapi/entorno_test.go: OK
internal/httpapi/salud_test.go: OK
internal/httpapi/tareas_handler_test.go: OK
internal/httpapi/tareas_seguridad_test.go: OK
internal/repository/aislamiento_repo_test.go: OK
internal/repository/tarea_repo_test.go: OK
internal/service/auth_service_test.go: OK
internal/service/resumen_cache_test.go: OK
internal/service/tarea_service_test.go: OK
== 6. Prueba de humo de los endpoints ==
Esperando a http://localhost:8080/salud (maximo 60 s)...
== Salud ==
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
== CORS ==
Resumen: 85 correctas, 0 fallidas
Laboratorio montado y verificado.
  API      http://localhost:8080/salud
  Usuarios demo@ung.mx / demo1234   y   otro@ung.mx / otro1234
  Cliente  docker compose --profile cliente up -d   →  http://localhost:5173
  Apagar   docker compose down -v
```

---

## 13. Tabla final: endpoint → código obtenido

Generada a partir de la corrida 1 de §7 (las dos corridas dieron lo mismo). Todos los códigos coinciden con los
esperados (si no coincidieran, la línea saldría con ✘). Las rutas de tareas llevan token salvo donde la
descripción dice «sin token»; «como B» es el segundo usuario pidiendo una tarea del primero.

| # | Petición (descripción en la prueba de humo) | Código obtenido |
|---|---|---|
| 1 | GET /salud | 200 |
| 2 | POST /api/auth/registro usuario A | 201 |
| 3 | POST /api/auth/registro usuario B | 201 |
| 4 | POST /api/auth/registro correo repetido | 409 |
| 5 | POST /api/auth/registro datos invalidos | 422 |
| 6 | POST /api/auth/registro JSON roto | 400 |
| 7 | POST /api/auth/login usuario A | 200 |
| 8 | POST /api/auth/login usuario B | 200 |
| 9 | POST /api/auth/login contrasena mala | 401 |
| 10 | POST /api/auth/login correo inexistente | 401 |
| 11 | POST /api/auth/login JSON roto | 400 |
| 12 | GET /api/auth/yo con token | 200 |
| 13 | GET /api/auth/yo sin token | 401 |
| 14 | GET /api/auth/yo token basura | 401 |
| 15 | GET /api/auth/yo firma alterada | 401 |
| 16 | GET /api/tareas sin token | 401 |
| 17 | GET /api/tareas/resumen sin token | 401 |
| 18 | POST /api/tareas sin token | 401 |
| 19 | GET /api/tareas/1 sin token | 401 |
| 20 | DELETE /api/tareas/1 sin token | 401 |
| 21 | GET /api/tareas (A, vacio) | 200 |
| 22 | GET /api/tareas/resumen (A, vacio) | 200 |
| 23 | POST /api/tareas valido | 201 |
| 24 | POST /api/tareas vencida (fecha pasada) | 201 |
| 25 | POST /api/tareas ya completable | 201 |
| 26 | PATCH /api/tareas/30 completada | 200 |
| 27 | POST /api/tareas titulo corto | 422 |
| 28 | POST /api/tareas JSON roto | 400 |
| 29 | GET /api/tareas/resumen (frio) | 200 |
| 30 | GET /api/tareas/resumen (caliente) | 200 |
| 31 | POST /api/tareas (invalida la cache) | 201 |
| 32 | GET /api/tareas/resumen tras escribir | 200 |
| 33 | GET /api/tareas (listar) | 200 |
| 34 | GET /api/tareas?estado=pendiente | 200 |
| 35 | GET /api/tareas?q=prueba | 200 |
| 36 | GET /api/tareas?orden=-prioridad | 200 |
| 37 | GET /api/tareas?limite=100 | 200 |
| 38 | GET /api/tareas?estado=cualquiera | 400 |
| 39 | GET /api/tareas?orden=raro | 400 |
| 40 | GET /api/tareas?pagina=0 | 400 |
| 41 | GET /api/tareas?limite=101 | 400 |
| 42 | GET /api/tareas?limite=abc | 400 |
| 43 | GET /api/tareas/28 | 200 |
| 44 | GET /api/tareas/999999999 inexistente | 404 |
| 45 | GET /api/tareas/abc | 400 |
| 46 | GET /api/tareas/28 como B | 404 |
| 47 | PUT /api/tareas/28 como B | 404 |
| 48 | PATCH /api/tareas/28 como B | 404 |
| 49 | DELETE /api/tareas/28 como B | 404 |
| 50 | GET /api/tareas como B (lista vacia) | 200 |
| 51 | GET /api/tareas/resumen como B | 200 |
| 52 | GET /api/tareas/28 como A (sigue intacta) | 200 |
| 53 | PUT /api/tareas/28 completo | 200 |
| 54 | PUT /api/tareas/999999999 inexistente | 404 |
| 55 | PUT /api/tareas/28 sin prioridad | 422 |
| 56 | PATCH /api/tareas/28 completada | 200 |
| 57 | PATCH /api/tareas/999999999 inexistente | 404 |
| 58 | PATCH /api/tareas/28 titulo vacio | 422 |
| 59 | DELETE /api/tareas/28 | 204 |
| 60 | DELETE /api/tareas/28 repetido | 404 |
| 61 | DELETE /api/tareas/31 | 204 |
| 62 | GET /api/tareas/resumen tras borrar | 200 |
| 63 | POST /api/auth/login demo@ung.mx | 200 |
| 64 | GET /api/tareas/27 (tarea de otro@ung.mx) como demo | 404 |
| 65 | GET /api/tareas?limite=1 como demo | 200 |
| 66 | Preflight OPTIONS /api/tareas sin token | 200 |

Resumen por endpoint:

| Endpoint | Éxito | Errores probados |
|---|---|---|
| `GET /salud` | 200 | 503 si cae Postgres (solo por prueba unitaria) |
| `POST /api/auth/registro` | 201 | 409 correo repetido, 422 datos inválidos, 400 JSON roto |
| `POST /api/auth/login` | 200 | 401 contraseña mala, 401 correo inexistente (mismo mensaje), 400 JSON roto |
| `GET /api/auth/yo` | 200 | 401 sin token, token basura, firma alterada |
| `GET /api/tareas` | 200 | 401 sin token, 400 filtros inválidos |
| `GET /api/tareas/resumen` | 200 | 401 sin token |
| `POST /api/tareas` | 201 (+ `Location`) | 401 sin token, 422, 400 |
| `GET /api/tareas/{id}` | 200 | 401, 404 inexistente **o ajena**, 400 id no numérico |
| `PUT /api/tareas/{id}` | 200 | 404 inexistente o ajena, 422 |
| `PATCH /api/tareas/{id}` | 200 | 404 inexistente o ajena, 422 |
| `DELETE /api/tareas/{id}` | 204 | 401, 404 inexistente, repetido o ajena |

---

## 14. Hallazgos y cosas que conviene saber (para el guion de clase)

1. **Orden de rutas en chi.** La «trampa» de que `/api/tareas/resumen` debía registrarse antes de `/api/tareas/{id}`
   **no se reprodujo con chi v5.5**: en la fase roja, con `/resumen` registrada *después* de `/{id}`, la prueba
   `TestResumenNoSeConfundeConLaRutaConId` ya pasaba (chi da prioridad a las rutas estáticas sin importar el orden).
   Igual se registra antes, hay un comentario en `router.go` que lo explica con esa salvedad y la prueba fija el
   comportamiento. Con otros enrutadores (ServeMux antiguo, gorilla/mux) el orden sí puede importar.
2. **Obsolescencia tras una caída de Redis** (ver §8): la invalidación fallida se «arregla» sola solo al vencer el TTL.
3. **`expira_en` en el cliente.** El cliente declara `expira_en: number` (`src/api/tipos.ts`; sus pruebas MSW usan `3600`),
   mientras que el encargo pide RFC 3339 (cadena). La API entrega RFC 3339 en UTC (p. ej. `2026-12-09T19:01:00Z`). El cliente
   no usa ese campo en ningún otro lugar, así que no rompe nada, pero el tipo declarado en el cliente no coincide con lo que recibe.
4. **Redis ante fallos:** el cliente `go-redis` por omisión marca hasta 5 veces con pausas (medido: ≈ 410 ms por operación con
   Redis caído); se fijó `MaxRetries=-1`, `DialerRetries=1` y tiempos de 500 ms (después, una operación fallida tarda < 1 ms en prueba).
5. **Login y enumeración de usuarios:** se hace siempre una comparación bcrypt (contra un hash ficticio si el correo no existe);
   una prueba cuenta exactamente 1 comparación en los tres casos. En cambio el **registro sí revela** si un correo existe (409),
   porque el cliente lo necesita para mostrar «Ese correo ya está registrado».
6. **`montar_laboratorio.sh` del paso 2 tenía un defecto** con Docker Compose v5: usaba `--format '{{.Publishers}}'`, que ya no
   imprime `:8080->`, y el script creía que el puerto lo ocupaba «otro proceso». Se cambió a `{{.Ports}}`.
7. **Cada corrida del humo deja 2 usuarios nuevos** (no hay endpoint para borrarlos); sus tareas sí se borran en la misma corrida.
8. **No hay límite de intentos de login** (el cliente maneja un 429, pero esta API no lo emite todavía).

---

## 15. Lo que NO se verificó

- El **cliente React** contra esta API en un navegador real (solo se comprobó el contrato con `curl` y pruebas de Go;
  la compatibilidad con el cliente se revisó leyendo `ESPEC_CLIENTE.md` y `src/api/`).
- **Despliegue** en Render, Neon, Upstash o Render Key Value (solo se documentó; el bloque `keyvalue` de `render.yaml` está comentado y sin probar).
- Redis con **TLS** (`rediss://`): el código usa `redis.ParseURL`, que lo soporta, pero solo se probó `redis://` local.
- Ubuntu y Windows (todo se corrió en macOS; los scripts usan solo `bash`, `curl`, `sed`, `docker`).
- Prueba de carga o concurrencia real (la condición de carrera «lectura vieja repuesta tras invalidar» es posible y está acotada por el TTL).
