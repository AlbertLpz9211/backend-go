#!/usr/bin/env bash
# =============================================================================
# Prueba de humo de TODOS los endpoints de la API (paso 4: autenticacion, salud
# profunda, /metrics y limite de tasa del login).
#
# Uso:   ./scripts/probar_api.sh            (API en http://localhost:8080)
#        API=http://localhost:8081 ./scripts/probar_api.sh
#
# Es IDEMPOTENTE: se puede correr muchas veces seguidas sobre la misma base.
#   - No incrusta ids: cada id sale de la cabecera Location de un POST.
#   - El caso del 429 usa un correo NUEVO en cada corrida: el contador de intentos es
#     por correo+IP, asi que una corrida no contamina a la siguiente.
#   - Cada corrida registra dos usuarios NUEVOS (correo con marca de tiempo y numero
#     aleatorio), asi que parte siempre de cero tareas y los resultados no dependen
#     de lo que dejaron corridas anteriores.
#
# Sale con codigo 0 si todo coincide con lo esperado y 1 si algo falla.
# =============================================================================
set -u

API="${API:-http://localhost:8080}"
PASS=0
FAIL=0
RESP_BODY=$(mktemp)
RESP_HDRS=$(mktemp)
trap 'rm -f "$RESP_BODY" "$RESP_HDRS"' EXIT

# Registra un resultado (correcto o fallido).
ok()  { echo "✔ $1"; PASS=$((PASS + 1)); }
mal() { echo "✘ $1"; FAIL=$((FAIL + 1)); }

# probar "descripcion" CODIGO_ESPERADO METODO RUTA [CUERPO] [TOKEN]
# Deja el cuerpo de la respuesta en $RESP_BODY y las cabeceras en $RESP_HDRS.
probar() {
  local desc="$1" esperado="$2" metodo="$3" ruta="$4" cuerpo="${5:-}" token="${6:-}"
  local args=(-s -o "$RESP_BODY" -D "$RESP_HDRS" -w '%{http_code}' -X "$metodo")
  [ -n "$cuerpo" ] && args+=(-H "Content-Type: application/json" -d "$cuerpo")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  local codigo
  codigo=$(curl "${args[@]}" "${API}${ruta}")
  if [ "$codigo" = "$esperado" ]; then
    ok "$desc ($codigo)"
  else
    mal "$desc: esperado $esperado, obtenido $codigo"
    cat "$RESP_BODY"; echo ""
  fi
}

# cuerpo_contiene "descripcion" "fragmento": revisa el ultimo cuerpo recibido.
cuerpo_contiene() {
  if grep -q -F -- "$2" "$RESP_BODY"; then ok "$1"; else mal "$1: no aparece $2 en $(cat "$RESP_BODY")"; fi
}

# Extrae un valor de texto de un JSON plano:  extraer_texto token  < cuerpo
extraer_texto() { sed -nE 's/.*"'"$1"'":"([^"]*)".*/\1/p' "$RESP_BODY" | head -1; }
# Extrae el id numerico de la cabecera Location (/api/tareas/<id>).
extraer_id_location() { tr -d '\r' < "$RESP_HDRS" | grep -i '^location:' | sed -E 's#.*/api/tareas/([0-9]+).*#\1#'; }

echo "Esperando a ${API}/salud (maximo 60 s)..."
listo=0
for _ in $(seq 1 60); do
  if [ "$(curl -s -o /dev/null -w '%{http_code}' "${API}/salud")" = "200" ]; then listo=1; break; fi
  sleep 1
done
if [ "$listo" -ne 1 ]; then echo "✘ La API no respondio 200 en /salud tras 60 s"; exit 1; fi

MARCA="$(date +%s)-$RANDOM"
CORREO_A="humo-a-${MARCA}@ung.mx"
CORREO_B="humo-b-${MARCA}@ung.mx"
CLAVE="clave-de-humo-123"

echo; echo "== Salud =="
probar "GET /salud" 200 GET /salud
cuerpo_contiene "/salud trae estado ok" '"estado":"ok"'
cuerpo_contiene "/salud trae bd ok" '"bd":"ok"'
probar "GET /salud/vivo (el proceso respira)" 200 GET /salud/vivo
cuerpo_contiene "/salud/vivo dice vivo" '"estado":"vivo"'
if tr -d '\r' < "$RESP_HDRS" | grep -qi '^x-request-id: .\+'; then ok "la respuesta trae X-Request-ID"; else mal "falta X-Request-ID"; fi
# Un id mandado por el cliente se respeta (la trazabilidad depende de esto).
curl -s -o /dev/null -D "$RESP_HDRS" -H 'X-Request-ID: humo-trazabilidad-1' "${API}/salud/vivo"
if tr -d '\r' < "$RESP_HDRS" | grep -qi '^x-request-id: humo-trazabilidad-1$'; then ok "X-Request-ID del cliente respetado"; else mal "no se respeto el X-Request-ID del cliente"; fi

echo; echo "== /metrics (abierto solo en desarrollo; con METRICS_TOKEN pide credencial; si no, 404) =="
codigo_m=$(curl -s -o "$RESP_BODY" -w '%{http_code}' ${METRICS_TOKEN:+-H "Authorization: Bearer $METRICS_TOKEN"} "${API}/metrics")
case "$codigo_m" in
  200)
    ok "GET /metrics (200)"
    for familia in http_peticiones_total http_duracion_segundos_bucket http_en_vuelo go_goroutines; do
      cuerpo_contiene "/metrics trae $familia" "$familia"
    done
    if grep -q 'ruta="/api/tareas/[0-9]' "$RESP_BODY"; then mal "cardinalidad: hay etiquetas con un id concreto"; else ok "cardinalidad controlada: ninguna etiqueta por id"; fi ;;
  401|404) ok "GET /metrics no es publico ($codigo_m): defina METRICS_TOKEN en el entorno de este script para leerlo" ;;
  *) mal "GET /metrics: codigo inesperado $codigo_m" ;;
esac

echo; echo "== Registro =="
probar "POST /api/auth/registro usuario A" 201 POST /api/auth/registro "{\"nombre\":\"Humo A\",\"correo\":\"${CORREO_A}\",\"contrasena\":\"${CLAVE}\"}"
cuerpo_contiene "el registro devuelve el correo" "\"correo\":\"${CORREO_A}\""
if grep -q -i 'contrasena\|hash' "$RESP_BODY"; then mal "el registro NO debe devolver contrasena ni hash"; else ok "el registro no devuelve contrasena ni hash"; fi
probar "POST /api/auth/registro usuario B" 201 POST /api/auth/registro "{\"nombre\":\"Humo B\",\"correo\":\"${CORREO_B}\",\"contrasena\":\"${CLAVE}\"}"
probar "POST /api/auth/registro correo repetido" 409 POST /api/auth/registro "{\"nombre\":\"Otra\",\"correo\":\"$(echo "$CORREO_A" | tr '[:lower:]' '[:upper:]')\",\"contrasena\":\"${CLAVE}\"}"
probar "POST /api/auth/registro datos invalidos" 422 POST /api/auth/registro '{"nombre":"","correo":"no-es-correo","contrasena":"corta"}'
cuerpo_contiene "el 422 trae campos por campo" '"campos"'
probar "POST /api/auth/registro JSON roto" 400 POST /api/auth/registro '{"nombre":'

echo; echo "== Login y usuario actual =="
probar "POST /api/auth/login usuario A" 200 POST /api/auth/login "{\"correo\":\"${CORREO_A}\",\"contrasena\":\"${CLAVE}\"}"
TOKEN_A=$(extraer_texto token)
cuerpo_contiene "el login trae expira_en" '"expira_en"'
[ -n "$TOKEN_A" ] && ok "token de A obtenido" || mal "no se obtuvo el token de A"
probar "POST /api/auth/login usuario B" 200 POST /api/auth/login "{\"correo\":\"${CORREO_B}\",\"contrasena\":\"${CLAVE}\"}"
TOKEN_B=$(extraer_texto token)
probar "POST /api/auth/login contrasena mala" 401 POST /api/auth/login "{\"correo\":\"${CORREO_A}\",\"contrasena\":\"equivocada-123\"}"
MENSAJE_1=$(cat "$RESP_BODY")
probar "POST /api/auth/login correo inexistente" 401 POST /api/auth/login "{\"correo\":\"nadie-${MARCA}@ung.mx\",\"contrasena\":\"${CLAVE}\"}"
if [ "$MENSAJE_1" = "$(cat "$RESP_BODY")" ]; then ok "mismo mensaje para correo inexistente y contrasena mala"; else mal "los mensajes de login 401 deben ser identicos"; fi
probar "POST /api/auth/login JSON roto" 400 POST /api/auth/login '{"correo":'
probar "GET /api/auth/yo con token" 200 GET /api/auth/yo "" "$TOKEN_A"
cuerpo_contiene "yo devuelve a A" "\"correo\":\"${CORREO_A}\""
probar "GET /api/auth/yo sin token" 401 GET /api/auth/yo
probar "GET /api/auth/yo token basura" 401 GET /api/auth/yo "" "esto.no.es-un-jwt"
probar "GET /api/auth/yo firma alterada" 401 GET /api/auth/yo "" "${TOKEN_A%.*}.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

echo; echo "== Rutas de tareas protegidas (sin token = 401) =="
probar "GET /api/tareas sin token" 401 GET /api/tareas
probar "GET /api/tareas/resumen sin token" 401 GET /api/tareas/resumen
probar "POST /api/tareas sin token" 401 POST /api/tareas '{"titulo":"Sin sesion","prioridad":"alta"}'
probar "GET /api/tareas/1 sin token" 401 GET /api/tareas/1
probar "DELETE /api/tareas/1 sin token" 401 DELETE /api/tareas/1

echo; echo "== Usuario nuevo: sin tareas =="
probar "GET /api/tareas (A, vacio)" 200 GET /api/tareas "" "$TOKEN_A"
cuerpo_contiene "A empieza con total 0" '"total":0'
probar "GET /api/tareas/resumen (A, vacio)" 200 GET /api/tareas/resumen "" "$TOKEN_A"
cuerpo_contiene "resumen en ceros" '{"total":0,"pendientes":0,"completadas":0,"vencidas":0}'

echo; echo "== Crear (ids tomados de Location) =="
probar "POST /api/tareas valido" 201 POST /api/tareas '{"titulo":"Nueva tarea de prueba","descripcion":"Creada desde script","prioridad":"alta","vence":"2099-02-01"}' "$TOKEN_A"
ID=$(extraer_id_location)
if [ -n "$ID" ]; then ok "cabecera Location legible: /api/tareas/$ID"; else mal "falta cabecera Location legible"; ID=0; fi
probar "POST /api/tareas vencida (fecha pasada)" 201 POST /api/tareas '{"titulo":"Tarea vencida","prioridad":"media","vence":"2000-01-01"}' "$TOKEN_A"
probar "POST /api/tareas ya completable" 201 POST /api/tareas '{"titulo":"Tarea para completar","prioridad":"baja"}' "$TOKEN_A"
ID_COMPLETAR=$(extraer_id_location)
probar "PATCH /api/tareas/$ID_COMPLETAR completada" 200 PATCH "/api/tareas/$ID_COMPLETAR" '{"completada":true}' "$TOKEN_A"
probar "POST /api/tareas titulo corto" 422 POST /api/tareas '{"titulo":"a","prioridad":"media"}' "$TOKEN_A"
probar "POST /api/tareas JSON roto" 400 POST /api/tareas '{"titulo":' "$TOKEN_A"

echo; echo "== Resumen (con cache) =="
probar "GET /api/tareas/resumen (frio)" 200 GET /api/tareas/resumen "" "$TOKEN_A"
cuerpo_contiene "resumen: 3 tareas, 2 pendientes, 1 completada, 1 vencida" '{"total":3,"pendientes":2,"completadas":1,"vencidas":1}'
probar "GET /api/tareas/resumen (caliente)" 200 GET /api/tareas/resumen "" "$TOKEN_A"
cuerpo_contiene "resumen identico desde la cache" '{"total":3,"pendientes":2,"completadas":1,"vencidas":1}'
probar "POST /api/tareas (invalida la cache)" 201 POST /api/tareas '{"titulo":"Otra tarea mas","prioridad":"alta"}' "$TOKEN_A"
ID_EXTRA=$(extraer_id_location)
probar "GET /api/tareas/resumen tras escribir" 200 GET /api/tareas/resumen "" "$TOKEN_A"
cuerpo_contiene "el resumen refleja la escritura (cache invalidada)" '{"total":4,"pendientes":3,"completadas":1,"vencidas":1}'

echo; echo "== Leer y listar =="
probar "GET /api/tareas (listar)" 200 GET /api/tareas "" "$TOKEN_A"
probar "GET /api/tareas?estado=pendiente" 200 GET "/api/tareas?estado=pendiente" "" "$TOKEN_A"
probar "GET /api/tareas?q=prueba" 200 GET "/api/tareas?q=prueba" "" "$TOKEN_A"
probar "GET /api/tareas?orden=-prioridad" 200 GET "/api/tareas?orden=-prioridad" "" "$TOKEN_A"
probar "GET /api/tareas?limite=100" 200 GET "/api/tareas?limite=100" "" "$TOKEN_A"
probar "GET /api/tareas?estado=cualquiera" 400 GET "/api/tareas?estado=cualquiera" "" "$TOKEN_A"
probar "GET /api/tareas?orden=raro" 400 GET "/api/tareas?orden=raro" "" "$TOKEN_A"
probar "GET /api/tareas?pagina=0" 400 GET "/api/tareas?pagina=0" "" "$TOKEN_A"
probar "GET /api/tareas?limite=101" 400 GET "/api/tareas?limite=101" "" "$TOKEN_A"
probar "GET /api/tareas?limite=abc" 400 GET "/api/tareas?limite=abc" "" "$TOKEN_A"
probar "GET /api/tareas/$ID" 200 GET "/api/tareas/$ID" "" "$TOKEN_A"
probar "GET /api/tareas/999999999 inexistente" 404 GET /api/tareas/999999999 "" "$TOKEN_A"
probar "GET /api/tareas/abc" 400 GET /api/tareas/abc "" "$TOKEN_A"

echo; echo "== Aislamiento por usuario (IDOR/BOLA): B no puede tocar lo de A =="
probar "GET /api/tareas/$ID como B" 404 GET "/api/tareas/$ID" "" "$TOKEN_B"
probar "PUT /api/tareas/$ID como B" 404 PUT "/api/tareas/$ID" '{"titulo":"Hackeada por B","descripcion":"","completada":true,"prioridad":"baja","vence":null}' "$TOKEN_B"
probar "PATCH /api/tareas/$ID como B" 404 PATCH "/api/tareas/$ID" '{"completada":true}' "$TOKEN_B"
probar "DELETE /api/tareas/$ID como B" 404 DELETE "/api/tareas/$ID" "" "$TOKEN_B"
probar "GET /api/tareas como B (lista vacia)" 200 GET /api/tareas "" "$TOKEN_B"
cuerpo_contiene "B no ve las tareas de A (total 0)" '"total":0'
probar "GET /api/tareas/resumen como B" 200 GET /api/tareas/resumen "" "$TOKEN_B"
cuerpo_contiene "el resumen de B esta en ceros" '{"total":0,"pendientes":0,"completadas":0,"vencidas":0}'
probar "GET /api/tareas/$ID como A (sigue intacta)" 200 GET "/api/tareas/$ID" "" "$TOKEN_A"
cuerpo_contiene "la tarea de A conserva su titulo" '"titulo":"Nueva tarea de prueba"'

echo; echo "== Actualizar y borrar =="
probar "PUT /api/tareas/$ID completo" 200 PUT "/api/tareas/$ID" '{"titulo":"Tarea actualizada","descripcion":"Detalle actualizado","completada":false,"prioridad":"alta","vence":"2099-02-15"}' "$TOKEN_A"
probar "PUT /api/tareas/999999999 inexistente" 404 PUT /api/tareas/999999999 '{"titulo":"Inexistente","descripcion":"","completada":false,"prioridad":"baja","vence":null}' "$TOKEN_A"
probar "PUT /api/tareas/$ID sin prioridad" 422 PUT "/api/tareas/$ID" '{"titulo":"Sin prioridad","descripcion":"","completada":false}' "$TOKEN_A"
probar "PATCH /api/tareas/$ID completada" 200 PATCH "/api/tareas/$ID" '{"completada":true}' "$TOKEN_A"
probar "PATCH /api/tareas/999999999 inexistente" 404 PATCH /api/tareas/999999999 '{"completada":true}' "$TOKEN_A"
probar "PATCH /api/tareas/$ID titulo vacio" 422 PATCH "/api/tareas/$ID" '{"titulo":""}' "$TOKEN_A"
probar "DELETE /api/tareas/$ID" 204 DELETE "/api/tareas/$ID" "" "$TOKEN_A"
probar "DELETE /api/tareas/$ID repetido" 404 DELETE "/api/tareas/$ID" "" "$TOKEN_A"
probar "DELETE /api/tareas/$ID_EXTRA" 204 DELETE "/api/tareas/$ID_EXTRA" "" "$TOKEN_A"
probar "GET /api/tareas/resumen tras borrar" 200 GET /api/tareas/resumen "" "$TOKEN_A"
cuerpo_contiene "el resumen refleja los borrados (cache invalidada)" '{"total":2,"pendientes":1,"completadas":1,"vencidas":1}'

echo; echo "== Usuario de la semilla (solo si la base se inicializo con semilla.sql) =="
codigo_demo=$(curl -s -o "$RESP_BODY" -w '%{http_code}' -X POST -H "Content-Type: application/json" \
  -d '{"correo":"demo@ung.mx","contrasena":"demo1234"}' "${API}/api/auth/login")
if [ "$codigo_demo" = "200" ]; then
  ok "POST /api/auth/login demo@ung.mx (200)"
  TOKEN_DEMO=$(extraer_texto token)
  probar "GET /api/tareas/27 (tarea de otro@ung.mx) como demo" 404 GET /api/tareas/27 "" "$TOKEN_DEMO"
  probar "GET /api/tareas?limite=1 como demo" 200 GET "/api/tareas?limite=1" "" "$TOKEN_DEMO"
  cuerpo_contiene "demo ve sus 25 tareas de semilla (no las 27)" '"total":25'
else
  echo "- (omitido) demo@ung.mx no existe: la base no se inicializo con semilla.sql"
fi

echo; echo "== Limite de tasa del login (429 al sexto intento fallido, con Retry-After) =="
CORREO_L="limite-${MARCA}@ung.mx"   # correo nuevo: el contador de esta corrida parte de cero
for n in 1 2 3 4 5; do
  probar "login fallido $n/5" 401 POST /api/auth/login "{\"correo\":\"${CORREO_L}\",\"contrasena\":\"mala-${n}\"}"
done
probar "login fallido 6 -> bloqueado" 429 POST /api/auth/login "{\"correo\":\"${CORREO_L}\",\"contrasena\":\"mala-6\"}"
RETRY=$(tr -d '\r' < "$RESP_HDRS" | grep -i '^retry-after:' | sed -E 's/^[^:]+: *//')
if printf '%s' "$RETRY" | grep -Eq '^[0-9]+$' && [ "$RETRY" -ge 1 ]; then ok "el 429 trae Retry-After en segundos enteros ($RETRY)"; else mal "Retry-After ausente o no numerico: '$RETRY'"; fi
cuerpo_contiene "el 429 explica el motivo" '"codigo":"demasiados_intentos"'
probar "login 7 sigue bloqueado" 429 POST /api/auth/login "{\"correo\":\"${CORREO_L}\",\"contrasena\":\"mala-7\"}"
# El CORS debe EXPONER Retry-After en la respuesta real, o JavaScript no la lee.
expuestas=$(curl -s -D - -o /dev/null -X POST -H "Origin: http://localhost:5173" -H "Content-Type: application/json" \
  -d "{\"correo\":\"${CORREO_L}\",\"contrasena\":\"x\"}" "${API}/api/auth/login" | tr -d '\r' | grep -i '^access-control-expose-headers:')
if printf '%s' "$expuestas" | grep -qi 'retry-after'; then ok "Access-Control-Expose-Headers contiene Retry-After en el 429"; else mal "Retry-After no esta expuesto por CORS: '$expuestas'"; fi
# Un correo distinto no queda bloqueado por los fallos de otro.
probar "otro correo no esta bloqueado" 401 POST /api/auth/login "{\"correo\":\"otro-${MARCA}@ung.mx\",\"contrasena\":\"mala\"}"
# Un login correcto limpia el contador de ese correo.
probar "login correcto de A (limpia su contador)" 200 POST /api/auth/login "{\"correo\":\"${CORREO_A}\",\"contrasena\":\"${CLAVE}\"}"

echo; echo "== CORS =="
opt_code=$(curl -s -o "$RESP_BODY" -w '%{http_code}' -X OPTIONS \
  -H "Origin: http://localhost:5173" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: authorization,content-type" \
  "${API}/api/tareas")
if [ "$opt_code" = "204" ] || [ "$opt_code" = "200" ]; then ok "Preflight OPTIONS /api/tareas sin token ($opt_code)"; else mal "Preflight OPTIONS /api/tareas: esperado 204 o 200, obtenido $opt_code"; fi
cors_hdrs=$(curl -s -D - -o /dev/null -H "Origin: http://localhost:5173" -H "Authorization: Bearer $TOKEN_A" "${API}/api/tareas" | tr -d '\r')
if printf '%s\n' "$cors_hdrs" | grep -qi '^access-control-expose-headers:.*location'; then ok "Access-Control-Expose-Headers contiene Location"; else mal "Access-Control-Expose-Headers no contiene Location"; fi

echo ""
echo "Resumen: $PASS correctas, $FAIL fallidas"
[ "$FAIL" -eq 0 ]
