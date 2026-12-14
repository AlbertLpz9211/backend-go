-- Migracion 3 (sesion 23): indices de trigramas para la busqueda de texto sin acentos.
--
-- EL PROBLEMA (medido en VERIFICACION_S23.md): con "?q=texto", el repositorio filtra con
--     translate(lower(titulo), '<acentos>', '<sin acentos>') LIKE '%texto%'
--  OR translate(lower(descripcion), ...)                       LIKE '%texto%'
-- Un LIKE con comodin AL PRINCIPIO ('%texto%') no puede usar un indice B-tree normal, asi que
-- Postgres evalua la funcion en TODAS las filas del usuario (10 000 en la prueba de carga)
-- dos veces por pagina: una para el COUNT del total y otra para el listado.
--
-- LA CORRECCION: un indice GIN de TRIGRAMAS (extension pg_trgm). Un trigrama son 3 letras
-- seguidas ("pre", "res", "ese"...); el indice recuerda en que filas aparece cada uno, y
-- "contiene 'presentacion'" se contesta buscando los trigramas de la palabra.
--
-- DOS REGLAS QUE HACEN QUE FUNCIONE:
--  1. La expresion del indice debe ser IDENTICA, caracter por caracter, a la del WHERE de
--     internal/repository/tarea_repo.go (constantes letrasAcentuadas / letrasSinAcento). Si alguien
--     cambia una, hay que cambiar la otra; si no, el indice deja de usarse en silencio.
--  2. Es un indice de EXPRESION: lower() y translate() son IMMUTABLE, por eso se permiten.
--
-- COSTO: cada escritura (INSERT/UPDATE de titulo o descripcion) mantiene dos indices mas, y
-- ocupan espacio (ver las tallas en VERIFICACION_S23.md). Es el trato clasico de un indice.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS idx_tareas_titulo_trgm ON tareas USING gin (
    (translate(lower(titulo), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc')) gin_trgm_ops
);
CREATE INDEX IF NOT EXISTS idx_tareas_descripcion_trgm ON tareas USING gin (
    (translate(lower(descripcion), 'áàäâãéèëêíìïîóòöôõúùüûñç', 'aaaaaeeeeiiiiooooouuuunc')) gin_trgm_ops
);
