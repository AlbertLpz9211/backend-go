#!/usr/bin/env bash
# =============================================================================
# Monta el laboratorio de la sesión 21 (paso 3 de la API de Tareas: autenticación
# JWT, aislamiento por usuario y resumen con caché Redis) y lo verifica.
# Uso:  ./montar_laboratorio.sh          (macOS, Linux o Git Bash en Windows)
#
# Qué hace, en orden:
#   1. comprueba las herramientas y los puertos
#   2. levanta PostgreSQL 17, Redis 7 y la API en contenedores (Dockerfile multietapa)
#   3. aplica las migraciones y la semilla (2 usuarios, 25 + 2 tareas; lo hace el propio
#      Postgres la primera vez: los archivos de docker-entrypoint-initdb.d SOLO se
#      ejecutan con el volumen vacío)
#   4. crea la base "pruebas" y corre TODAS las pruebas de Go con
#      DATABASE_URL_PRUEBAS (SQL real) y REDIS_URL_PRUEBAS (Redis real);
#      si alguna se SALTA, el script falla (un "ok" con pruebas saltadas engaña)
#   5. corre la prueba de humo de los endpoints
#
# Deja corriendo: api (8080), db (5432) y redis (6379). Para apagar y borrar datos:
#   docker compose down -v
# =============================================================================
set -euo pipefail
cd "$(dirname "$0")"

rojo()  { printf '\033[31m%s\033[0m\n' "$*"; }
verde() { printf '\033[32m%s\033[0m\n' "$*"; }

echo "== 1. Herramientas =="
for h in docker go curl; do
  command -v "$h" >/dev/null 2>&1 || { rojo "Falta $h"; exit 1; }
done
docker compose version >/dev/null 2>&1 || { rojo "Falta Docker Compose v2"; exit 1; }
go version
docker compose version | head -1

echo
echo "== 2. Puertos libres (8080, 5432, 6379, 5173) =="
for p in 8080 5432 6379 5173; do
  if lsof -i ":$p" -sTCP:LISTEN -t >/dev/null 2>&1; then
    # los contenedores de este mismo laboratorio no cuentan como estorbo
    if docker compose ps --format '{{.Ports}}' 2>/dev/null | grep -q ":$p->"; then
      echo "  $p ocupado por este laboratorio (se reinicia)"
    else
      rojo "  Puerto $p ocupado por otro proceso. Libéralo antes de seguir:"
      rojo "    lsof -i :$p"
      exit 1
    fi
  else
    echo "  $p libre"
  fi
done

echo
echo "== 3. Levantando db + redis + api desde cero (se BORRAN los datos anteriores) =="
docker compose down -v >/dev/null 2>&1 || true
docker compose up -d --build
echo "  esperando a que la API conteste..."
for _ in $(seq 1 60); do
  if curl -fsS http://localhost:8080/salud >/dev/null 2>&1; then break; fi
  sleep 1
done
curl -fsS http://localhost:8080/salud || { rojo "La API no respondió"; docker compose logs api | tail -20; exit 1; }
echo

echo "== 4. Semilla =="
# Ahora las rutas de tareas piden token: se inicia sesión con el usuario de la semilla.
token=$(curl -fsS -X POST -H 'Content-Type: application/json' \
  -d '{"correo":"demo@ung.mx","contrasena":"demo1234"}' http://localhost:8080/api/auth/login \
  | sed -E 's/.*"token":"([^"]*)".*/\1/')
[ -n "$token" ] || { rojo "No se pudo iniciar sesión con demo@ung.mx"; exit 1; }
total=$(curl -fsS -H "Authorization: Bearer $token" 'http://localhost:8080/api/tareas?limite=1' \
  | sed -E 's/.*"total":([0-9]+).*/\1/')
echo "  tareas de demo@ung.mx: $total"
[ "$total" = "25" ] || { rojo "Se esperaban 25 tareas sembradas para demo@ung.mx"; exit 1; }

echo
echo "== 5. Pruebas de Go (incluidas las de SQL real y Redis real) =="
docker exec "$(docker compose ps -q db)" \
  psql -U tareas -d tareas -c 'CREATE DATABASE pruebas OWNER tareas' >/dev/null 2>&1 || true
export DATABASE_URL_PRUEBAS="postgres://tareas:tareas@127.0.0.1:5432/pruebas?sslmode=disable"
# Base 1 de Redis para no mezclar claves de pruebas con las de la API (base 0).
export REDIS_URL_PRUEBAS="redis://127.0.0.1:6379/1"
salida_pruebas=$(mktemp)
if ! go test -count=1 -v ./... > "$salida_pruebas" 2>&1; then
  grep -E '^(--- FAIL|FAIL|panic)|_test.go' "$salida_pruebas" | head -40
  rojo "Fallaron pruebas de Go"; exit 1
fi
# `go test` dice "ok" aunque haya pruebas SALTADAS: se cuentan aparte y no se toleran.
saltadas=$(grep -c -- '--- SKIP' "$salida_pruebas" || true)
corridas=$(grep -c -E '^\s*--- PASS' "$salida_pruebas" || true)
echo "  pruebas que pasaron: $corridas   saltadas: $saltadas"
[ "$saltadas" = "0" ] || { rojo "Hay pruebas saltadas (¿faltan DATABASE_URL_PRUEBAS o REDIS_URL_PRUEBAS?)"; exit 1; }
rm -f "$salida_pruebas"
shasum -a 256 -c PRUEBAS.sha256

echo
echo "== 6. Prueba de humo de los endpoints =="
./scripts/probar_api.sh

echo
verde "Laboratorio montado y verificado."
echo "  API      http://localhost:8080/salud"
echo "  Usuarios demo@ung.mx / demo1234   y   otro@ung.mx / otro1234"
echo "  Cliente  docker compose --profile cliente up -d   →  http://localhost:5173"
echo "  Apagar   docker compose down -v"
