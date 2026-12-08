package limitador

import (
	"context"
	"sync"
	"testing"
	"time"
)

// relojFalso permite "viajar en el tiempo" sin dormir la prueba.
type relojFalso struct {
	mu    sync.Mutex
	ahora time.Time
}

func nuevoRelojFalso() *relojFalso {
	return &relojFalso{ahora: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
}
func (r *relojFalso) Ahora() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ahora
}
func (r *relojFalso) Avanzar(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ahora = r.ahora.Add(d)
}

const ventana = 10 * time.Minute

func TestMemoriaSinFallosDevuelveCero(t *testing.T) {
	m := NuevoMemoria(nuevoRelojFalso().Ahora)
	n, restante, err := m.Fallos(context.Background(), "ana|1.2.3.4")
	if err != nil || n != 0 || restante != 0 {
		t.Fatalf("una clave nueva no tiene fallos: n=%d restante=%v err=%v", n, restante, err)
	}
}

func TestMemoriaCuentaFallosYMideLaVentana(t *testing.T) {
	reloj := nuevoRelojFalso()
	m := NuevoMemoria(reloj.Ahora)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if err := m.RegistrarFallo(ctx, "k", ventana); err != nil {
			t.Fatal(err)
		}
	}
	n, restante, _ := m.Fallos(ctx, "k")
	if n != 3 || restante != ventana {
		t.Fatalf("n=%d restante=%v, se esperaba 3 y %v", n, restante, ventana)
	}

	reloj.Avanzar(4 * time.Minute)
	n, restante, _ = m.Fallos(ctx, "k")
	if n != 3 || restante != 6*time.Minute {
		t.Fatalf("tras 4 min: n=%d restante=%v, se esperaba 3 y 6m", n, restante)
	}
}

func TestMemoriaLaVentanaEsFijaYUnFalloNuevoNoLaExtiende(t *testing.T) {
	reloj := nuevoRelojFalso()
	m := NuevoMemoria(reloj.Ahora)
	ctx := context.Background()

	_ = m.RegistrarFallo(ctx, "k", ventana)
	reloj.Avanzar(ventana - time.Second)
	_ = m.RegistrarFallo(ctx, "k", ventana) // 1 s antes de cerrar: NO reinicia el plazo
	_, restante, _ := m.Fallos(ctx, "k")
	if restante != time.Second {
		t.Fatalf("la ventana se abrio con el primer fallo; restante = %v, se esperaba 1s", restante)
	}
	reloj.Avanzar(time.Second)
}

func TestMemoriaLaVentanaSeCierraSola(t *testing.T) {
	reloj := nuevoRelojFalso()
	m := NuevoMemoria(reloj.Ahora)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		_ = m.RegistrarFallo(ctx, "k", ventana)
	}
	reloj.Avanzar(ventana) // justo al cumplirse el plazo ya no cuenta
	n, restante, _ := m.Fallos(ctx, "k")
	if n != 0 || restante != 0 {
		t.Fatalf("vencida la ventana debe quedar en cero: n=%d restante=%v", n, restante)
	}
	// y un fallo nuevo abre una ventana NUEVA, empezando en 1
	_ = m.RegistrarFallo(ctx, "k", ventana)
	n, restante, _ = m.Fallos(ctx, "k")
	if n != 1 || restante != ventana {
		t.Fatalf("ventana nueva: n=%d restante=%v", n, restante)
	}
}

func TestMemoriaLimpiarYClavesIndependientes(t *testing.T) {
	m := NuevoMemoria(nuevoRelojFalso().Ahora)
	ctx := context.Background()
	_ = m.RegistrarFallo(ctx, "ana", ventana)
	_ = m.RegistrarFallo(ctx, "ana", ventana)
	_ = m.RegistrarFallo(ctx, "bob", ventana)

	if err := m.Limpiar(ctx, "ana"); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := m.Fallos(ctx, "ana"); n != 0 {
		t.Errorf("Limpiar debe dejar a ana en 0, tiene %d", n)
	}
	if n, _, _ := m.Fallos(ctx, "bob"); n != 1 {
		t.Errorf("Limpiar(ana) no debe tocar a bob: %d", n)
	}
	if err := m.Limpiar(ctx, "no-existe"); err != nil {
		t.Errorf("limpiar una clave inexistente no es un error: %v", err)
	}
}

func TestMemoriaEsSeguraConConcurrencia(t *testing.T) {
	m := NuevoMemoria(nuevoRelojFalso().Ahora)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.RegistrarFallo(ctx, "k", ventana)
		}()
	}
	wg.Wait()
	if n, _, _ := m.Fallos(ctx, "k"); n != 100 {
		t.Fatalf("100 fallos concurrentes deben contar 100, contaron %d", n)
	}
}
