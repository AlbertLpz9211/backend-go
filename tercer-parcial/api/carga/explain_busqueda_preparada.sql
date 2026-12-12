-- Igual que explain_busqueda.sql pero con PREPARE/EXECUTE, como las manda pgx (con $n).
-- Las 5 primeras ejecuciones usan plan "a medida"; despues Postgres puede pasar a plan generico.
PREPARE cuenta(bigint, text) AS SELECT COUNT(*) FROM tareas WHERE usuario_id = $1 AND (translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE $2 ESCAPE '\' OR translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE $2 ESCAPE '\');
PREPARE lista(bigint, text, int, int) AS SELECT id, titulo, descripcion, prioridad, completada, vence, creada, actualizada FROM tareas WHERE usuario_id = $1 AND (translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE $2 ESCAPE '\' OR translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc') LIKE $2 ESCAPE '\') ORDER BY creada DESC, id DESC LIMIT $3 OFFSET $4;
\echo '--- COUNT, 7 ejecuciones ---'
EXPLAIN (ANALYZE, SUMMARY) EXECUTE cuenta(14, '%presentacion%');
EXPLAIN (ANALYZE, SUMMARY) EXECUTE cuenta(14, '%presentacion%');
EXPLAIN (ANALYZE, SUMMARY) EXECUTE cuenta(14, '%presentacion%');
EXPLAIN (ANALYZE, SUMMARY) EXECUTE cuenta(14, '%presentacion%');
EXPLAIN (ANALYZE, SUMMARY) EXECUTE cuenta(14, '%presentacion%');
EXPLAIN (ANALYZE, SUMMARY) EXECUTE cuenta(14, '%presentacion%');
EXPLAIN (ANALYZE, SUMMARY) EXECUTE cuenta(14, '%presentacion%');
\echo '--- LISTADO, 7 ejecuciones ---'
EXPLAIN (ANALYZE, SUMMARY) EXECUTE lista(14, '%presentacion%', 20, 0);
EXPLAIN (ANALYZE, SUMMARY) EXECUTE lista(14, '%presentacion%', 20, 0);
EXPLAIN (ANALYZE, SUMMARY) EXECUTE lista(14, '%presentacion%', 20, 0);
EXPLAIN (ANALYZE, SUMMARY) EXECUTE lista(14, '%presentacion%', 20, 0);
EXPLAIN (ANALYZE, SUMMARY) EXECUTE lista(14, '%presentacion%', 20, 0);
EXPLAIN (ANALYZE, SUMMARY) EXECUTE lista(14, '%presentacion%', 20, 0);
EXPLAIN (ANALYZE, SUMMARY) EXECUTE lista(14, '%presentacion%', 20, 0);
