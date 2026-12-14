#!/usr/bin/env bash
# =============================================================================
# Corre la prueba de carga de k6 N veces seguidas y resume cada corrida en una linea.
# Uso:   ./carga/correr_serie.sh <etiqueta> [corridas=5]
# Ejemplo: ./carga/correr_serie.sh antes 5
#
# Entre corrida y corrida:
#   * se RESTAURA el estado "completada" de las tareas (el escenario marca tareas como
#     completadas; sin restaurar, cada corrida partiria de unos datos distintos);
#   * se hace ANALYZE (estadisticas al dia) y se espera 10 s a que todo se enfrie.
# Deja los JSON crudos de k6 en carga/resultados/<etiqueta>_<n>.json
#
# Variables: VUS (400), MESETA (90s), BASE_URL (http://host.docker.internal:8080)
# =============================================================================
set -euo pipefail
cd "$(dirname "$0")/.."

etiqueta="${1:?uso: $0 <etiqueta> [corridas]}"
corridas="${2:-5}"
export VUS="${VUS:-400}" MESETA="${MESETA:-90s}"
base="${BASE_URL:-http://host.docker.internal:8080}"
mkdir -p carga/resultados

psql_bd() { docker exec -i api-db-1 psql -U tareas -d tareas -q "$@"; }

# Foto del estado inicial (una sola vez): id y completada de cada tarea.
psql_bd -c "CREATE TABLE IF NOT EXISTS tareas_estado_inicial AS SELECT id, completada FROM tareas" >/dev/null

for n in $(seq 1 "$corridas"); do
  psql_bd -c "UPDATE tareas t SET completada = e.completada FROM tareas_estado_inicial e WHERE t.id = e.id AND t.completada <> e.completada" >/dev/null
  psql_bd -c "VACUUM ANALYZE tareas" >/dev/null
  sleep 10
  salida="carga/resultados/${etiqueta}_${n}"
  # --summary-export deja las cifras en JSON; --quiet quita la barra de progreso.
  docker run --rm -i -v "$PWD/carga:/carga" -e BASE_URL="$base" -e VUS -e MESETA grafana/k6 \
    run --quiet --no-color --summary-export="/carga/resultados/${etiqueta}_${n}.json" /carga/escenario.js \
    > "${salida}.txt" 2>&1 || true   # k6 sale con 99 si un umbral falla: no es un error del script
  jq -r --arg n "$n" '
    .metrics["http_req_duration{fase:medicion}"] as $d
    | .metrics["http_reqs{fase:medicion}"] as $r
    | .metrics["respuestas_malas{fase:medicion}"] as $m
    | [ $n, ($d.med|.*100|round/100), ($d["p(90)"]|.*100|round/100), ($d["p(95)"]|.*100|round/100),
        ($d["p(99)"]|.*100|round/100), $r.count, ($r.count/120*10|round/10), ($m.value*100|.*1000|round/1000) ]
    | @tsv' "${salida}.json" | awk -v e="$etiqueta" 'BEGIN{OFS="\t"} {print e, $0}'
done
