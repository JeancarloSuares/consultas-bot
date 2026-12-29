package app

// vista.go reúne lo que alimenta la pestaña Consultas (paginación) y el
// dashboard de la pestaña Resumen (conteos y gráficas).

import (
	"fmt"
	"html/template"
	"math"
	"strings"
)

const tamPagina = 10

// ---------------------------------------------------------------- paginación

type ItemPagina struct {
	N      int
	Actual bool
	Puntos bool
}

func totalPaginas(total int) int {
	if total <= 0 {
		return 1
	}
	return (total + tamPagina - 1) / tamPagina
}

// itemsPagina devuelve los botones a mostrar: primera, última y la actual con
// sus vecinas; los huecos grandes se resumen con "…".
func itemsPagina(actual, total int) []ItemPagina {
	if total <= 1 {
		return nil
	}
	var out []ItemPagina
	ultimo := 0
	for n := 1; n <= total; n++ {
		if n != 1 && n != total && (n < actual-1 || n > actual+1) {
			continue
		}
		if ultimo != 0 && n-ultimo > 1 {
			if n-ultimo == 2 {
				out = append(out, ItemPagina{N: ultimo + 1, Actual: ultimo+1 == actual})
			} else {
				out = append(out, ItemPagina{Puntos: true})
			}
		}
		out = append(out, ItemPagina{N: n, Actual: n == actual})
		ultimo = n
	}
	return out
}

func contarFilas(f Filtro) (int, error) {
	where, args := condiciones(f, true, true)
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM consultas WHERE 1=1`+where, args...).Scan(&n)
	return n, err
}

// filasPagina devuelve una página de consultas, de las más recientes a las más antiguas.
func filasPagina(f Filtro, pagina int) ([]Fila, error) {
	where, args := condiciones(f, true, true)
	args = append(args, tamPagina, (pagina-1)*tamPagina)
	rows, err := db.Query(`SELECT `+columnasFila+` FROM consultas WHERE 1=1`+where+
		` ORDER BY fecha DESC, id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Fila
	for rows.Next() {
		fila, err := leerFila(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, fila)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- dashboard

// Porcion es una parte de una gráfica de dona o de barra apilada.
type Porcion struct {
	Clave, Etiqueta string
	Total, Pct      int
}

// BarraH es una barra horizontal simple (horarios).
type BarraH struct {
	Etiqueta string
	Total    int
	Pct      int
}

// Columna es una columna de la gráfica de consultas por día; Alto va en píxeles.
type Columna struct {
	Etiqueta string
	Total    int
	Alto     int
}

var colorGrafica = map[string]string{"pendiente": "#3b82f6", "verde": "#22c55e", "rojo": "#ef4444"}

func armarPorciones(conteos map[string]int, claves []string, etiquetas map[string]string) []Porcion {
	total := 0
	for _, c := range claves {
		total += conteos[c]
	}
	out := make([]Porcion, 0, len(claves))
	for _, c := range claves {
		p := Porcion{Clave: c, Etiqueta: etiquetas[c], Total: conteos[c]}
		if total > 0 {
			p.Pct = int(math.Round(float64(p.Total) * 100 / float64(total)))
		}
		out = append(out, p)
	}
	return out
}

// gradienteDonut arma el conic-gradient de la dona de estados.
func gradienteDonut(ps []Porcion) template.CSS {
	total := 0
	for _, p := range ps {
		total += p.Total
	}
	if total == 0 {
		return template.CSS("conic-gradient(#e5e7eb 0% 100%)")
	}
	var partes []string
	acum := 0.0
	for _, p := range ps {
		if p.Total == 0 {
			continue
		}
		ini := acum
		acum += float64(p.Total) * 100 / float64(total)
		partes = append(partes, fmt.Sprintf("%s %.2f%% %.2f%%", colorGrafica[p.Clave], ini, acum))
	}
	return template.CSS("conic-gradient(" + strings.Join(partes, ", ") + ")")
}

func porcentajes(totales []int) []int {
	mayor := 0
	for _, t := range totales {
		if t > mayor {
			mayor = t
		}
	}
	out := make([]int, len(totales))
	for i, t := range totales {
		if mayor > 0 {
			out[i] = t * 100 / mayor
			if out[i] < 4 {
				out[i] = 4
			}
		}
	}
	return out
}

const altoMinCol, altoMaxCol = 10, 120

func diaCorto(fecha string) string {
	if len(fecha) == 10 {
		return fecha[8:10] + "/" + fecha[5:7]
	}
	return fecha
}

func conteoPor(campo string, f Filtro, conEstado bool) (map[string]int, error) {
	where, args := condiciones(f, conEstado, true)
	rows, err := db.Query(`SELECT `+campo+`, COUNT(*) FROM consultas WHERE 1=1`+where+` GROUP BY `+campo, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

func clasesDistintas(f Filtro) (int, error) {
	where, args := condiciones(f, false, true)
	var n int
	err := db.QueryRow(`SELECT COUNT(DISTINCT clase) FROM consultas WHERE 1=1`+where, args...).Scan(&n)
	return n, err
}

func horariosPedidos(f Filtro, limite int) ([]BarraH, error) {
	where, args := condiciones(f, false, true)
	args = append(args, limite)
	rows, err := db.Query(`SELECT `+horarioSQL+` AS h, COUNT(*) AS n FROM consultas WHERE 1=1`+where+
		` GROUP BY h ORDER BY n DESC, h LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BarraH
	var totales []int
	for rows.Next() {
		var h string
		var n int
		if err := rows.Scan(&h, &n); err != nil {
			return nil, err
		}
		out = append(out, BarraH{Etiqueta: horarioBonito(h), Total: n})
		totales = append(totales, n)
	}
	for i, p := range porcentajes(totales) {
		out[i].Pct = p
	}
	return out, rows.Err()
}

// consultasPorDia devuelve los últimos 14 días con consultas, del más viejo al más nuevo.
func consultasPorDia(f Filtro) ([]Columna, error) {
	where, args := condiciones(f, false, true)
	rows, err := db.Query(`SELECT fecha, COUNT(*) FROM consultas WHERE fecha <> ''`+where+
		` GROUP BY fecha ORDER BY fecha DESC LIMIT 14`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []Columna
	mayor := 0
	for rows.Next() {
		var fecha string
		var n int
		if err := rows.Scan(&fecha, &n); err != nil {
			return nil, err
		}
		cols = append(cols, Columna{Etiqueta: diaCorto(fecha), Total: n})
		if n > mayor {
			mayor = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(cols)-1; i < j; i, j = i+1, j-1 { // pasan a orden cronológico
		cols[i], cols[j] = cols[j], cols[i]
	}
	for i := range cols {
		cols[i].Alto = altoMinCol + cols[i].Total*(altoMaxCol-altoMinCol)/mayor
	}
	return cols, nil
}
