INSERT INTO tareas (id, titulo, descripcion, completada, prioridad, vence, creada)
VALUES
    (1, 'Revisión de contratos', 'Revisar cláusulas de renovación con proveedores', FALSE, 'alta', NOW() - INTERVAL '2 days', NOW() - INTERVAL '25 days'),
    (2, 'Preparar presentación', 'Diapositivas para la reunión mensual de equipo', FALSE, 'alta', NOW() + INTERVAL '3 days', NOW() - INTERVAL '24 days'),
    (3, 'Actualizar documentación técnica', '', TRUE, 'media', NOW() - INTERVAL '10 days', NOW() - INTERVAL '23 days'),
    (4, 'Configurar respaldos automáticos', 'Programar copias diarias de la base de datos', TRUE, 'alta', NOW() - INTERVAL '8 days', NOW() - INTERVAL '22 days'),
    (5, 'Comprar material de oficina', 'Hojas, marcadores y carpetas', FALSE, 'baja', NULL, NOW() - INTERVAL '21 days'),
    (6, 'Enviar informe trimestral', 'Consolidar métricas de ventas y soporte', FALSE, 'alta', NOW() + INTERVAL '5 days', NOW() - INTERVAL '20 days'),
    (7, 'Llamar al servicio técnico', '', TRUE, 'baja', NULL, NOW() - INTERVAL '19 days'),
    (8, 'Diseñar esquema de pruebas', 'Casos límite para el módulo de tareas', FALSE, 'media', NOW() + INTERVAL '7 days', NOW() - INTERVAL '18 days'),
    (9, 'Migrar servidor de pruebas', 'Mover entorno a nueva instancia', TRUE, 'alta', NOW() - INTERVAL '5 days', NOW() - INTERVAL '17 days'),
    (10, 'Revisar facturas pendientes', 'Validar montos con el área contable', FALSE, 'media', NOW() - INTERVAL '1 day', NOW() - INTERVAL '16 days'),
    (11, 'Organizar reunión de cierre', '', FALSE, 'baja', NOW() + INTERVAL '14 days', NOW() - INTERVAL '15 days'),
    (12, 'Publicar guía de estilo', 'Compartir convenciones en el repositorio interno', TRUE, 'baja', NULL, NOW() - INTERVAL '14 days'),
    (13, 'Renovar certificado SSL', 'Verificar dominio principal y subdominios', FALSE, 'alta', NOW() + INTERVAL '2 days', NOW() - INTERVAL '13 days'),
    (14, 'Auditar permisos de usuarios', 'Confirmar accesos mínimos necesarios', TRUE, 'media', NOW() - INTERVAL '3 days', NOW() - INTERVAL '12 days'),
    (15, 'Planificar capacitación interna', 'Definir temario de Go y PostgreSQL', FALSE, 'media', NOW() + INTERVAL '20 days', NOW() - INTERVAL '11 days'),
    (16, 'Limpiar archivos temporales', '', TRUE, 'baja', NOW() - INTERVAL '4 days', NOW() - INTERVAL '10 days'),
    (17, 'Redactar minuta semanal', 'Resumir acuerdos de la sesión de lunes', TRUE, 'media', NOW() - INTERVAL '2 days', NOW() - INTERVAL '9 days'),
    (18, 'Optimizar consultas lentas', 'Agregar índices en columnas de ordenamiento', FALSE, 'alta', NOW() + INTERVAL '4 days', NOW() - INTERVAL '8 days'),
    (19, 'Solicitar acceso a Neon', 'Crear base de datos para entorno de clase', TRUE, 'alta', NOW() - INTERVAL '1 day', NOW() - INTERVAL '7 days'),
    (20, 'Evaluar herramientas de monitoreo', '', FALSE, 'baja', NULL, NOW() - INTERVAL '6 days'),
    (21, 'Probar despliegue en Render', 'Validar variables de entorno y salud', FALSE, 'alta', NOW() + INTERVAL '6 days', NOW() - INTERVAL '5 days'),
    (22, 'Verificar respaldo semanal', 'Restaurar dump en base temporal', FALSE, 'media', NOW() - INTERVAL '3 days', NOW() - INTERVAL '4 days'),
    (23, 'Archivar proyectos antiguos', 'Mover carpetas del semestre pasado', TRUE, 'baja', NULL, NOW() - INTERVAL '3 days'),
    (24, 'Coordinar entrega final', 'Confirmar horario con todo el grupo', FALSE, 'alta', NOW() + INTERVAL '10 days', NOW() - INTERVAL '2 days'),
    (25, 'Escribir notas de versión', '', FALSE, 'media', NOW() + INTERVAL '12 days', NOW() - INTERVAL '1 day')
ON CONFLICT (id) DO NOTHING;

SELECT setval(
    pg_get_serial_sequence('tareas', 'id'),
    (SELECT COALESCE(MAX(id), 1) FROM tareas),
    TRUE
);
