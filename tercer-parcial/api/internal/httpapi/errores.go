package httpapi

import (
	"encoding/json"
	"net/http"
)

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
		Error: cuerpoError{Codigo: codigo, Mensaje: mensaje, Campos: campos},
	})
}
