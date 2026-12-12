-- =============================================================================
-- Semilla (datos de prueba) · se ejecuta DESPUÉS de la migración 000001
-- =============================================================================
-- 5 autores, 15 libros, 3 usuarios y 3 préstamos (2 activos, 1 devuelto).
-- Los ISBN son FICTICIOS pero con dígito verificador ISBN-13 válido, para que
-- pasen la validación de la API si alguien los reenvía.
-- =============================================================================

INSERT INTO autores (nombre, nacionalidad) VALUES
    ('Juan Rulfo',             'mexicana'),     -- id 1
    ('Elena Garro',            'mexicana'),     -- id 2
    ('Carlos Fuentes',         'mexicana'),     -- id 3
    ('Gabriel García Márquez', 'colombiana'),   -- id 4
    ('Jorge Luis Borges',      'argentina');    -- id 5

-- disponibles arranca igual a copias; se corrige abajo, después de los préstamos.
INSERT INTO libros (titulo, autor_id, isbn, anio, copias, disponibles) VALUES
    ('Pedro Páramo',                          1, '9786071000378', 1955, 3, 3),  -- id 1
    ('El llano en llamas',                    1, '9786071000743', 1953, 2, 2),  -- id 2
    ('El gallo de oro',                       1, '9786071001115', 1980, 1, 1),  -- id 3
    ('Los recuerdos del porvenir',            2, '9786071001481', 1963, 2, 2),  -- id 4
    ('La semana de colores',                  2, '9786071001856', 1964, 1, 1),  -- id 5
    ('La región más transparente',            3, '9786071002228', 1958, 2, 2),  -- id 6
    ('La muerte de Artemio Cruz',             3, '9786071002594', 1962, 3, 3),  -- id 7
    ('Aura',                                  3, '9786071002969', 1962, 4, 4),  -- id 8
    ('Cien años de soledad',                  4, '9786071003331', 1967, 5, 5),  -- id 9
    ('El amor en los tiempos del cólera',     4, '9786071003706', 1985, 2, 2),  -- id 10
    ('Crónica de una muerte anunciada',       4, '9786071004079', 1981, 3, 3),  -- id 11
    ('El coronel no tiene quien le escriba',  4, '9786071004444', 1961, 1, 1),  -- id 12
    ('Ficciones',                             5, '9786071004819', 1944, 2, 2),  -- id 13
    ('El Aleph',                              5, '9786071005182', 1949, 2, 2),  -- id 14
    ('El libro de arena',                     5, NULL,            1975, 1, 1);  -- id 15 (sin ISBN)

-- Contraseña de los tres: Biblioteca2026!  (hash bcrypt, costo 10).
-- Hoy no se usa: el registro y el login son de la unidad 4.
INSERT INTO usuarios (correo, hash_pass, rol) VALUES
    ('ana@ung.mx',    '$2y$10$k4TU.klXAYqoP/sdnjgXb.Xf0mexG/GZDh7mF5vBxyq4nnzwtWBC.', 'usuario'),        -- id 1
    ('beto@ung.mx',   '$2y$10$k4TU.klXAYqoP/sdnjgXb.Xf0mexG/GZDh7mF5vBxyq4nnzwtWBC.', 'usuario'),        -- id 2
    ('biblio@ung.mx', '$2y$10$k4TU.klXAYqoP/sdnjgXb.Xf0mexG/GZDh7mF5vBxyq4nnzwtWBC.', 'bibliotecario');  -- id 3

-- Dos préstamos activos (devuelto_en NULL) y uno ya devuelto.
INSERT INTO prestamos (libro_id, usuario_id, prestado_en, vence_en, devuelto_en) VALUES
    (1, 1, now() - interval '3 days',  now() + interval '11 days', NULL),
    (9, 2, now() - interval '1 day',   now() + interval '13 days', NULL),
    (8, 1, now() - interval '20 days', now() - interval '6 days',  now() - interval '7 days');

-- disponibles = copias - préstamos activos. Una sola sentencia, sin cuentas a mano.
UPDATE libros l
SET disponibles = l.copias - (
    SELECT count(*) FROM prestamos p
    WHERE p.libro_id = l.id AND p.devuelto_en IS NULL
);
