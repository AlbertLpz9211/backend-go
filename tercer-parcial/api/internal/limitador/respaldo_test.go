package limitador

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// principalInterruptor es un "Redis" que se puede romper y arreglar a voluntad.
// Es un doble del PUERTO (no del sujeto): el sujeto es ConRespaldo.
type principalInterruptor struct {
	roto     atomic.Bool
	fallos   map[string]int
	llamadas int
}

func (p *principalInterruptor) Fallos(_ context.Context, clave string) (int, time.Duration, error) {
	p.llamadas++
	if p.roto.Load() {
		return 0, 0, errors.New("connection refused")
	}
	return p.fallos[clave], ventana, nil
}
func (p *principalInterruptor) RegistrarFallo(_ context.Context, clave string, _ time.Duration) error {
	p.llamadas++
	if p.roto.Load() {
		return errors.New("connection refused")
	}
	p.fallos[clave]++
	return nil
}
func (p *principalInterruptor) Limpiar(_ context.Context, clave string) error {
	p.llamadas++
	if p.roto.Load() {
		return errors.New("connection refused")
	}
	delete(p.fallos, clave)
	return nil
}

func TestRespaldoUsaElPrincipalMientrasFunciona(t *testing.T) {
	principal := &principalInterruptor{fallos: map[string]int{}}
	memoria := NuevoMemoria(nuevoRelojFalso().Ahora)
	var buf bytes.Buffer
	lim := ConRespaldo(principal, memoria, slog.New(slog.NewTextHandler(&buf, nil)))
	ctx := context.Background()

	_ = lim.RegistrarFallo(ctx, "k", ventana)
	_ = lim.RegistrarFallo(ctx, "k", ventana)
	if n, _, err := lim.Fallos(ctx, "k"); err != nil || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if principal.fallos["k"] != 2 {
		t.Errorf("los fallos deben vivir en el principal (Redis): %v", principal.fallos)
	}
	if n, _, _ := memoria.Fallos(ctx, "k"); n != 0 {
		t.Errorf("con el principal sano la memoria no se usa: %d", n)
	}
	if buf.Len() != 0 {
		t.Errorf("sin fallos no se registra nada: %s", buf.String())
	}
}

func TestRespaldoDegradaAMemoriaYLoDiceUnaSolaVez(t *testing.T) {
	principal := &principalInterruptor{fallos: map[string]int{}}
	principal.roto.Store(true)
	memoria := NuevoMemoria(nuevoRelojFalso().Ahora)
	var buf bytes.Buffer
	lim := ConRespaldo(principal, memoria, slog.New(slog.NewJSONHandler(&buf, nil)))
	ctx := context.Background()

	for i := 0; i < 4; i++ {
		if err := lim.RegistrarFallo(ctx, "k", ventana); err != nil {
			t.Fatalf("con respaldo NO debe propagarse el error del principal: %v", err)
		}
	}
	n, _, err := lim.Fallos(ctx, "k")
	if err != nil || n != 4 {
		t.Fatalf("la memoria debe seguir contando: n=%d err=%v", n, err)
	}
	if err := lim.Limpiar(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := lim.Fallos(ctx, "k"); n != 0 {
		t.Errorf("Limpiar tambien debe actuar sobre la memoria: %d", n)
	}

	// La degradacion se avisa UNA vez (al cambiar de estado), no en cada intento:
	// de lo contrario un Redis caido llenaria el log de ruido.
	lineas := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lineas) != 1 {
		t.Fatalf("se esperaba 1 sola linea de aviso, hay %d:\n%s", len(lineas), buf.String())
	}
	if !strings.Contains(lineas[0], `"level":"WARN"`) || !strings.Contains(lineas[0], "memoria") {
		t.Errorf("el aviso debe ser WARN y mencionar la memoria local: %s", lineas[0])
	}
}

func TestRespaldoVuelveAlPrincipalYLoDice(t *testing.T) {
	principal := &principalInterruptor{fallos: map[string]int{}}
	memoria := NuevoMemoria(nuevoRelojFalso().Ahora)
	var buf bytes.Buffer
	lim := ConRespaldo(principal, memoria, slog.New(slog.NewJSONHandler(&buf, nil)))
	ctx := context.Background()

	principal.roto.Store(true)
	_ = lim.RegistrarFallo(ctx, "k", ventana) // degrada
	principal.roto.Store(false)
	_ = lim.RegistrarFallo(ctx, "k", ventana) // recupera: este fallo ya va al principal
	if principal.fallos["k"] != 1 {
		t.Fatalf("recuperado Redis, los fallos nuevos vuelven a Redis: %v", principal.fallos)
	}
	salida := buf.String()
	if !strings.Contains(salida, `"level":"INFO"`) || !strings.Contains(strings.ToLower(salida), "recuper") {
		t.Errorf("debe registrarse la recuperacion en INFO: %s", salida)
	}
}
