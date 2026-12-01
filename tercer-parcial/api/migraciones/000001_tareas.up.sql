CREATE TABLE IF NOT EXISTS tareas (
    id BIGSERIAL PRIMARY KEY,
    titulo TEXT NOT NULL,
    descripcion TEXT NOT NULL DEFAULT '',
    completada BOOLEAN NOT NULL DEFAULT FALSE,
    prioridad TEXT NOT NULL DEFAULT 'media' CHECK (prioridad IN ('baja', 'media', 'alta')),
    vence DATE NULL,
    creada TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actualizada TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_tareas_completada ON tareas (completada);
CREATE INDEX IF NOT EXISTS idx_tareas_creada ON tareas (creada DESC);
CREATE INDEX IF NOT EXISTS idx_tareas_prioridad ON tareas (prioridad);
CREATE INDEX IF NOT EXISTS idx_tareas_vence ON tareas (vence);
CREATE INDEX IF NOT EXISTS idx_tareas_titulo ON tareas (titulo);
