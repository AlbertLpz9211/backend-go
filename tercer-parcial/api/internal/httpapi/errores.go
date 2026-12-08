package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/AlbertLpz9211/backend-go/tercer-parcial/api/internal/domain"
)

const limiteCuerpoJSON = 1 << 20

type sobreError struct {
	Error cuerpoError `json:"error"`
}

type cuerpoError struct {
	Codigo  string            `json:"codigo"`
	Mensaje string            `json:"mensaje"`
	Campos  map[string]string `json:"campos,omitempty"`
}

func responderJSON(w http.ResponseWriter, estado int, datos any) {
	cuerpo, err := json.Marshal(datos)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"codigo":"error_interno","mensaje":"error serializando la respuesta"}}`))
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(estado)
	_, _ = w.Write(cuerpo)
	_, _ = w.Write([]byte("\n"))
}

func responderError(w http.ResponseWriter, estado int, codigo, mensaje string, campos map[string]string) {
	responderJSON(w, estado, sobreError{
		Error: cuerpoError{
			Codigo:  codigo,
			Mensaje: mensaje,
			Campos:  campos,
		},
	})
}

func responderErrorServicio(w http.ResponseWriter, err error) {
	var errsVal domain.ErroresValidacion
	if errors.As(err, &errsVal) {
		responderError(w, http.StatusUnprocessableEntity, "validacion", "datos de entrada no válidos", errsVal.MapaCampos())
		return
	}

	var errVal *domain.ErrValidacion
	if errors.As(err, &errVal) {
		responderError(w, http.StatusUnprocessableEntity, "validacion", "datos de entrada no válidos", map[string]string{
			errVal.Campo: errVal.Regla,
		})
		return
	}

	// Un unico mensaje para correo inexistente y contrasena incorrecta.
	if errors.Is(err, domain.ErrCredencialesInvalidas) {
		responderError(w, http.StatusUnauthorized, "credenciales_invalidas", domain.ErrCredencialesInvalidas.Error(), nil)
		return
	}

	if errors.Is(err, domain.ErrNoEncontrado) {
		responderError(w, http.StatusNotFound, "no_encontrado", "tarea no encontrada", nil)
		return
	}

	if errors.Is(err, domain.ErrDuplicado) || errors.Is(err, domain.ErrConflicto) {
		responderError(w, http.StatusConflict, "conflicto", err.Error(), nil)
		return
	}

	responderError(w, http.StatusInternalServerError, "error_interno", "error interno del servidor", nil)
}

func decodificarJSON(w http.ResponseWriter, r *http.Request, destino any) error {
	r.Body = http.MaxBytesReader(w, r.Body, limiteCuerpoJSON)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(destino); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("el cuerpo JSON contiene datos adicionales")
	}
	return nil
}
