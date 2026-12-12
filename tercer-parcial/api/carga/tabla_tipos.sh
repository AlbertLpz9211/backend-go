#!/usr/bin/env bash
# Imprime, para una serie (antes/despues), la latencia por TIPO de peticion en cada una
# de las corridas: p50 y p95 en ms. Uso: ./carga/tabla_tipos.sh antes
set -euo pipefail
cd "$(dirname "$0")/resultados"
serie="${1:?uso: $0 <antes|despues>}"
printf 'tipo\t%s\n' "p50/p95 (ms) en las corridas 1..5"
for t in listar filtrar buscar detalle completar resumen; do
  fila="$t"
  for n in 1 2 3 4 5; do
    v=$(jq -r --arg t "$t" '.metrics["http_req_duration{fase:medicion,tipo:" + $t + "}"] | "\(.med*10|round/10)/\(.["p(95)"]*10|round/10)"' "${serie}_${n}.json")
    fila="$fila\t$v"
  done
  printf '%b\n' "$fila"
done
