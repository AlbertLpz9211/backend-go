# Despliegue en Neon y Render

## 1. Base de datos en Neon

1. Crea un proyecto PostgreSQL en Neon y obten la cadena de conexion de la base de datos.
2. Asegurate de que la cadena incluya `?sslmode=require` al final.
3. Exporta la variable en tu terminal y aplica la migracion inicial y la semilla:

```bash
export DATABASE_URL="postgres://USUARIO:CONTRASEÑA@HOST/BASE?sslmode=require"
psql "$DATABASE_URL" -f migraciones/000001_tareas.up.sql
psql "$DATABASE_URL" -f migraciones/semilla.sql
```

## 2. API en Render

1. En Render, crea un nuevo servicio de tipo Web Service conectado a este repositorio.
2. Selecciona el entorno Docker apuntando a `./Dockerfile` (o importa la configuracion desde `render.yaml`).
3. Configura las variables de entorno del servicio:
   - `PORT`: `8080`
   - `DATABASE_URL`: la cadena de Neon con `?sslmode=require`
   - `CORS_ORIGENES`: el origen del cliente web desplegado (por ejemplo, `https://tu-cliente.onrender.com`)
4. Guarda los cambios, ejecuta un redespliegue del servicio y comprueba que `/salud` responda con codigo `200` y `{"estado":"ok"}`.

## 3. Cliente web

Configura la variable `VITE_API_URL` en el cliente web con la URL publica del servicio en Render (sin barra final), por ejemplo:

```env
VITE_API_URL=https://tareas-api.onrender.com
```
