package app

import (
	"strings"
	"testing"
)

func TestPanelRenderiza(t *testing.T) {
	v := datosVista{
		F: Filtro{Plan: "nuevo", Desde: "2026-12-21", Hasta: "2026-12-21"},
		Filas: []Fila{{
			ID: 1, Usuario: "@ana", Fecha: "21 dic", Texto: "<b>hola</b>", Clase: "Redes de Datos I",
			Plan: "por_confirmar", Horario: "1:00 PM", Estado: "pendiente",
		}},
		Dias:    []Dia{{Fecha: "2026-12-21", Etiqueta: "21 dic", Total: 3}, {Fecha: "2026-12-20", Etiqueta: "20 dic", Total: 1}},
		SinPlan: 1,
		Stats: datosStats{
			F: Filtro{Plan: "nuevo"}, Total: 3, TituloPlan: "Plan nuevo (ISC)", Rango: "21 dic 2026",
			Barras: []Barra{{Clase: "Redes de Datos I", Plan: "nuevo", Total: 3, Pct: 100, Horario: "tarde", HorarioTotal: 2}},
		},
	}
	datos := datosPanel{
		Captura: Captura{Inicio: "2026-12-01", Fin: "2026-12-10", Mensaje: "Hoy está fuera del rango", Activa: false},
		Vista:   v,
	}
	var sb strings.Builder
	if err := tpl.ExecuteTemplate(&sb, "panel.html", datos); err != nil {
		t.Fatal(err)
	}
	html := sb.String()

	debeTener := map[string]string{
		"captura desactivada":   "Captura desactivada",
		"fechas guardadas":      `value="2026-12-01"`,
		"título de estadística": "Clases más solicitadas · Plan nuevo (ISC)",
		"ancho de la barra":     "width: 100%",
		"horario más pedido":    "Horario más pedido: tarde (2)",
		"plan elegido":          `value="nuevo" selected`,
		"botón del día":         `hx-vals='{"desde":"2026-12-21","hasta":"2026-12-21"}'`,
		"texto escapado":        "&lt;b&gt;hola&lt;/b&gt;",
		"aviso sin plan":        "1 consulta(s) sin plan asignado",
		"usuario y fecha":       "@ana · 21 dic",
	}
	for nombre, trozo := range debeTener {
		if !strings.Contains(html, trozo) {
			t.Errorf("falta %s: no aparece %q en el HTML", nombre, trozo)
		}
	}
	if strings.Contains(html, "<b>hola</b>") {
		t.Error("el texto del estudiante no se escapó (riesgo de XSS)")
	}
	if strings.Contains(html, "ZgotmplZ") {
		t.Error("html/template bloqueó algún valor (ZgotmplZ)")
	}
}

func TestStatsVacias(t *testing.T) {
	var sb strings.Builder
	if err := tpl.ExecuteTemplate(&sb, "stats", datosStats{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), "No hay consultas con este filtro") {
		t.Error("debía avisar que no hay consultas")
	}
}
