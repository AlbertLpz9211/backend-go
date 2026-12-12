-- Costo de ESCRITURA de los indices de trigramas (sesion 23). Mide, con EXPLAIN ANALYZE,
-- actualizar el titulo de 5 000 tareas y despues insertar 20 000 tareas, en dos
-- escenarios dentro de una transaccion que SIEMPRE se revierte (ROLLBACK): ni los datos ni
-- los indices cambian. DROP INDEX es transaccional en Postgres: dentro de la transaccion
-- "sin indices" los quita y el ROLLBACK los devuelve.
\echo '=== CON los indices de trigramas ==='
BEGIN;
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF) UPDATE tareas SET titulo = titulo || ' x' WHERE id IN (SELECT id FROM tareas WHERE usuario_id = 14 LIMIT 5000);
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF) INSERT INTO tareas (usuario_id, titulo, descripcion) SELECT 14, 'Prueba de escritura ' || i, 'Descripción de relleno ' || i FROM generate_series(1, 20000) AS i;
ROLLBACK;
\echo '=== SIN los indices de trigramas ==='
BEGIN;
DROP INDEX idx_tareas_titulo_trgm;
DROP INDEX idx_tareas_descripcion_trgm;
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF) UPDATE tareas SET titulo = titulo || ' x' WHERE id IN (SELECT id FROM tareas WHERE usuario_id = 14 LIMIT 5000);
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF) INSERT INTO tareas (usuario_id, titulo, descripcion) SELECT 14, 'Prueba de escritura ' || i, 'Descripción de relleno ' || i FROM generate_series(1, 20000) AS i;
ROLLBACK;
