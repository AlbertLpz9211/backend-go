// =============================================================================
// Escenario de carga de la API de Tareas (sesion 23) con k6.
//
// Que simula: usuarios del cliente web que, una vez dentro, repiten el uso tipico:
// listar con filtros y paginacion, abrir el detalle, marcar una tarea como
// completada y mirar el resumen del tablero.
//
// Como se corre (k6 NO se instala: se usa la imagen oficial en un contenedor):
//   docker run --rm -i -v "$PWD/carga:/carga" \
//     -e BASE_URL=http://host.docker.internal:8080 \
//     grafana/k6 run /carga/escenario.js
// "host.docker.internal" es el nombre con el que un contenedor llega al anfitrion
// (Docker Desktop en macOS/Windows). El contenedor de k6 y el de la API comparten
// la misma maquina, y eso cuenta: ver la seccion de metodologia en VERIFICACION_S23.md.
//
// Variables (todas opcionales):
//   BASE_URL   direccion de la API              (por omision http://host.docker.internal:8080)
//   USUARIOS   cuantas cuentas carga01..cargaNN (por omision 20; las crea carga/semilla_carga.sql)
//   VUS        usuarios virtuales en la meseta  (por omision 50)
//   MESETA     duracion de la meseta            (por omision 90s)
// =============================================================================

// "http" para hacer peticiones; "check" para comprobar respuestas; "sleep" para pausar.
import http from 'k6/http';
import { check, sleep } from 'k6';
// Rate = contador de proporciones (aqui: que fraccion de las peticiones salio mal).
import { Rate } from 'k6/metrics';

// __ENV es como k6 lee las variables de entorno que se pasan con -e.
const BASE = __ENV.BASE_URL || 'http://host.docker.internal:8080';
const USUARIOS = parseInt(__ENV.USUARIOS || '20', 10);
const VUS = parseInt(__ENV.VUS || '50', 10);
const MESETA = __ENV.MESETA || '90s';

// Metrica propia: fraccion de respuestas que NO tuvieron el codigo esperado.
// (http_req_failed de k6 cuenta como fallo todo lo que no es 2xx/3xx; esta es explicita
// y la usamos en el umbral para que el criterio quede escrito en este archivo.)
const respuestasMalas = new Rate('respuestas_malas');

export const options = {
  // Un "escenario" es una forma de generar carga. Hay dos, una tras otra:
  scenarios: {
    // 1) CALENTAMIENTO: 10 usuarios durante 20 s. Sirve para que la API abra sus
    //    conexiones a Postgres/Redis, el planificador de Go reparta hilos y la cache de
    //    Postgres se llene. Sus mediciones llevan la etiqueta fase=calentamiento y
    //    se DESCARTAN: ningun umbral ni cifra publicada las usa.
    calentamiento: {
      executor: 'constant-vus',     // numero fijo de usuarios virtuales
      vus: 10,
      duration: '20s',
      exec: 'usoTipico',            // funcion que ejecuta cada usuario
      tags: { fase: 'calentamiento' },
    },
    // 2) MEDICION: sube, se sostiene (meseta) y baja. Empieza a los 25 s (5 s despues
    //    de acabar el calentamiento).
    medicion: {
      executor: 'ramping-vus',      // el numero de usuarios virtuales cambia por etapas
      startTime: '25s',
      startVUs: 0,
      stages: [
        { duration: '20s', target: VUS },   // subida: de 0 a VUS usuarios
        { duration: MESETA, target: VUS },  // meseta: se mantienen (lo que se mide)
        { duration: '10s', target: 0 },     // bajada: se van apagando
      ],
      gracefulRampDown: '10s',      // deja terminar la iteracion en curso al bajar
      exec: 'usoTipico',
      tags: { fase: 'medicion' },
    },
  },

  // UMBRALES: criterios de "paso/falla" escritos en codigo. Si alguno no se cumple,
  // k6 termina con codigo de salida 99 (util en CI). Solo miran la fase de medicion
  // gracias a la etiqueta {fase:medicion}.
  thresholds: Object.assign({
    // el 95 % de las peticiones debe tardar menos de 500 ms, y el 99 % menos de 1 s
    'http_req_duration{fase:medicion}': ['p(95)<500', 'p(99)<1000'],
    // menos del 1 % de respuestas malas
    'respuestas_malas{fase:medicion}': ['rate<0.01'],
    // y que casi todas las comprobaciones (check) pasen
    'checks{fase:medicion}': ['rate>0.99'],
    // informativo: obliga a k6 a contar las peticiones de la fase de medicion (para los req/s)
    'http_reqs{fase:medicion}': ['count>0'],
  }, umbralesPorTipo()),

  // Que percentiles imprime el resumen (por omision no trae p99).
  summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

// -----------------------------------------------------------------------------
// setup() corre UNA vez antes de la carga. Inicia sesion con cada cuenta y devuelve
// los tokens. Se hace aqui porque el login usa bcrypt a proposito lento (~300 ms de
// CPU por intento): iniciar sesion en cada iteracion mediria bcrypt, no la API de tareas,
// y un cliente real tampoco inicia sesion en cada clic.
// -----------------------------------------------------------------------------
export function setup() {
  const tokens = [];
  for (let n = 1; n <= USUARIOS; n++) {
    const correo = `carga${String(n).padStart(2, '0')}@carga.ung.mx`;
    const res = http.post(
      `${BASE}/api/auth/login`,
      JSON.stringify({ correo: correo, contrasena: 'demo1234' }),
      { headers: { 'Content-Type': 'application/json' }, tags: { fase: 'preparacion' } },
    );
    // Si el login falla no tiene caso seguir: abortar la prueba entera.
    if (res.status !== 200) {
      throw new Error(`login de ${correo} dio ${res.status}: ${res.body}`);
    }
    tokens.push(res.json('token'));
  }
  return { tokens: tokens }; // k6 pasa este objeto a cada usoTipico(datos)
}

// Palabras que existen en los titulos sembrados. "presentacion" sin acento debe
// encontrar "presentación" (es la busqueda sin acentos del repositorio).
const BUSQUEDAS = ['presentacion', 'informe', 'documentacion', 'modulo', 'inventario', 'reunion'];
const ORDENES = ['-creada', 'creada', 'titulo', '-prioridad', 'vence'];

// Umbrales INFORMATIVOS, uno por tipo de peticion. Con un limite tan holgado (10 s) nunca
// fallan; existen porque k6 solo imprime en el resumen las submetricas que aparecen en
// algun umbral, y asi se ve CUAL de las seis peticiones es la lenta. (Es una funcion
// "hoisted": se puede llamar desde options aunque se defina mas abajo.)
function umbralesPorTipo() {
  const u = {};
  for (const tipo of ['listar', 'filtrar', 'buscar', 'detalle', 'completar', 'resumen']) {
    u[`http_req_duration{fase:medicion,tipo:${tipo}}`] = ['p(95)<10000'];
  }
  return u;
}

// Entero al azar en [0, n).
function azar(n) { return Math.floor(Math.random() * n); }

// Registra una respuesta en la metrica propia y hace el check de su codigo.
function comprobar(res, esperado, nombre) {
  const bien = res.status === esperado;
  respuestasMalas.add(!bien);
  check(res, { [`${nombre} -> ${esperado}`]: () => bien });
  return bien;
}

// -----------------------------------------------------------------------------
// usoTipico: lo que hace UNA iteracion de un usuario virtual (~ una "visita").
// El argumento "datos" es lo que devolvio setup().
// -----------------------------------------------------------------------------
export function usoTipico(datos) {
  // __VU es el numero (desde 1) del usuario virtual: cada VU usa SIEMPRE la misma cuenta,
  // y las 20 cuentas se reparten entre los VU. Asi la carga no cae sobre un solo usuario.
  const token = datos.tokens[(__VU - 1) % datos.tokens.length];
  const cabeceras = { headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' } };

  // "name" agrupa las URL con parametros distintos bajo UNA etiqueta; si no, k6 crearia
  // una serie de metricas por cada URL (explosion de cardinalidad, el mismo problema
  // que /metrics evita con el patron de ruta).
  // "tipo" es la etiqueta corta por la que se piden los umbrales informativos de arriba.
  const etiq = (nombre, tipo) => ({ ...cabeceras, tags: { name: nombre, tipo: tipo } });

  // 1) Abrir el tablero: primera pagina, sin filtros.
  let res = http.get(`${BASE}/api/tareas?limite=20`, etiq('GET /api/tareas (sin filtros)', 'listar'));
  comprobar(res, 200, 'listar sin filtros');
  sleep(0.2 + Math.random() * 0.3); // "tiempo de pensar" del usuario: 200-500 ms

  // 2) Filtrar: pendientes, ordenadas, en una pagina al azar (10 000 tareas / 20 = 500 paginas).
  const pagina = 1 + azar(50);
  const orden = ORDENES[azar(ORDENES.length)];
  res = http.get(
    `${BASE}/api/tareas?estado=pendiente&orden=${encodeURIComponent(orden)}&pagina=${pagina}&limite=20`,
    etiq('GET /api/tareas (estado+orden+pagina)', 'filtrar'),
  );
  comprobar(res, 200, 'listar filtrado');
  // Si hay datos, guardamos un id para el detalle y para marcarlo.
  const datosLista = res.status === 200 ? res.json('datos') : [];
  sleep(0.2 + Math.random() * 0.3);

  // 3) Buscar por texto sin acentos.
  res = http.get(
    `${BASE}/api/tareas?q=${BUSQUEDAS[azar(BUSQUEDAS.length)]}&limite=20`,
    etiq('GET /api/tareas (q=texto)', 'buscar'),
  );
  comprobar(res, 200, 'buscar por texto');
  sleep(0.2 + Math.random() * 0.3);

  if (datosLista.length > 0) {
    const id = datosLista[azar(datosLista.length)].id;

    // 4) Ver el detalle de una tarea.
    res = http.get(`${BASE}/api/tareas/${id}`, etiq('GET /api/tareas/{id}', 'detalle'));
    comprobar(res, 200, 'detalle');
    sleep(0.2 + Math.random() * 0.3);

    // 5) Marcarla como completada (una escritura: ademas invalida el resumen en Redis).
    res = http.patch(
      `${BASE}/api/tareas/${id}`,
      JSON.stringify({ completada: true }),
      etiq('PATCH /api/tareas/{id}', 'completar'),
    );
    comprobar(res, 200, 'marcar completada');
    sleep(0.2 + Math.random() * 0.3);
  }

  // 6) Mirar el resumen del tablero (con cache en Redis; tras la escritura se recalcula).
  res = http.get(`${BASE}/api/tareas/resumen`, etiq('GET /api/tareas/resumen', 'resumen'));
  comprobar(res, 200, 'resumen');
  sleep(0.2 + Math.random() * 0.3);
}
