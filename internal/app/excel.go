package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const (
	hojaViejo   = "Consultas IS"
	hojaNuevo   = "Consultas ISC"
	hojaResumen = "Resumen (bot)"
)

var colorEstado = map[string]string{
	"pendiente": "BDD7EE", // azul
	"verde":     "C6EFCE", // hay posibilidad
	"rojo":      "FFC7CE", // no es posible
}

var respuestaEstado = map[string]string{
	"pendiente": "",
	"verde":     "Hay posibilidad de apertura",
	"rojo":      "Negativo, no hay posibilidad",
}

// Otros nombres con los que la clase aparece en el Excel (clave y valores normalizados con norm).
var aliasExcel = map[string][]string{
	"administracion empresarial":      {"administracion"},
	"metodologia de la investigacion": {"seminario de investigacion"},
}

// GrupoExport junta las consultas iguales (misma clase, plan y horario).
type GrupoExport struct {
	ID, Plan, Franja, Hora, Tipo, Estado string
	Total                                int
}

// agrupar junta las consultas iguales. El estado del grupo es el último que se
// marcó (verde o rojo) entre sus consultas; si ninguna se marcó, queda pendiente.
func agrupar(rows []ConsultaExp) []GrupoExport {
	type clave struct{ id, plan, franja, hora, tipo string }
	idx := map[clave]*GrupoExport{}
	ultima := map[clave]string{}
	var orden []clave
	for _, r := range rows {
		k := clave{r.ID, r.Plan, r.Franja, r.Hora, r.Tipo}
		g, ok := idx[k]
		if !ok {
			g = &GrupoExport{ID: r.ID, Plan: r.Plan, Franja: r.Franja, Hora: r.Hora, Tipo: r.Tipo, Estado: "pendiente"}
			idx[k] = g
			orden = append(orden, k)
		}
		g.Total++
		if r.Estado != "pendiente" && r.Actualizado >= ultima[k] {
			g.Estado, ultima[k] = r.Estado, r.Actualizado
		}
	}
	out := make([]GrupoExport, 0, len(orden))
	for _, k := range orden {
		out = append(out, *idx[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Total > out[j].Total })
	return out
}

func hora12(h string) string {
	var hh, mm int
	fmt.Sscanf(h, "%d:%d", &hh, &mm)
	suf := "AM"
	if hh >= 12 {
		suf = "PM"
	}
	if hh > 12 {
		hh -= 12
	}
	if hh == 0 {
		hh = 12
	}
	return fmt.Sprintf("%d:%02d %s", hh, mm, suf)
}

func dondeTexto(g GrupoExport) string {
	switch {
	case g.Hora != "":
		return "a las " + hora12(g.Hora)
	case g.Franja == "manana":
		return "en horas de la mañana"
	case g.Franja == "tarde":
		return "en la jornada de la tarde"
	case g.Franja == "noche":
		return "en la jornada de la noche"
	case g.Franja == "sabado":
		return "los sábados"
	case g.Franja == "virtual":
		return "en modalidad virtual"
	}
	return ""
}

func horarioLegible(g GrupoExport) string {
	switch {
	case g.Hora != "":
		return hora12(g.Hora)
	case g.Franja == "manana":
		return "mañana"
	case g.Franja == "sabado":
		return "sábado"
	case g.Franja == "" || g.Franja == "desconocido":
		return "sin horario"
	}
	return g.Franja
}

// textoConsulta redacta la consulta con el mismo estilo que ya usa el Excel.
func textoConsulta(g GrupoExport) string {
	donde := dondeTexto(g)
	var s string
	if g.Tipo == "cambio_horario" {
		s = "¿Posibilidad de cambio de sección"
	} else {
		s = "¿Qué posibilidad hay de abrir una sección"
		if donde == "" {
			s = "¿Qué posibilidad hay de abrir una nueva sección"
		}
	}
	if donde != "" {
		s += " " + donde
	}
	s += "?"
	if g.Total > 1 {
		s += fmt.Sprintf(" (%d estudiantes)", g.Total)
	}
	return s
}

func etapaActual() string {
	if e := os.Getenv("ETAPA_ACTUAL"); e != "" {
		return e
	}
	return "Prematrícula"
}

// ---------------------------------------------------------------- hojas

type tabla struct {
	hoja                                            string
	filaEnc                                         int
	cCodigo, cClase, cConsulta, cRespuesta, cUltima int
	ultimaDatos                                     int  // última fila con datos (antes de la leyenda)
	hayLeyenda                                      bool // fila "Consulta | Respuesta | Última ocurrencia" al final
}

func celda(filas [][]string, fila, col int) string {
	if col <= 0 || fila < 1 || fila > len(filas) {
		return ""
	}
	f := filas[fila-1]
	if col > len(f) {
		return ""
	}
	return f[col-1]
}

func detectarTabla(f *excelize.File, hoja string) (*tabla, [][]string, error) {
	filas, err := f.GetRows(hoja)
	if err != nil {
		return nil, nil, fmt.Errorf("no pude leer la hoja %q: %w", hoja, err)
	}
	t, err := tablaDesdeFilas(hoja, filas)
	if err != nil {
		return nil, nil, err
	}
	return t, filas, nil
}

// tablaDesdeFilas ubica el encabezado y las columnas en las filas de una hoja
// (sirve igual para un Excel que para un Google Sheet).
func tablaDesdeFilas(hoja string, filas [][]string) (*tabla, error) {
	t := &tabla{hoja: hoja}
	for i, fila := range filas {
		if len(fila) == 0 || norm(fila[0]) != "codigo" {
			continue
		}
		t.filaEnc = i + 1
		for j, h := range fila {
			switch n := norm(h); {
			case n == "codigo":
				t.cCodigo = j + 1
			case n == "clase":
				t.cClase = j + 1
			case n == "consulta":
				t.cConsulta = j + 1
			case n == "respuesta":
				t.cRespuesta = j + 1
			case strings.HasPrefix(n, "ultima ocurrencia"):
				t.cUltima = j + 1
			}
		}
		break
	}
	if t.filaEnc == 0 || t.cClase == 0 || t.cConsulta == 0 || t.cRespuesta == 0 {
		return nil, fmt.Errorf("hoja %q: no encontré el encabezado (Código, Clase, Consulta, Respuesta)", hoja)
	}
	t.ultimaDatos = len(filas)
	for i := t.filaEnc; i < len(filas); i++ {
		if len(filas[i]) > 0 && norm(filas[i][0]) == "consulta" {
			t.ultimaDatos = i // la fila i+1 es la leyenda, así que los datos terminan en i
			t.hayLeyenda = true
			break
		}
	}
	return t, nil
}

// buscarFilas ubica las filas de una clase por su nombre. Los códigos del plan
// viejo en el Excel tienen errores, así que el código solo se usa como último
// recurso y solo en el plan nuevo.
func (t *tabla) buscarFilas(filas [][]string, c Clase) []int {
	nombres := map[string]bool{norm(c.Nombre): true}
	for _, a := range aliasExcel[norm(c.Nombre)] {
		nombres[a] = true
	}
	var out []int
	for r := t.filaEnc + 1; r <= t.ultimaDatos; r++ {
		if nombres[norm(celda(filas, r, t.cClase))] {
			out = append(out, r)
		}
	}
	if len(out) == 0 && c.Plan == "nuevo" && t.cCodigo > 0 {
		for r := t.filaEnc + 1; r <= t.ultimaDatos; r++ {
			if strings.EqualFold(strings.TrimSpace(celda(filas, r, t.cCodigo)), c.Codigo) {
				out = append(out, r)
			}
		}
	}
	return out
}

func (t *tabla) poner(f *excelize.File, fila, col int, valor string) error {
	if col <= 0 {
		return nil
	}
	c, err := excelize.CoordinatesToCellName(col, fila)
	if err != nil {
		return err
	}
	return f.SetCellValue(t.hoja, c, valor)
}

// escribir llena Consulta, Respuesta y Última ocurrencia, y pinta la fila.
func (t *tabla) escribir(f *excelize.File, fila int, g GrupoExport, estilos map[string]int) error {
	if err := t.poner(f, fila, t.cConsulta, textoConsulta(g)); err != nil {
		return err
	}
	if err := t.poner(f, fila, t.cRespuesta, respuestaEstado[g.Estado]); err != nil {
		return err
	}
	if err := t.poner(f, fila, t.cUltima, etapaActual()); err != nil {
		return err
	}

	ini, fin := 0, 0
	for _, c := range []int{t.cCodigo, t.cClase, t.cConsulta, t.cRespuesta, t.cUltima} {
		if c <= 0 {
			continue
		}
		if ini == 0 || c < ini {
			ini = c
		}
		if c > fin {
			fin = c
		}
	}
	a, err := excelize.CoordinatesToCellName(ini, fila)
	if err != nil {
		return err
	}
	b, err := excelize.CoordinatesToCellName(fin, fila)
	if err != nil {
		return err
	}
	return f.SetCellStyle(t.hoja, a, b, estilos[g.Estado])
}

func crearEstilos(f *excelize.File) (map[string]int, error) {
	borde := func(tipo string) excelize.Border {
		return excelize.Border{Type: tipo, Color: "BFBFBF", Style: 1}
	}
	out := map[string]int{}
	for estado, color := range colorEstado {
		id, err := f.NewStyle(&excelize.Style{
			Fill:      excelize.Fill{Type: "pattern", Color: []string{color}, Pattern: 1},
			Border:    []excelize.Border{borde("left"), borde("right"), borde("top"), borde("bottom")},
			Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
		})
		if err != nil {
			return nil, err
		}
		out[estado] = id
	}
	return out, nil
}

// volcarHoja llena la fila de la clase si todavía no tiene consulta; si ya la
// tiene, agrega una fila nueva al final de la tabla (como hacen ustedes a mano).
func volcarHoja(f *excelize.File, hoja string, grupos []GrupoExport, estilos map[string]int) error {
	if len(grupos) == 0 {
		return nil
	}
	t, filas, err := detectarTabla(f, hoja)
	if err != nil {
		return err
	}

	type nueva struct {
		c Clase
		g GrupoExport
	}
	var nuevas []nueva
	usadas := map[int]bool{}

	for _, g := range grupos {
		c, ok := porID[g.ID]
		if !ok {
			continue
		}
		destino := 0
		for _, r := range t.buscarFilas(filas, c) {
			if !usadas[r] && strings.TrimSpace(celda(filas, r, t.cConsulta)) == "" {
				destino = r
				break
			}
		}
		if destino == 0 {
			nuevas = append(nuevas, nueva{c, g})
			continue
		}
		usadas[destino] = true
		if err := t.escribir(f, destino, g, estilos); err != nil {
			return err
		}
	}
	if len(nuevas) == 0 {
		return nil
	}

	pos := t.ultimaDatos + 1
	if t.hayLeyenda {
		if err := f.InsertRows(hoja, pos, len(nuevas)); err != nil {
			return err
		}
	}
	for i, n := range nuevas {
		fila := pos + i
		if err := t.poner(f, fila, t.cCodigo, n.c.Codigo); err != nil {
			return err
		}
		if err := t.poner(f, fila, t.cClase, n.c.Nombre); err != nil {
			return err
		}
		if err := t.escribir(f, fila, n.g, estilos); err != nil {
			return err
		}
	}
	return nil
}

// escribirResumen regenera la hoja con las clases más pedidas por plan y horario.
func escribirResumen(f *excelize.File, grupos []GrupoExport) error {
	if slices.Contains(f.GetSheetList(), hojaResumen) {
		if err := f.DeleteSheet(hojaResumen); err != nil {
			return err
		}
	}
	if _, err := f.NewSheet(hojaResumen); err != nil {
		return err
	}
	titulo, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 13}})
	if err != nil {
		return err
	}
	enc, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"D9D9D9"}, Pattern: 1},
	})
	if err != nil {
		return err
	}

	nombresEstado := map[string]string{"pendiente": "Pendiente", "verde": "Hay posibilidad", "rojo": "No es posible"}
	fila := 1
	for _, p := range []struct{ plan, titulo string }{{"nuevo", "Plan nuevo (ISC)"}, {"viejo", "Plan viejo (IS)"}} {
		f.SetCellValue(hojaResumen, fmt.Sprintf("A%d", fila), p.titulo)
		f.SetCellStyle(hojaResumen, fmt.Sprintf("A%d", fila), fmt.Sprintf("A%d", fila), titulo)
		fila++
		for i, h := range []string{"Clase", "Horario", "Solicitudes", "Estado"} {
			c, _ := excelize.CoordinatesToCellName(i+1, fila)
			f.SetCellValue(hojaResumen, c, h)
			f.SetCellStyle(hojaResumen, c, c, enc)
		}
		fila++
		for _, g := range grupos { // ya vienen ordenados de más a menos pedida
			if g.Plan != p.plan {
				continue
			}
			nombre := g.ID
			if c, ok := porID[g.ID]; ok {
				nombre = c.Nombre
			}
			f.SetCellValue(hojaResumen, fmt.Sprintf("A%d", fila), nombre)
			f.SetCellValue(hojaResumen, fmt.Sprintf("B%d", fila), horarioLegible(g))
			f.SetCellValue(hojaResumen, fmt.Sprintf("C%d", fila), g.Total)
			f.SetCellValue(hojaResumen, fmt.Sprintf("D%d", fila), nombresEstado[g.Estado])
			fila++
		}
		fila += 2
	}
	f.SetColWidth(hojaResumen, "A", "A", 52)
	f.SetColWidth(hojaResumen, "B", "D", 18)
	return nil
}

// ExportarExcel abre la plantilla, vuelca las consultas y guarda una copia
// nueva en EXCEL_EXPORT_DIR (data/export por defecto). La plantilla no se modifica, así que se puede exportar
// las veces que haga falta sin duplicar filas.
func ExportarExcel() (string, error) {
	plantilla := os.Getenv("EXCEL_PLANTILLA")
	if plantilla == "" {
		plantilla = "data/plantilla.xlsx"
	}
	f, err := excelize.OpenFile(plantilla)
	if err != nil {
		return "", fmt.Errorf("no pude abrir la plantilla %q (copiá tu Excel ahí): %w", plantilla, err)
	}
	defer f.Close()

	raw, err := consultasParaExportar()
	if err != nil {
		return "", err
	}
	grupos := agrupar(raw)

	estilos, err := crearEstilos(f)
	if err != nil {
		return "", err
	}
	for _, p := range []struct{ plan, hoja string }{{"viejo", hojaViejo}, {"nuevo", hojaNuevo}} {
		var delPlan []GrupoExport
		for _, g := range grupos {
			if g.Plan == p.plan {
				delPlan = append(delPlan, g)
			}
		}
		if err := volcarHoja(f, p.hoja, delPlan, estilos); err != nil {
			return "", err
		}
	}
	if err := escribirResumen(f, grupos); err != nil {
		return "", err
	}

	dirExport := os.Getenv("EXCEL_EXPORT_DIR")
	if dirExport == "" {
		dirExport = filepath.Join("data", "export")
	}
	if err := os.MkdirAll(dirExport, 0o755); err != nil {
		return "", err
	}
	salida := filepath.Join(dirExport, "Consultas-Matricula-"+time.Now().Format("2006-01-02_150405")+".xlsx")
	if err := f.SaveAs(salida); err != nil {
		return "", err
	}
	return salida, nil
}
