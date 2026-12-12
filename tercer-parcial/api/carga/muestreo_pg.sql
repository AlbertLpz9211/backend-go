-- Muestrea pg_stat_activity 150 veces (cada 0.1 s = 15 s) MIENTRAS corre la carga y
-- cuenta cuantas conexiones estaban ejecutando cada TIPO de consulta. Es un "perfil de
-- CPU" casero de la base: la consulta que aparece mas veces es la que mas tiempo
-- de base se lleva. (Alternativa seria la extension pg_stat_statements, que exige
-- reiniciar Postgres con shared_preload_libraries.)
CREATE TEMP TABLE muestras (tipo text, espera text);
DO $$
BEGIN
  FOR i IN 1..150 LOOP
    PERFORM pg_stat_clear_snapshot();      -- sin esto, dentro de una transaccion se ve siempre la misma foto
    INSERT INTO muestras
    SELECT CASE
      WHEN query LIKE '%COUNT(*) FROM tareas WHERE%translate%' THEN '2 COUNT del total (busqueda con texto)'
      WHEN query LIKE '%COUNT(*) FROM tareas WHERE%'           THEN '1 COUNT del total (sin texto)'
      WHEN query LIKE '%FROM tareas WHERE%translate%ORDER BY%' THEN '4 listado con busqueda de texto'
      WHEN query LIKE '%FROM tareas WHERE%ORDER BY%'           THEN '3 listado (estado/orden/pagina)'
      WHEN query LIKE '%FILTER%'                               THEN '5 resumen'
      WHEN query LIKE 'UPDATE tareas%'                         THEN '6 UPDATE (marcar completada)'
      WHEN query LIKE 'SELECT id, titulo%WHERE id = $1%'       THEN '7 detalle por id'
      ELSE '9 otra: ' || left(regexp_replace(query, '\s+', ' ', 'g'), 40) END,
      coalesce(wait_event_type || ':' || wait_event, 'CPU (sin espera)')
    FROM pg_stat_activity
    WHERE datname = 'tareas' AND state = 'active' AND pid <> pg_backend_pid();
    PERFORM pg_sleep(0.1);
  END LOOP;
END $$;
SELECT tipo, count(*) AS muestras, round(100.0 * count(*) / sum(count(*)) OVER (), 1) AS porcentaje
FROM muestras GROUP BY tipo ORDER BY 2 DESC;

-- Y por que estaban esperando (si no estaban en CPU):
SELECT espera, count(*) AS muestras, round(100.0 * count(*) / sum(count(*)) OVER (), 1) AS porcentaje
FROM muestras GROUP BY espera ORDER BY 2 DESC;
