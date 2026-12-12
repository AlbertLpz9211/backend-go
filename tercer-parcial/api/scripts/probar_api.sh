#!/usr/bin/env bash
set -u

API="${API:-http://localhost:8080}"
PASS=0
FAIL=0
RESP_BODY=$(mktemp)

trap 'rm -f "$RESP_BODY"' EXIT

probar() {
  local desc="$1"
  local esperado="$2"
  local metodo="$3"
  local ruta="$4"
  local cuerpo="${5:-}"
  local codigo

  if [ -n "$cuerpo" ]; then
    codigo=$(curl -s -o "$RESP_BODY" -w '%{http_code}' -X "$metodo" \
      -H "Content-Type: application/json" \
      -d "$cuerpo" \
      "${API}${ruta}")
  else
    codigo=$(curl -s -o "$RESP_BODY" -w '%{http_code}' -X "$metodo" \
      "${API}${ruta}")
  fi

  if [ "$codigo" = "$esperado" ]; then
    echo "✔ $desc ($codigo)"
    PASS=$((PASS + 1))
  else
    echo "✘ $desc: esperado $esperado, obtenido $codigo"
    cat "$RESP_BODY"
    echo ""
    FAIL=$((FAIL + 1))
  fi
}

echo "Esperando a ${API}/salud (maximo 60 s)..."
listo=0
for _ in $(seq 1 60); do
  if [ "$(curl -s -o /dev/null -w '%{http_code}' "${API}/salud")" = "200" ]; then
    listo=1
    break
  fi
  sleep 1
done

if [ "$listo" -ne 1 ]; then
  echo "✘ La API no respondio 200 en /salud tras 60 s"
  exit 1
fi

probar "GET /salud" 200 GET /salud
probar "GET /api/tareas (listar)" 200 GET /api/tareas
probar "GET /api/tareas?estado=pendiente" 200 GET "/api/tareas?estado=pendiente"
probar "GET /api/tareas?q=revision" 200 GET "/api/tareas?q=revision"
probar "GET /api/tareas?orden=-prioridad" 200 GET "/api/tareas?orden=-prioridad"
probar "GET /api/tareas?limite=100" 200 GET "/api/tareas?limite=100"
probar "GET /api/tareas?estado=cualquiera" 400 GET "/api/tareas?estado=cualquiera"
probar "GET /api/tareas?orden=raro" 400 GET "/api/tareas?orden=raro"
probar "GET /api/tareas?pagina=0" 400 GET "/api/tareas?pagina=0"
probar "GET /api/tareas?limite=101" 400 GET "/api/tareas?limite=101"
probar "GET /api/tareas?limite=abc" 400 GET "/api/tareas?limite=abc"
probar "GET /api/tareas/1" 200 GET /api/tareas/1
probar "GET /api/tareas/9999" 404 GET /api/tareas/9999
probar "GET /api/tareas/abc" 400 GET /api/tareas/abc

post_out=$(curl -s -i -X POST \
  -H "Content-Type: application/json" \
  -d '{"titulo":"Nueva tarea de prueba","descripcion":"Creada desde script","prioridad":"alta","vence":"2027-02-01"}' \
  "${API}/api/tareas" | tr -d '\r')
post_code=$(printf '%s\n' "$post_out" | awk 'NR==1 {print $2}')
if [ "$post_code" = "201" ]; then
  echo "✔ POST /api/tareas valido (201)"
  PASS=$((PASS + 1))
else
  echo "✘ POST /api/tareas valido: esperado 201, obtenido $post_code"
  printf '%s\n' "$post_out"
  FAIL=$((FAIL + 1))
fi

# El id de la tarea creada se toma de la cabecera Location: asi el script se
# puede correr muchas veces sobre la misma base sin romperse.
ID=$(printf '%s\n' "$post_out" | grep -i '^location:' | sed -E 's#.*/api/tareas/([0-9]+).*#\1#')
if [ -n "$ID" ]; then
  echo "✔ Cabecera Location: /api/tareas/$ID"
  PASS=$((PASS + 1))
else
  echo "✘ Falta cabecera Location legible"
  printf '%s\n' "$post_out"
  FAIL=$((FAIL + 1))
  ID=0
fi

probar "POST /api/tareas titulo corto" 422 POST /api/tareas '{"titulo":"a","prioridad":"media"}'
probar "POST /api/tareas JSON roto" 400 POST /api/tareas '{"titulo":'
probar "PUT /api/tareas/$ID completo" 200 PUT /api/tareas/$ID '{"titulo":"Tarea actualizada","descripcion":"Detalle actualizado","completada":false,"prioridad":"alta","vence":"2027-02-15"}'
probar "PUT /api/tareas/9999 inexistente" 404 PUT /api/tareas/9999 '{"titulo":"Inexistente","descripcion":"","completada":false,"prioridad":"baja","vence":null}'
probar "PUT /api/tareas/$ID sin prioridad" 422 PUT /api/tareas/$ID '{"titulo":"Sin prioridad","descripcion":"","completada":false}'
probar "PATCH /api/tareas/$ID completada" 200 PATCH /api/tareas/$ID '{"completada":true}'
probar "PATCH /api/tareas/9999 inexistente" 404 PATCH /api/tareas/9999 '{"completada":true}'
probar "PATCH /api/tareas/$ID titulo vacio" 422 PATCH /api/tareas/$ID '{"titulo":""}'
probar "DELETE /api/tareas/$ID" 204 DELETE /api/tareas/$ID
probar "DELETE /api/tareas/$ID repetido" 404 DELETE /api/tareas/$ID

opt_code=$(curl -s -o "$RESP_BODY" -w '%{http_code}' -X OPTIONS \
  -H "Origin: http://localhost:5173" \
  -H "Access-Control-Request-Method: POST" \
  "${API}/api/tareas")
if [ "$opt_code" = "204" ] || [ "$opt_code" = "200" ]; then
  echo "✔ Preflight OPTIONS /api/tareas ($opt_code)"
  PASS=$((PASS + 1))
else
  echo "✘ Preflight OPTIONS /api/tareas: esperado 204 o 200, obtenido $opt_code"
  FAIL=$((FAIL + 1))
fi

cors_hdrs=$(curl -s -D - -o /dev/null -H "Origin: http://localhost:5173" "${API}/api/tareas" | tr -d '\r')
if printf '%s\n' "$cors_hdrs" | grep -qi '^access-control-expose-headers:.*location'; then
  echo "✔ Access-Control-Expose-Headers contiene Location"
  PASS=$((PASS + 1))
else
  echo "✘ Access-Control-Expose-Headers no contiene Location"
  printf '%s\n' "$cors_hdrs"
  FAIL=$((FAIL + 1))
fi

echo ""
echo "Resumen: $PASS correctas, $FAIL fallidas"
if [ "$FAIL" -ne 0 ]; then
  exit 1
fi
