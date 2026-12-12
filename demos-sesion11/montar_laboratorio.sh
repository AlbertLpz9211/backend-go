#!/usr/bin/env bash
# Monta el laboratorio de la sesión 11 DESDE CERO y lo verifica.
# Uso: ./montar_laboratorio.sh       (macOS, Linux o Git Bash en Windows)
set -euo pipefail
cd "$(dirname "$0")"

echo "1/4 · Revisando herramientas…"
docker version --format 'Docker {{.Server.Version}}' || { echo "Docker no está corriendo"; exit 1; }
docker compose version

echo "2/4 · Borrando cualquier corrida anterior (contenedores y volúmenes)…"
docker compose down -v --remove-orphans

echo "3/4 · Levantando db + api (la primera vez descarga imágenes y módulos)…"
docker compose up -d
for i in $(seq 1 120); do
  if curl -s localhost:8080/salud | grep -q '"ok"'; then echo "   API lista en ${i}s"; break; fi
  sleep 1
  [ "$i" = 120 ] && { echo "La API no respondió; revisa: docker compose logs api"; exit 1; }
done

echo "4/4 · Prueba de humo de todos los endpoints…"
./scripts/probar_crud.sh

echo
echo "Listo. La prueba modificó datos: para dejar la semilla limpia antes de clase:"
echo "   docker compose down -v && docker compose up -d"
