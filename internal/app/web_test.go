package app

import (
	"strconv"
	"strings"
	"testing"
)

func vistaDePrueba() datosVista {
	return datosVista{
		F: Filtro{Plan: "nuevo", Desde: "2026-12-21", Hasta: "2026-12-21"},
		Filas: []Fila{{
			ID: 1, Usuario: "@ana", Fecha: "21 dic", Texto: "<b>hola</b>", Clase: "Redes de Datos I",
			Plan: "por_confirmar", Horario: "1:00 PM", Estado: "pendiente",
		}},
		Dias:    []Dia{{Fecha: "2026-12-21", Etiqueta: "21 dic", Total: 3}, {Fecha: "2026-12-20", Etiqueta: "20 dic", Total: 1}},
		SinPlan: 1,
		Pagina:  2, TotalPaginas: 5, Total: 47, DesdeN: 11, HastaN: 20, Anterior: 1, Siguiente: 3,
		Paginas: itemsPagina(2, 5),
		Stats: datosStats{
			F: Filtro{Plan: "nuevo"}, Total: 3, Clases: 1, TituloPlan: "Plan nuevo (ISC)", Rango: "21 dic 2026",
			Barras:   []Barra{{Clase: "Redes de Datos I", Plan: "nuevo", Total: 3, Pct: 100, Horario: "tarde", HorarioTotal: 2}},
			Estados:  armarPorciones(map[string]int{"pendiente": 1, "verde": 1, "rojo": 1}, []string{"pendiente", "verde", "rojo"}, map[string]string{"pendiente": "Pendientes", "verde": "Hay posibilidad", "rojo": "No es posible"}),
			Horarios: []BarraH{{Etiqueta: "tarde", Total: 2, Pct: 100}},
			DiasGraf: []Columna{{Etiqueta: "21/12", Total: 3, Alto: 120}},
		},
	}
}

func TestPanelRenderiza(t *testing.T) {
	v := vistaDePrueba()
	v.Stats.Donut = gradienteDonut(v.Stats.Estados)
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
		"captura desactivada":    "Captura desactivada",
		"fechas guardadas":       `value="2026-12-01"`,
		"título de estadística":  "Clases más solicitadas · Plan nuevo (ISC)",
		"ancho de la barra":      "width: 100%",
		"horario más pedido":     "Horario más pedido: tarde (2)",
		"plan elegido":           `value="nuevo" class="peer sr-only" checked`,
		"filtro de plan visible": `name="plan" value="viejo"`,
		"botón del día":          `hx-vals='{"desde":"2026-12-21","hasta":"2026-12-21"}'`,
		"texto escapado":         "&lt;b&gt;hola&lt;/b&gt;",
		"aviso sin plan":         "1 consulta(s) sin plan asignado",
		"usuario y fecha":        "@ana · 21 dic",
		"paginación":             "Mostrando 11–20 de 47 consulta(s)",
		"página siguiente":       `hx-vals='{"pagina":3}'`,
		"página anterior":        `hx-vals='{"pagina":1}'`,
		"página actual":          `aria-current="page"`,
		"pagina oculta":          `id="pagina-actual" name="pagina" value="2"`,
		"botón excel compacto":   `id="menu-excel"`,
		"explicación excel":      "El mensaje original no se copia",
		"dona":                   "conic-gradient(",
		"tarjeta de consultas":   "clase(s) distinta(s)",
		"gráfica por día":        "height: 120px",
	}
	for nombre, trozo := range debeTener {
		if !strings.Contains(html, trozo) {
			t.Errorf("falta %s: no aparece %q en el HTML", nombre, trozo)
		}
	}
	if strings.Contains(html, "<details class=\"w-full\">") {
		t.Error("el filtro de plan no debe ir escondido en un desplegable")
	}
	if strings.Contains(html, "<b>hola</b>") {
		t.Error("el texto del estudiante no se escapó (riesgo de XSS)")
	}
	if strings.Contains(html, "ZgotmplZ") {
		t.Error("html/template bloqueó algún valor (ZgotmplZ)")
	}
}

func TestPaginacionSoloConVariasPaginas(t *testing.T) {
	v := vistaDePrueba()
	v.TotalPaginas, v.Pagina, v.Paginas, v.Total, v.DesdeN, v.HastaN = 1, 1, nil, 1, 1, 1
	var sb strings.Builder
	if err := tpl.ExecuteTemplate(&sb, "vista", v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), "Mostrando 1–1 de 1 consulta(s)") {
		t.Error("debía mostrar el conteo aunque haya una sola página")
	}
	if strings.Contains(sb.String(), "Siguiente →") {
		t.Error("con una sola página no se muestran los botones de paginación")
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

func TestItemsPagina(t *testing.T) {
	desc := func(its []ItemPagina) string {
		var p []string
		for _, i := range its {
			switch {
			case i.Puntos:
				p = append(p, "…")
			case i.Actual:
				p = append(p, "["+itoa(i.N)+"]")
			default:
				p = append(p, itoa(i.N))
			}
		}
		return strings.Join(p, " ")
	}
	casos := []struct {
		actual, total int
		want          string
	}{
		{1, 1, ""},
		{1, 3, "[1] 2 3"},
		{1, 10, "[1] 2 … 10"},
		{5, 10, "1 … 4 [5] 6 … 10"},
		{3, 10, "1 2 [3] 4 … 10"},
		{10, 10, "1 … 9 [10]"},
		{6, 7, "1 … 5 [6] 7"},
	}
	for _, c := range casos {
		if got := desc(itemsPagina(c.actual, c.total)); got != c.want {
			t.Errorf("itemsPagina(%d,%d) = %q, quería %q", c.actual, c.total, got, c.want)
		}
	}
	if totalPaginas(0) != 1 || totalPaginas(10) != 1 || totalPaginas(11) != 2 || totalPaginas(47) != 5 {
		t.Error("totalPaginas mal calculado")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestDona(t *testing.T) {
	ps := armarPorciones(map[string]int{"pendiente": 2, "verde": 1, "rojo": 1}, []string{"pendiente", "verde", "rojo"}, nil)
	if ps[0].Pct != 50 || ps[1].Pct != 25 || ps[2].Pct != 25 {
		t.Errorf("porcentajes: %+v", ps)
	}
	g := string(gradienteDonut(ps))
	for _, trozo := range []string{"#3b82f6 0.00% 50.00%", "#22c55e 50.00% 75.00%", "#ef4444 75.00% 100.00%"} {
		if !strings.Contains(g, trozo) {
			t.Errorf("falta %q en %s", trozo, g)
		}
	}
	if vacia := string(gradienteDonut(armarPorciones(nil, []string{"pendiente"}, nil))); !strings.Contains(vacia, "#e5e7eb") {
		t.Errorf("sin datos la dona debía ser gris: %s", vacia)
	}
	if got := diaCorto("2026-12-28"); got != "28/12" {
		t.Errorf("diaCorto = %q", got)
	}
	pct := porcentajes([]int{10, 5, 0})
	if pct[0] != 100 || pct[1] != 50 || pct[2] != 4 {
		t.Errorf("porcentajes() = %v", pct)
	}
}
