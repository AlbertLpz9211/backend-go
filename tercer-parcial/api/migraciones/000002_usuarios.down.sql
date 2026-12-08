-- Deshace la migración 2. Al borrar la columna se pierde quién era dueño de cada
-- tarea; las tareas se conservan.
DROP INDEX IF EXISTS idx_tareas_usuario_creada;
ALTER TABLE tareas DROP COLUMN IF EXISTS usuario_id;
DROP TABLE IF EXISTS usuarios;
