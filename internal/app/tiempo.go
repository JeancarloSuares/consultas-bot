package app

import (
	"fmt"
	"time"
)

// Honduras no usa horario de verano: UTC-6 todo el año.
var zonaHN = time.FixedZone("HN", -6*3600)

var meses = []string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}

func hoyHN() string { return time.Now().In(zonaHN).Format("2006-01-02") }

func fechaHN(t time.Time) string { return t.In(zonaHN).Format("2006-01-02") }

// enRango dice si una fecha (AAAA-MM-DD) cae dentro de [ini, fin].
// Un extremo vacío significa "sin límite".
func enRango(fecha, ini, fin string) bool {
	return (ini == "" || fecha >= ini) && (fin == "" || fecha <= fin)
}

// dentroDeVentana: ¿hay que analizar los mensajes de esta fecha?
func dentroDeVentana(fecha string) bool {
	ini, fin := ventana()
	return enRango(fecha, ini, fin)
}

func fechaValida(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// fmtFecha convierte "2026-12-21" en "21 dic" (o "21 dic 2026").
func fmtFecha(s string, conAnio bool) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	out := fmt.Sprintf("%d %s", t.Day(), meses[t.Month()-1])
	if conAnio {
		out += fmt.Sprintf(" %d", t.Year())
	}
	return out
}
