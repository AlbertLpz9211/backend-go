-- =============================================================================
-- Migración 000001 · Esquema inicial de la biblioteca
-- =============================================================================
-- Una migración es un archivo SQL con número de versión. Se aplica UNA vez y
-- deja la base en un estado conocido. Su pareja .down.sql la deshace.
--
-- En este laboratorio la aplica el propio contenedor de PostgreSQL: todo lo que
-- esté montado en /docker-entrypoint-initdb.d/ se ejecuta la PRIMERA vez que el
-- contenedor arranca con el volumen vacío. Si el volumen ya tiene datos, NO se
-- vuelve a ejecutar (por eso existe `docker compose down -v`).
-- =============================================================================

-- citext = "case-insensitive text": 'Ana@X.com' y 'ana@x.com' cuentan como iguales.
CREATE EXTENSION IF NOT EXISTS citext;

-- -----------------------------------------------------------------------------
-- autores: el lado "uno" de la relación autor 1 ── N libros
-- -----------------------------------------------------------------------------
CREATE TABLE autores (
    id           BIGSERIAL PRIMARY KEY,                       -- 1, 2, 3... lo pone la base
    nombre       TEXT NOT NULL
                 CHECK (length(trim(nombre)) BETWEEN 2 AND 120),
    nacionalidad TEXT,                                        -- NULL = "no lo sabemos"
    creado_en    TIMESTAMPTZ NOT NULL DEFAULT now()           -- siempre con zona horaria
);

-- -----------------------------------------------------------------------------
-- libros: cada libro pertenece a UN autor (autor_id es la llave foránea)
-- -----------------------------------------------------------------------------
CREATE TABLE libros (
    id             BIGSERIAL PRIMARY KEY,
    titulo         TEXT NOT NULL
                   CHECK (length(trim(titulo)) BETWEEN 2 AND 140),
    -- ON DELETE RESTRICT: no se puede borrar un autor que todavía tiene libros.
    autor_id       BIGINT NOT NULL REFERENCES autores(id) ON DELETE RESTRICT,
    -- UNIQUE permite muchos NULL: "sin ISBN" no choca con "sin ISBN".
    isbn           TEXT UNIQUE,
    anio           INTEGER NOT NULL CHECK (anio BETWEEN 1450 AND 2100),
    copias         INTEGER NOT NULL DEFAULT 1 CHECK (copias >= 0),
    disponibles    INTEGER NOT NULL DEFAULT 1 CHECK (disponibles >= 0),
    creado_en      TIMESTAMPTZ NOT NULL DEFAULT now(),
    actualizado_en TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Regla que involucra DOS columnas: nunca hay más disponibles que copias.
    CONSTRAINT disponibles_no_excede_copias CHECK (disponibles <= copias)
);

-- Índices: el "índice al final del libro" para no leer la tabla completa.
CREATE INDEX idx_libros_autor  ON libros(autor_id);
CREATE INDEX idx_libros_anio   ON libros(anio);
-- Índice GIN de texto completo en español: "novelas" encuentra "novela".
CREATE INDEX idx_libros_titulo ON libros USING gin (to_tsvector('spanish', titulo));

-- -----------------------------------------------------------------------------
-- usuarios: se usará de lleno en la unidad 4 (registro, bcrypt, JWT)
-- -----------------------------------------------------------------------------
CREATE TABLE usuarios (
    id        BIGSERIAL PRIMARY KEY,
    correo    CITEXT UNIQUE NOT NULL,
    hash_pass TEXT NOT NULL,                                  -- jamás la contraseña en claro
    rol       TEXT NOT NULL DEFAULT 'usuario'
              CHECK (rol IN ('usuario', 'bibliotecario', 'admin')),
    activo    BOOLEAN NOT NULL DEFAULT true,
    creado_en TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- -----------------------------------------------------------------------------
-- prestamos: tabla puente entre libros y usuarios
-- -----------------------------------------------------------------------------
CREATE TABLE prestamos (
    id          BIGSERIAL PRIMARY KEY,
    libro_id    BIGINT NOT NULL REFERENCES libros(id)   ON DELETE RESTRICT,
    usuario_id  BIGINT NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    prestado_en TIMESTAMPTZ NOT NULL DEFAULT now(),
    vence_en    TIMESTAMPTZ NOT NULL,
    devuelto_en TIMESTAMPTZ,                                  -- NULL = sigue prestado
    CONSTRAINT vence_despues CHECK (vence_en > prestado_en)
);

-- Índice único PARCIAL: un usuario no puede tener el mismo libro prestado dos
-- veces A LA VEZ (sí puede volver a pedirlo después de devolverlo).
CREATE UNIQUE INDEX idx_prestamo_activo_unico
    ON prestamos(libro_id, usuario_id) WHERE devuelto_en IS NULL;
