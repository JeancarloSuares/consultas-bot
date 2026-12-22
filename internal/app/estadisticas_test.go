package app

import "testing"

func TestEnRango(t *testing.T) {
	casos := []struct {
		fecha, ini, fin string
		want            bool
	}{
		{"2026-12-21", "", "", true},
		{"2026-12-21", "2026-12-01", "2026-12-31", true},
		{"2026-12-01", "2026-12-01", "2026-12-31", true}, // los extremos cuentan
		{"2026-12-31", "2026-12-01", "2026-12-31", true},
		{"2026-11-30", "2026-12-01", "2026-12-31", false},
		{"2027-01-01", "2026-12-01", "2026-12-31", false},
		{"2026-12-21", "2026-12-22", "", false},
		{"2026-12-21", "", "2026-12-20", false},
	}
	for _, c := range casos {
		if got := enRango(c.fecha, c.ini, c.fin); got != c.want {
			t.Errorf("enRango(%q, %q, %q) = %v, quería %v", c.fecha, c.ini, c.fin, got, c.want)
		}
	}
}

func TestFmtFecha(t *testing.T) {
	if got := fmtFecha("2026-12-21", false); got != "21 dic" {
		t.Errorf("fmtFecha = %q", got)
	}
	if got := fmtFecha("2026-01-05", true); got != "5 ene 2026" {
		t.Errorf("fmtFecha = %q", got)
	}
	if got := fmtFecha("basura", true); got != "basura" {
		t.Errorf("fmtFecha = %q", got)
	}
	if !fechaValida("2026-12-21") || fechaValida("21/12/2026") || fechaValida("") {
		t.Error("fechaValida no funciona")
	}
}

func TestHorarioBonito(t *testing.T) {
	casos := map[string]string{
		"13:00": "1:00 PM", "manana": "mañana", "sabado": "sábado",
		"sin horario": "sin horario", "noche": "noche", "": "sin horario",
	}
	for in, want := range casos {
		if got := horarioBonito(in); got != want {
			t.Errorf("horarioBonito(%q) = %q, quería %q", in, got, want)
		}
	}
}

func TestArmarBarras(t *testing.T) {
	cs := []conteo{
		{"Redes de Datos I", "nuevo", "tarde", 2},
		{"Redes de Datos I", "nuevo", "13:00", 3},
		{"Redes de Datos I", "viejo", "noche", 1},
		{"Programación Estructurada", "nuevo", "noche", 5},
		{"Diseño Digital", "nuevo", "sin horario", 1},
	}
	b := armarBarras(cs, 0)
	if len(b) != 4 {
		t.Fatalf("se esperaban 4 barras (clase+plan), hay %d: %+v", len(b), b)
	}
	if b[0].Clase != "Programación Estructurada" || b[0].Total != 5 || b[0].Pct != 100 {
		t.Fatalf("la primera debía ser Programación Estructurada x5 al 100%%: %+v", b[0])
	}
	if b[1].Clase != "Redes de Datos I" || b[1].Plan != "nuevo" || b[1].Total != 5 {
		// mismo total que la primera: desempata por nombre, así que va después
		t.Fatalf("la segunda debía ser Redes de Datos I (nuevo) x5: %+v", b[1])
	}
	if b[1].Horario != "1:00 PM" || b[1].HorarioTotal != 3 {
		t.Fatalf("el horario más pedido de Redes I era 13:00 x3: %+v", b[1])
	}
	if b[3].Pct < 4 {
		t.Fatalf("toda barra debe tener al menos 4%%: %+v", b[3])
	}

	if top := armarBarras(cs, 2); len(top) != 2 {
		t.Fatalf("con límite 2 debía devolver 2 barras, devolvió %d", len(top))
	}
	if vacio := armarBarras(nil, 10); len(vacio) != 0 {
		t.Fatal("sin datos no debía haber barras")
	}
}
