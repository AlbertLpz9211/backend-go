// Package observabilidad reune lo que permite ver la API por dentro: registro
// estructurado con redaccion de datos sensibles (este archivo) y metricas
// Prometheus (metricas.go).
//
// IDEA CENTRAL: un log es un documento que se COPIA a muchos sitios (la terminal, un
// archivo, un servicio de logs de terceros, la captura de pantalla de un alumno). Lo
// que se escribe ahi ya no se puede recoger. Por eso la proteccion no puede depender
// de que cada programador se acuerde de no registrar la contrasena: se pone UNA vez,
// en el manejador (handler) por el que pasa TODA linea de log, y alli se redacta.
package observabilidad

import (
	"context"
	"io"
	"log/slog"
	"regexp"
	"strings"
)

// marcaRedaccion es lo que reemplaza a un valor sensible. Se deja una marca visible
// (en lugar de borrar el atributo) para que quien lee el log sepa que ALGO se ocultó.
const marcaRedaccion = "[REDACTADO]"

// EnmascararCorreo deja un correo reconocible para quien depura pero inservible
// para quien lo robe del log: "ana@ung.mx" -> "a***a@ung.mx".
//
// Detalles que importan:
//   - Se muestra la primera y la ultima letra de la parte local, salvo que tenga 2
//     o menos: mostrar la ultima de "ab" revelaria casi todo el correo.
//   - Se cuenta por LETRAS (runas), no por bytes: "ÁNA" tiene 3 letras pero 4 bytes,
//     y cortar por bytes partiria la "Á" por la mitad y produciria texto invalido.
//   - La arroba que separa es la ULTIMA: la parte local puede (rara vez) contener otras.
//   - Si no parece un correo se devuelve "***": ante la duda, no se muestra nada.
func EnmascararCorreo(correo string) string {
	if correo == "" {
		return ""
	}
	arroba := strings.LastIndex(correo, "@")
	if arroba <= 0 || arroba == len(correo)-1 {
		return "***"
	}
	local := []rune(correo[:arroba])
	dominio := correo[arroba:] // incluye la arroba
	if len(local) <= 2 {
		return string(local[0]) + "***" + dominio
	}
	return string(local[0]) + "***" + string(local[len(local)-1]) + dominio
}

// nombresSensibles: si el NOMBRE de un atributo contiene alguno de estos
// fragmentos (sin importar mayusculas), su valor se oculta. Se busca por fragmento
// y no por igualdad para atrapar variantes: "hash_contrasena", "access_token",
// "CONTRASENA_NUEVA", "jwt_secreto"...
var nombresSensibles = []string{
	"contrasena", "contraseña", "password", "passwd", "token", "authorization",
	"secreto", "secret", "hash", "cookie", "api_key", "apikey", "clave",
}

// nombresDeCorreo: atributos cuyo valor ES un correo y se enmascara (no se oculta del todo).
var nombresDeCorreo = []string{"correo", "email", "e-mail", "mail"}

func contieneAlguno(nombre string, fragmentos []string) bool {
	minusculas := strings.ToLower(nombre)
	for _, f := range fragmentos {
		if strings.Contains(minusculas, f) {
			return true
		}
	}
	return false
}

// Patrones para limpiar TEXTO LIBRE. La redaccion por nombre no basta: un secreto
// puede colarse DENTRO de un mensaje de error de una libreria
// ("duplicate key (correo)=(ana@ung.mx)", una cabecera pegada en un texto...).
var (
	reHashBcrypt = regexp.MustCompile(`\$2[aby]\$\d{2}\$[./A-Za-z0-9]{20,}`)
	reBearer     = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]{8,}`)
	// Un JWT son tres bloques base64url separados por puntos; el primero siempre empieza con "eyJ" ({"...).
	reJWT    = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`)
	reCorreo = regexp.MustCompile(`[A-Za-z0-9._%+'-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
)

// limpiarTexto oculta secretos y enmascara correos dentro de un texto cualquiera.
func limpiarTexto(texto string) string {
	texto = reHashBcrypt.ReplaceAllString(texto, marcaRedaccion)
	texto = reBearer.ReplaceAllString(texto, "Bearer "+marcaRedaccion)
	texto = reJWT.ReplaceAllString(texto, marcaRedaccion)
	return reCorreo.ReplaceAllStringFunc(texto, EnmascararCorreo)
}

// redactarAtributo devuelve el atributo ya limpio. Recorre los grupos
// (slog.Group) para que nada se esconda anidado.
func redactarAtributo(a slog.Attr) slog.Attr {
	a.Value = a.Value.Resolve() // convierte un LogValuer en su valor real antes de mirarlo

	if a.Value.Kind() == slog.KindGroup {
		hijos := a.Value.Group()
		limpios := make([]slog.Attr, 0, len(hijos))
		for _, h := range hijos {
			limpios = append(limpios, redactarAtributo(h))
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(limpios...)}
	}
	if contieneAlguno(a.Key, nombresSensibles) {
		return slog.String(a.Key, marcaRedaccion)
	}
	if contieneAlguno(a.Key, nombresDeCorreo) && a.Value.Kind() == slog.KindString {
		return slog.String(a.Key, EnmascararCorreo(a.Value.String()))
	}

	switch a.Value.Kind() {
	case slog.KindString:
		return slog.String(a.Key, limpiarTexto(a.Value.String()))
	case slog.KindAny:
		// Los errores son la via mas comun de colar texto ajeno (mensajes de drivers,
		// de red...). Se convierten a texto y se limpian.
		if err, ok := a.Value.Any().(error); ok {
			return slog.String(a.Key, limpiarTexto(err.Error()))
		}
	}
	return a
}

// manejadorRedactor envuelve a OTRO slog.Handler (el que escribe en JSON o texto) y
// limpia cada linea antes de pasarsela. Es el patron "decorador": mismo contrato,
// un comportamiento extra, y quien lo usa no se entera.
type manejadorRedactor struct {
	siguiente slog.Handler
}

// NuevoHandlerRedactor envuelve un handler con la redaccion de datos sensibles.
func NuevoHandlerRedactor(siguiente slog.Handler) slog.Handler {
	return manejadorRedactor{siguiente: siguiente}
}

func (h manejadorRedactor) Enabled(ctx context.Context, nivel slog.Level) bool {
	return h.siguiente.Enabled(ctx, nivel)
}

func (h manejadorRedactor) Handle(ctx context.Context, r slog.Record) error {
	limpio := slog.NewRecord(r.Time, r.Level, limpiarTexto(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		limpio.AddAttrs(redactarAtributo(a))
		return true
	})
	return h.siguiente.Handle(ctx, limpio)
}

// WithAttrs se llama con logger.With("clave", valor): esos atributos se fijan para
// todas las lineas siguientes y NO pasan por Handle, asi que hay que limpiarlos aqui.
func (h manejadorRedactor) WithAttrs(atributos []slog.Attr) slog.Handler {
	limpios := make([]slog.Attr, 0, len(atributos))
	for _, a := range atributos {
		limpios = append(limpios, redactarAtributo(a))
	}
	return manejadorRedactor{siguiente: h.siguiente.WithAttrs(limpios)}
}

func (h manejadorRedactor) WithGroup(nombre string) slog.Handler {
	return manejadorRedactor{siguiente: h.siguiente.WithGroup(nombre)}
}

// --- request_id a traves del contexto -----------------------------------------

// claveRequestID es el tipo PROPIO de la clave del contexto (ver auth_contexto.go
// del paquete httpapi: un tipo privado evita choques con otros paquetes).
type claveRequestID struct{}

// ConRequestID devuelve un contexto que lleva el id de la peticion.
func ConRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, claveRequestID{}, id)
}

// RequestIDDesde lee el id de la peticion ("" si el contexto no lo trae).
func RequestIDDesde(ctx context.Context) string {
	id, _ := ctx.Value(claveRequestID{}).(string)
	return id
}

// manejadorContexto agrega "request_id" a toda linea registrada con un contexto
// que lo traiga (logger.WarnContext(ctx, ...)). Asi la capa de servicio, que no
// sabe nada de HTTP, imprime igual el id de la peticion que la origino: todas las
// lineas de UNA peticion comparten request_id y se pueden recoger con un solo grep.
type manejadorContexto struct {
	siguiente slog.Handler
}

// NuevoHandlerContexto envuelve un handler para que agregue el request_id del contexto.
func NuevoHandlerContexto(siguiente slog.Handler) slog.Handler {
	return manejadorContexto{siguiente: siguiente}
}

func (h manejadorContexto) Enabled(ctx context.Context, nivel slog.Level) bool {
	return h.siguiente.Enabled(ctx, nivel)
}

func (h manejadorContexto) Handle(ctx context.Context, r slog.Record) error {
	id := RequestIDDesde(ctx)
	if id == "" {
		return h.siguiente.Handle(ctx, r)
	}
	// Se arma un registro nuevo con request_id PRIMERO: asi sale al inicio de la
	// linea, donde el ojo humano lo busca.
	con := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	con.AddAttrs(slog.String("request_id", id))
	r.Attrs(func(a slog.Attr) bool { con.AddAttrs(a); return true })
	return h.siguiente.Handle(ctx, con)
}

func (h manejadorContexto) WithAttrs(atributos []slog.Attr) slog.Handler {
	return manejadorContexto{siguiente: h.siguiente.WithAttrs(atributos)}
}

func (h manejadorContexto) WithGroup(nombre string) slog.Handler {
	return manejadorContexto{siguiente: h.siguiente.WithGroup(nombre)}
}

// NuevoLogger arma el logger de la API: formato "json" (una linea JSON por evento:
// lo que leen Loki, CloudWatch, Datadog...) o "texto" (clave=valor, legible en la
// terminal), con el nivel minimo indicado, el request_id del contexto y la
// redaccion de datos sensibles.
func NuevoLogger(w io.Writer, formato string, nivel slog.Level) *slog.Logger {
	opciones := &slog.HandlerOptions{Level: nivel}
	var base slog.Handler
	if formato == "texto" {
		base = slog.NewTextHandler(w, opciones)
	} else {
		base = slog.NewJSONHandler(w, opciones)
	}
	// El orden importa: la redaccion va por FUERA, asi que lo ultimo que toca cada
	// linea antes de escribirse es el limpiador.
	return slog.New(NuevoHandlerRedactor(NuevoHandlerContexto(base)))
}
