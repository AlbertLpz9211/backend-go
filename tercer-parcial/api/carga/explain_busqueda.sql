-- EXPLAIN ANALYZE de las dos consultas de la busqueda sin acentos (usuario 14, q=presentacion),
-- escritas igual que las arma el repositorio (con literales en vez de $n para poder leer el plan).
\echo '=== COUNT del total (con texto) ==='
EXPLAIN (ANALYZE, BUFFERS) SELECT COUNT(*) FROM tareas WHERE usuario_id = 14 AND (translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE '%presentacion%' ESCAPE '\' OR translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE '%presentacion%' ESCAPE '\');
\echo '=== LISTADO (con texto, pagina 1, -creada) ==='
EXPLAIN (ANALYZE, BUFFERS) SELECT id, titulo, descripcion, prioridad, completada, vence, creada, actualizada FROM tareas WHERE usuario_id = 14 AND (translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE '%presentacion%' ESCAPE '\' OR translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE '%presentacion%' ESCAPE '\') ORDER BY creada DESC, id DESC LIMIT 20 OFFSET 0;
