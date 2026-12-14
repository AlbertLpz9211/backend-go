-- =============================================================================
-- Volumen realista para la prueba de carga (sesion 23).
--
-- La semilla del laboratorio tiene 27 tareas: con tan pocas filas, Postgres lee la
-- tabla completa en microsegundos y NINGUNA consulta se ve lenta, haya o no indice.
-- Para medir de verdad hace falta volumen. Este script agrega:
--   * 20 usuarios  carga01@carga.ung.mx ... carga20@carga.ung.mx  (contrasena: demo1234,
--     el mismo hash bcrypt que demo@ung.mx; asi k6 inicia sesion con todos)
--   * 200 000 tareas repartidas en partes IGUALES: 10 000 por usuario
-- Es DETERMINISTA (sin random()): correrlo dos veces en una base nueva da lo mismo.
-- NO es idempotente en las tareas: usar solo sobre una base sin estas filas.
-- Uso:
--   docker exec -i api-db-1 psql -U tareas -d tareas < carga/semilla_carga.sql
-- =============================================================================
BEGIN;

INSERT INTO usuarios (nombre, correo, hash_contrasena)
SELECT 'Usuario de carga ' || lpad(n::text, 2, '0'),
       'carga' || lpad(n::text, 2, '0') || '@carga.ung.mx',
       (SELECT hash_contrasena FROM usuarios WHERE correo = 'demo@ung.mx')
FROM generate_series(1, 20) AS n
ON CONFLICT (correo) DO NOTHING;

INSERT INTO tareas (usuario_id, titulo, descripcion, completada, prioridad, vence, creada, actualizada)
SELECT u.id,
       -- titulo: verbo + objeto + numero (con acentos y eñes para la busqueda sin acentos)
       (ARRAY['Revisar','Preparar','Enviar','Actualizar','Configurar','Planear','Comprar','Depurar'])[1 + (i % 8)]
         || ' ' ||
       (ARRAY['informe de gestión','contratos','presentación','documentación técnica','respaldos','reunión de equipo','material de oficina','módulo de facturación','campaña de otoño','inventario'])[1 + ((i / 8) % 10)]
         || ' #' || i,
       CASE WHEN i % 3 = 0 THEN ''
            ELSE 'Descripción de la tarea ' || i || ': ' || repeat('texto de relleno con acentos y eñes, ', 1 + (i % 4)) END,
       (i % 10) < 4,                                             -- 40 % completadas
       (ARRAY['baja','media','alta'])[1 + (i % 3)],
       CASE WHEN i % 5 = 0 THEN NULL
            ELSE CURRENT_DATE + ((i % 120) - 60) END,             -- vencimientos de -60 a +59 dias
       NOW() - make_interval(secs => (i * 37) % 31536000),       -- creadas en el ultimo año
       NOW()
FROM usuarios u
CROSS JOIN LATERAL generate_series(1, 10000) AS i
WHERE u.correo LIKE 'carga__@carga.ung.mx';

COMMIT;
ANALYZE tareas;
