-- Semilla del laboratorio (paso 3). Requiere las migraciones 000001 y 000002.
--
-- Usuarios de demostracion (contrasenas SOLO de laboratorio; los hashes son bcrypt reales):
--   demo@ung.mx   contrasena: demo1234   -> dueno de las 25 tareas de siempre
--   otro@ung.mx   contrasena: otro1234   -> dueno de 2 tareas propias (ids 26 y 27)
--
-- OJO: los archivos de docker-entrypoint-initdb.d SOLO se ejecutan cuando el volumen
-- de datos esta vacio. Si ya levantaste la base antes, haz: docker compose down -v
-- Esta semilla es idempotente (ON CONFLICT DO NOTHING): correrla dos veces no duplica nada.

INSERT INTO usuarios (id, nombre, correo, hash_contrasena)
VALUES
    (1, 'Usuario Demostración', 'demo@ung.mx', '$2a$10$0SO6MOUlkhduDPnAWDhdrePDhEaDeJChqWPL0FS9FwxnSE8B1oe2u'),
    (2, 'Otro Usuario', 'otro@ung.mx', '$2a$10$solgEprqtym/Yca6MrsKXuEsOAOlep9YjOzULK9pFQwKepDHw3tYC')
ON CONFLICT (id) DO NOTHING;

SELECT setval(
    pg_get_serial_sequence('usuarios', 'id'),
    (SELECT COALESCE(MAX(id), 1) FROM usuarios),
    TRUE
);

INSERT INTO tareas (id, usuario_id, titulo, descripcion, completada, prioridad, vence, creada)
VALUES
    (1, 1, 'Revisión de contratos', 'Revisar cláusulas de renovación con proveedores', FALSE, 'alta', NOW() - INTERVAL '2 days', NOW() - INTERVAL '25 days'),
    (2, 1, 'Preparar presentación', 'Diapositivas para la reunión mensual de equipo', FALSE, 'alta', NOW() + INTERVAL '3 days', NOW() - INTERVAL '24 days'),
    (3, 1, 'Actualizar documentación técnica', '', TRUE, 'media', NOW() - INTERVAL '10 days', NOW() - INTERVAL '23 days'),
    (4, 1, 'Configurar respaldos automáticos', 'Programar copias diarias de la base de datos', TRUE, 'alta', NOW() - INTERVAL '8 days', NOW() - INTERVAL '22 days'),
    (5, 1, 'Comprar material de oficina', 'Hojas, marcadores y carpetas', FALSE, 'baja', NULL, NOW() - INTERVAL '21 days'),
    (6, 1, 'Enviar informe trimestral', 'Consolidar métricas de ventas y soporte', FALSE, 'alta', NOW() + INTERVAL '5 days', NOW() - INTERVAL '20 days'),
    (7, 1, 'Llamar al servicio técnico', '', TRUE, 'baja', NULL, NOW() - INTERVAL '19 days'),
    (8, 1, 'Diseñar esquema de pruebas', 'Casos límite para el módulo de tareas', FALSE, 'media', NOW() + INTERVAL '7 days', NOW() - INTERVAL '18 days'),
    (9, 1, 'Migrar servidor de pruebas', 'Mover entorno a nueva instancia', TRUE, 'alta', NOW() - INTERVAL '5 days', NOW() - INTERVAL '17 days'),
    (10, 1, 'Revisar facturas pendientes', 'Validar montos con el área contable', FALSE, 'media', NOW() - INTERVAL '1 day', NOW() - INTERVAL '16 days'),
    (11, 1, 'Organizar reunión de cierre', '', FALSE, 'baja', NOW() + INTERVAL '14 days', NOW() - INTERVAL '15 days'),
    (12, 1, 'Publicar guía de estilo', 'Compartir convenciones en el repositorio interno', TRUE, 'baja', NULL, NOW() - INTERVAL '14 days'),
    (13, 1, 'Renovar certificado SSL', 'Verificar dominio principal y subdominios', FALSE, 'alta', NOW() + INTERVAL '2 days', NOW() - INTERVAL '13 days'),
    (14, 1, 'Auditar permisos de usuarios', 'Confirmar accesos mínimos necesarios', TRUE, 'media', NOW() - INTERVAL '3 days', NOW() - INTERVAL '12 days'),
    (15, 1, 'Planificar capacitación interna', 'Definir temario de Go y PostgreSQL', FALSE, 'media', NOW() + INTERVAL '20 days', NOW() - INTERVAL '11 days'),
    (16, 1, 'Limpiar archivos temporales', '', TRUE, 'baja', NOW() - INTERVAL '4 days', NOW() - INTERVAL '10 days'),
    (17, 1, 'Redactar minuta semanal', 'Resumir acuerdos de la sesión de lunes', TRUE, 'media', NOW() - INTERVAL '2 days', NOW() - INTERVAL '9 days'),
    (18, 1, 'Optimizar consultas lentas', 'Agregar índices en columnas de ordenamiento', FALSE, 'alta', NOW() + INTERVAL '4 days', NOW() - INTERVAL '8 days'),
    (19, 1, 'Solicitar acceso a Neon', 'Crear base de datos para entorno de clase', TRUE, 'alta', NOW() - INTERVAL '1 day', NOW() - INTERVAL '7 days'),
    (20, 1, 'Evaluar herramientas de monitoreo', '', FALSE, 'baja', NULL, NOW() - INTERVAL '6 days'),
    (21, 1, 'Probar despliegue en Render', 'Validar variables de entorno y salud', FALSE, 'alta', NOW() + INTERVAL '6 days', NOW() - INTERVAL '5 days'),
    (22, 1, 'Verificar respaldo semanal', 'Restaurar dump en base temporal', FALSE, 'media', NOW() - INTERVAL '3 days', NOW() - INTERVAL '4 days'),
    (23, 1, 'Archivar proyectos antiguos', 'Mover carpetas del semestre pasado', TRUE, 'baja', NULL, NOW() - INTERVAL '3 days'),
    (24, 1, 'Coordinar entrega final', 'Confirmar horario con todo el grupo', FALSE, 'alta', NOW() + INTERVAL '10 days', NOW() - INTERVAL '2 days'),
    (25, 1, 'Escribir notas de versión', '', FALSE, 'media', NOW() + INTERVAL '12 days', NOW() - INTERVAL '1 day'),
    -- Tareas del SEGUNDO usuario (otro@ung.mx): sirven para demostrar el aislamiento.
    -- El usuario demo no debe verlas ni poder tocarlas (si lo intenta, 404).
    (26, 2, 'Tarea privada de Otro 1', 'Solo otro@ung.mx debe verla', FALSE, 'alta', NOW() + INTERVAL '2 days', NOW() - INTERVAL '3 days'),
    (27, 2, 'Tarea privada de Otro 2', 'Ejercicio de IDOR: demo@ung.mx pide /api/tareas/27 y recibe 404', TRUE, 'baja', NULL, NOW() - INTERVAL '1 day')
ON CONFLICT (id) DO NOTHING;

SELECT setval(
    pg_get_serial_sequence('tareas', 'id'),
    (SELECT COALESCE(MAX(id), 1) FROM tareas),
    TRUE
);
