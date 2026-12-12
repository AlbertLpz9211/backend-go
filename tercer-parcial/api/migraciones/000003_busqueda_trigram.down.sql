-- Revierte la migracion 3. (No quita la extension pg_trgm: otra cosa podria usarla.)
DROP INDEX IF EXISTS idx_tareas_titulo_trgm;
DROP INDEX IF EXISTS idx_tareas_descripcion_trgm;
