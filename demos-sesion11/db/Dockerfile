# ============================================================================
#  Dockerfile  ·  Receta para empaquetar la API de S16 en una imagen
#  Seguridad en Desarrollo de Software (DSING007) — Universidad Nueva Galicia
# ----------------------------------------------------------------------------
#  Igual que en el laboratorio de CWE-89: dos etapas (compilar y ejecutar) y
#  dependencias vendorizadas (-mod=vendor), asi la imagen se construye sin
#  Internet. Los comentarios solo pueden ir en lineas propias que empiezan con #.
# ============================================================================

# ---- ETAPA 1: compilar -----------------------------------------------------
FROM postgres:17-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY vendor/ vendor/
COPY *.go openapi.yaml ./

# Corremos las pruebas DENTRO de la construccion: si algo falla, no hay imagen.
RUN CGO_ENABLED=0 go test -mod=vendor -count=1 .
RUN CGO_ENABLED=0 go build -mod=vendor -o /bin/api .

# ---- ETAPA 2: ejecutar ------------------------------------------------------
# distroless: sin shell ni utilidades = menor superficie de ataque.
FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /bin/api /app/api
COPY --from=build /src/openapi.yaml /app/openapi.yaml
EXPOSE 8080
# Corremos como usuario sin privilegios (minimo privilegio).
USER nonroot:nonroot
ENTRYPOINT ["/app/api"]



image: postgres:17-alpine
    container_name: biblioteca-db
    environment:
      POSTGRES_USER: biblioteca
      POSTGRES_PASSWORD: biblioteca
      POSTGRES_DB: biblioteca
    ports:
      - "5432:5432"            # host:contenedor. Si tu 5432 está ocupado, usa "5433:5432".
    volumes:
      - pgdata:/var/lib/postgresql/data
      # Se ejecutan en orden alfabético, solo la primera vez (volumen vacío).
      - ./migrations/000001_esquema_inicial.up.sql:/docker-entrypoint-initdb.d/01_esquema.sql:ro
      - ./db/semilla.sql:/docker-entrypoint-initdb.d/02_semilla.sql:ro
    healthcheck:
      # "¿ya acepta conexiones?" — la API no arranca hasta que esto diga que sí.
      # -h 127.0.0.1 es IMPORTANTE: mientras corren el esquema y la semilla,
      # PostgreSQL levanta un servidor temporal que solo escucha por socket
      # local. Preguntando por TCP solo contesta el servidor definitivo.
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U biblioteca -d biblioteca"]
      interval: 2s
      timeout: 3s
      retries: 30