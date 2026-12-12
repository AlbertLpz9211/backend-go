-- Migración 2: usuarios y propiedad de las tareas (paso 3 del laboratorio).
--
-- Idea central: cada tarea pertenece a UN usuario. Esa columna (usuario_id) es la
-- base del aislamiento: el repositorio la pone en el WHERE de todas sus consultas
-- para que un usuario jamás pueda tocar las tareas de otro (defensa contra IDOR/BOLA).

CREATE TABLE IF NOT EXISTS usuarios (
    id              BIGSERIAL PRIMARY KEY,
    nombre          TEXT        NOT NULL,
    -- UNIQUE crea por sí solo un índice único: sirve para buscar por correo al
    -- iniciar sesión Y para que la base rechace correos repetidos aunque dos
    -- registros lleguen al mismo tiempo (la validación en Go sola no alcanza).
    correo          TEXT        NOT NULL UNIQUE,
    -- Aquí solo se guarda el HASH bcrypt, nunca la contraseña en claro.
    hash_contrasena TEXT        NOT NULL,
    creada          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 1) Se agrega la columna como NULL para no romper bases que ya traen tareas
--    (por ejemplo, la del paso 2).
ALTER TABLE tareas
    ADD COLUMN IF NOT EXISTS usuario_id BIGINT REFERENCES usuarios (id) ON DELETE CASCADE;

-- 2) Si ya había tareas sin dueño, se crea un usuario "huérfanas" que no puede
--    iniciar sesión (su hash '!' no es un hash bcrypt válido) y se les asigna.
--    Con una base vacía (volumen nuevo de Docker) esto no hace nada.
INSERT INTO usuarios (nombre, correo, hash_contrasena)
SELECT 'Tareas anteriores al paso 3', 'huerfanas@invalido.local', '!'
WHERE EXISTS (SELECT 1 FROM tareas WHERE usuario_id IS NULL)
ON CONFLICT (correo) DO NOTHING;

UPDATE tareas
SET usuario_id = (SELECT id FROM usuarios WHERE correo = 'huerfanas@invalido.local')
WHERE usuario_id IS NULL;

-- 3) Ya con todas las filas asignadas, la columna se vuelve obligatoria.
ALTER TABLE tareas ALTER COLUMN usuario_id SET NOT NULL;

-- Casi todas las consultas filtran por usuario y ordenan por fecha de creación.
CREATE INDEX IF NOT EXISTS idx_tareas_usuario_creada ON tareas (usuario_id, creada DESC);
