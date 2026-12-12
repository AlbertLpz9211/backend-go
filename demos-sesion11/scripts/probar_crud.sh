#!/usr/bin/env bash
# =============================================================================
# Prueba de humo del CRUD: llama cada endpoint y compara el código HTTP con el
# esperado. Requiere la base RECIÉN sembrada:
#   docker compose down -v && docker compose up -d && ./scripts/probar_crud.sh
# =============================================================================
set -u
API="${API:-http://localhost:8080}"
ok=0; mal=0

# probar "descripción" CÓDIGO_ESPERADO MÉTODO RUTA [CUERPO_JSON]
probar() {
  local desc="$1" quiero="$2" metodo="$3" ruta="$4" cuerpo="${5:-}"
  local args=(-s -o /tmp/probar_cuerpo.json -w '%{http_code}' -X "$metodo" "$API$ruta")
  [ -n "$cuerpo" ] && args+=(-H 'Content-Type: application/json' -d "$cuerpo")
  local codigo; codigo=$(curl "${args[@]}")
  if [ "$codigo" = "$quiero" ]; then
    ok=$((ok+1)); printf '  ✔ %-3s %-6s %-40s %s\n' "$codigo" "$metodo" "$ruta" "$desc"
  else
    mal=$((mal+1)); printf '  ✘ %-3s %-6s %-40s %s (quería %s)\n' "$codigo" "$metodo" "$ruta" "$desc" "$quiero"
    printf '      cuerpo: %s\n' "$(cat /tmp/probar_cuerpo.json)"
  fi
}

# Espera a que la API conteste (compilar tarda unos segundos la primera vez).
for _ in $(seq 1 60); do curl -s "$API/salud" >/dev/null && break; sleep 1; done

echo "== Salud"
probar "la base responde"                 200 GET    /salud

echo "== Autores"
probar "listar (5 de la semilla)"         200 GET    "/autores"
probar "buscar por texto"                 200 GET    "/autores?q=garc"
probar "crear"                            201 POST   /autores '{"nombre":"Rosario Castellanos","nacionalidad":"mexicana"}'
probar "nombre de 1 letra"                422 POST   /autores '{"nombre":"X"}'
probar "JSON roto"                        400 POST   /autores '{"nombre":'
probar "leer el creado (id 6)"            200 GET    /autores/6
probar "leer inexistente"                 404 GET    /autores/9999
probar "actualizar"                       200 PUT    /autores/6 '{"nombre":"Rosario Castellanos Figueroa","nacionalidad":"mexicana"}'
probar "borrar autor CON libros"          409 DELETE /autores/1

echo "== Libros: CREATE"
probar "crear con ISBN con guiones"       201 POST   /libros '{"titulo":"Balún Canán","autor_id":6,"isbn":"978-607-1005-55-7","anio":1957,"copias":2}'
probar "ISBN repetido (normalizado)"      409 POST   /libros '{"titulo":"Otro","autor_id":6,"isbn":"9786071005557","anio":1960,"copias":1}'
probar "ISBN con verificador malo"        422 POST   /libros '{"titulo":"Otro","autor_id":6,"isbn":"9786071005558","anio":1960,"copias":1}'
probar "autor inexistente"                422 POST   /libros '{"titulo":"Huérfano","autor_id":9999,"anio":2000,"copias":1}'
probar "año imposible"                    422 POST   /libros '{"titulo":"Futuro","autor_id":6,"anio":3000,"copias":1}'
probar "intento de mandar el id"          400 POST   /libros '{"id":1,"titulo":"Pirata","autor_id":6,"anio":2000}'

echo "== Libros: READ"
probar "leer uno con su autor"            200 GET    /libros/1
probar "leer inexistente"                 404 GET    /libros/9999
probar "id no numérico"                   400 GET    /libros/abc
probar "listar página 2 de 5"             200 GET    "/libros?pagina=2&tam=5"
probar "filtrar por autor y orden"        200 GET    "/libros?autor_id=4&orden=-anio"
probar "rango de años"                    200 GET    "/libros?anio_desde=1960&anio_hasta=1970"
probar "texto completo (plural→singular)" 200 GET    "/libros?q=muertes"
probar "solo con stock"                   200 GET    "/libros?con_stock=true"
probar "orden malicioso"                  400 GET    "/libros?orden=titulo%3BDROP%20TABLE%20libros"
probar "tam gigante"                      400 GET    "/libros?tam=100000"
probar "página que desborda el OFFSET"    400 GET    "/libros?pagina=9223372036854775807"

echo "== Libros: UPDATE"
probar "PUT completo"                     200 PUT    /libros/16 '{"titulo":"Balún Canán","autor_id":6,"isbn":"9786071005557","anio":1957,"copias":4}'
probar "PUT incompleto (falta anio)"      422 PUT    /libros/16 '{"titulo":"Balún Canán","autor_id":6}'
probar "PATCH solo copias"                200 PATCH  /libros/16 '{"copias":3}'
probar "PATCH a inexistente"              404 PATCH  /libros/9999 '{"copias":3}'
probar "copias < prestados (libro 1)"     409 PATCH  /libros/1 '{"copias":0}'

echo "== Préstamos (transacción)"
probar "prestar libro 12 (1 copia)"       201 POST   /prestamos '{"libro_id":12,"usuario_id":1}'
probar "otro usuario, sin stock"          409 POST   /prestamos '{"libro_id":12,"usuario_id":2}'
probar "mismo libro al mismo usuario"     409 POST   /prestamos '{"libro_id":1,"usuario_id":1}'
probar "usuario inexistente"              422 POST   /prestamos '{"libro_id":2,"usuario_id":999}'
probar "días fuera de rango"              422 POST   /prestamos '{"libro_id":2,"usuario_id":1,"dias":90}'
probar "listar activos"                   200 GET    "/prestamos?activos=true"
probar "devolver el préstamo 4"           200 POST   /prestamos/4/devolucion
probar "devolver otra vez"                409 POST   /prestamos/4/devolucion
probar "devolver inexistente"             404 POST   /prestamos/9999/devolucion

echo "== Libros: DELETE"
probar "borrar libro con préstamos"       409 DELETE /libros/1
probar "borrar libro sin préstamos"       204 DELETE /libros/16
probar "ya no existe"                     404 GET    /libros/16
probar "borrar otra vez"                  404 DELETE /libros/16
probar "ahora sí: borrar autor sin libros" 204 DELETE /autores/6

echo
echo "Resultado: $ok correctas, $mal incorrectas"
[ "$mal" -eq 0 ]
