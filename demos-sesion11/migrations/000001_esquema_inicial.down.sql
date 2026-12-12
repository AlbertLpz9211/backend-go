-- Deshace la migración 000001, en orden inverso a la creación:
-- primero las tablas que apuntan a otras (hijas), luego las apuntadas (padres).
DROP TABLE IF EXISTS prestamos;
DROP TABLE IF EXISTS usuarios;
DROP TABLE IF EXISTS libros;
DROP TABLE IF EXISTS autores;
DROP EXTENSION IF EXISTS citext;
