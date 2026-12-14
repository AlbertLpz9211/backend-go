# Desarrollo Web de Software de Servidor (Back-End) con Go

Universidad Nueva Galicia · DSING008 · Cuarto cuatrimestre, septiembre–diciembre 2026.

Código de las demostraciones de clase. Cada sesión vive en su propia carpeta
`demos-sesionN/` y es un módulo de Go independiente, con su propio `go.mod`.

| Sesión | Fecha | Tema | Carpeta |
| --- | --- | --- | --- |
| 2 | 22 sep | 1.2 Go frente a Node.js, Python y Java. Gorutinas y canales | [`demos-sesion2/`](demos-sesion2/) |
| 4 | 29 sep | 2.1 REST y `net/http`. La API en Kubernetes (kind) | [`demos-sesion4/`](demos-sesion4/) |
| 11 | 27 oct | 3.2 CRUD completo de la biblioteca con Go + PostgreSQL en Docker Compose | [`demos-sesion11/`](demos-sesion11/) |
| 19–22 | 25 nov – 8 dic | Laboratorio del tercer parcial: la **API de Tareas**, construida por ingeniería inversa de un cliente React | [`tercer-parcial/`](tercer-parcial/) |
| 23 | 9 dic | **Medir, no adivinar**: perfilado con `pprof`, *benchmarks* con `benchstat` y prueba de carga con k6 sobre la API terminada | [`tercer-parcial/api/`](tercer-parcial/api/) |

## Tercer parcial: la API de Tareas

El laboratorio del tercer parcial no empieza por el servidor, sino por el **cliente**. En
[`tercer-parcial/cliente/`](tercer-parcial/cliente/) hay una aplicación React + TypeScript + Vite
**terminada** que gestiona tareas y que no tiene servidor. Leyéndola —su código, su tráfico de red y
sus errores de consola— se deduce qué API necesita, y esa API se construye en Go, **un paso por
sesión**, hasta que el cliente funciona completo.

La regla del laboratorio: **el cliente no se toca.** Es "el cliente que nos contrató". Si algo no
funciona, el que falla es el servidor.

La API de referencia está en [`tercer-parcial/api/`](tercer-parcial/api/), con una **etiqueta por paso**:

| Etiqueta | Sesión | Qué congela |
| --- | --- | --- |
| [`paso-1`](../../tree/paso-1) | 25 nov | Esqueleto con chi, `GET /salud`, CORS y Dockerfile multietapa |
| [`paso-2`](../../tree/paso-2) | 1 dic | CRUD completo, error único con `campos`, paginación y filtros, configuración por entorno y despliegue |
| [`paso-3`](../../tree/paso-3) | 2 dic | Registro y login (bcrypt + JWT), aislamiento por usuario (**404, no 403**) y resumen cacheado en Redis |
| [`paso-4`](../../tree/paso-4) | 8 dic | `slog` con `X-Request-ID`, `/metrics` de Prometheus, `/salud` profundo y límite de tasa (429 + `Retry-After`) |

Quien se atrase en un paso toma la etiqueta anterior y sigue con el grupo.

Para montarlo todo de cero y verificarlo:

```bash
cd tercer-parcial/api
./montar_laboratorio.sh      # levanta Postgres, Redis y la API, migra, siembra, prueba y hace el humo
```

Cada paso trae su evidencia ejecutada: `VERIFICACION_PASO3.md`, `VERIFICACION_PASO4.md` y
`VERIFICACION_S23.md` recogen los comandos y sus salidas literales, incluido lo que **no** se pudo
verificar.

### La sesión 23: medir, no adivinar

Sobre la API ya terminada se hizo un taller de medición: `pprof` en un servidor aparte (nunca en el
puerto público), *benchmarks* comparados con `benchstat`, y una prueba de carga con **k6 en
contenedor** sobre **200 000 tareas**. El cuello de botella no se adivinó: se encontró muestreando
`pg_stat_activity`, resultó ser el `COUNT(*)` de la paginación con búsqueda de texto sin acentos, y
se corrigió con dos índices GIN de trigramas (migración `000003`), con la hipótesis escrita y
**fechada antes** del cambio.

El resultado que más enseña **no es el índice**. Una serie de cinco corridas, internamente
consistentísima, decía que el cambio bajaba el p95 un 97 %. **Era falsa**: al repetirla con pares
intercalados y la máquina en reposo, la mejora real del p95 resultó ser del 8 %, y la del p90 del
61 %. La serie se retiró del entregable y la causa de la discrepancia **se investigó y no se
encontró**; todo ello está escrito en `VERIFICACION_S23.md`, con los crudos en `carga/resultados/`.
Es el material de la receta 9 del guion de esa sesión: *una medición que no se reproduce no es un
dato, es una anécdota.*

## Requisitos

- Go 1.26 o superior (`go version`).
- Docker y [kind](https://kind.sigs.k8s.io/) con `kubectl`, solo para los bloques de Kubernetes.

## macOS y Windows

- `go run`, `go build` y `go test` funcionan igual en los dos sistemas.
- Los scripts `.sh` son de **bash**. En macOS y Linux se usan tal cual; en Windows se corren desde
  **Git Bash** (viene con Git para Windows), no desde PowerShell ni CMD.
- En PowerShell, `curl` es un alias de `Invoke-WebRequest` y no acepta las mismas opciones. Si
  no tienes Git Bash, escribe `curl.exe`.
- El repositorio fija finales de línea LF (`.gitattributes`), así que los `.sh` funcionan aunque
  clones en Windows.
- Kubernetes con kind requiere Docker Desktop (en Windows, con WSL2).
- `go test -race` en Windows necesita un compilador de C (gcc). Si no lo tienes, usa `go test`.

## Cómo usar una sesión

```bash
cd demos-sesion2
go run ./01-gorutinas/paso2-waitgroup   # cada carpeta es un programa completo
```

Las instrucciones y salidas esperadas de cada sesión están en su bitácora
(por ejemplo, `demos-sesion2/ENSAYO.md`, `demos-sesion4/SALIDAS.md`).

## Ramas: una por día de clase

- `main` contiene solo las sesiones **ya impartidas**.
- Cada día de clase se prepara en su propia rama, `sesion-NN` (dos dígitos: `sesion-04`,
  `sesion-05`, …), que nace de `main` y agrega su carpeta `demos-sesionN/` y su fila en la
  tabla de arriba.
- El día de la clase, esa rama se une a `main` y se publica.

```bash
# Preparar la próxima sesión
git switch main && git pull
git switch -c sesion-05
# ... trabajo, commits ...

# El día de la clase: unir y publicar
git switch main
git merge --no-ff sesion-05
git push origin main sesion-05
```

Las correcciones posteriores a una sesión ya impartida se hacen en su rama y se vuelven a unir
a `main`.
