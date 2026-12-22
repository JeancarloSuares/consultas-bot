package app

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

var db *sql.DB

// Horario a mostrar: la hora si la dieron, si no la franja, si no "sin horario".
const horarioSQL = `CASE WHEN hora <> '' THEN hora WHEN franja IN ('', 'desconocido') THEN 'sin horario' ELSE franja END`

const columnasFila = `id, usuario, texto, clase, plan, ` + horarioSQL + `, estado, fecha`

type Fila struct {
	ID                                                  int
	Usuario, Texto, Clase, Plan, Horario, Estado, Fecha string
}

// Filtro son las opciones que se eligen en el panel (todas opcionales).
type Filtro struct{ Plan, Estado, Desde, Hasta string }

// Barra es una clase en la gráfica de estadísticas.
type Barra struct {
	Clase, Plan, Horario     string
	Total, HorarioTotal, Pct int
}

// Dia es un día con consultas, para los botones de la barra de fechas.
type Dia struct {
	Fecha, Etiqueta string
	Total           int
}

type ConsultaExp struct {
	ID, Plan, Franja, Hora, Tipo, Estado, Actualizado string
}

type conteo struct {
	Clase, Plan, Horario string
	N                    int
}

func initDB() error {
	ruta := os.Getenv("DB_PATH")
	if ruta == "" {
		ruta = "data/consultas.db"
	}
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return err
	}
	var err error
	db, err = sql.Open("sqlite", "file:"+filepath.ToSlash(ruta)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return err
	}
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS consultas (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		message_id INTEGER UNIQUE,
		usuario TEXT NOT NULL DEFAULT '',
		texto TEXT NOT NULL DEFAULT '',
		grupo TEXT NOT NULL DEFAULT '',
		codigo TEXT NOT NULL DEFAULT '',
		clase TEXT NOT NULL DEFAULT '',
		plan TEXT NOT NULL DEFAULT 'por_confirmar',
		franja TEXT NOT NULL DEFAULT '',
		hora TEXT NOT NULL DEFAULT '',
		tipo TEXT NOT NULL DEFAULT '',
		estado TEXT NOT NULL DEFAULT 'pendiente',
		fecha TEXT NOT NULL DEFAULT '',
		creado TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		actualizado TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		return err
	}
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS ajustes (
		clave TEXT PRIMARY KEY,
		valor TEXT NOT NULL
	)`); err != nil {
		return err
	}

	// Bases creadas con la versión anterior no tienen la columna "fecha".
	var existe int
	_ = db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('consultas') WHERE name = 'fecha'`).Scan(&existe)
	if existe == 0 {
		if _, err = db.Exec(`ALTER TABLE consultas ADD COLUMN fecha TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	// Completa la fecha de las consultas viejas con el día en que se guardaron (hora de Honduras).
	_, err = db.Exec(`UPDATE consultas SET fecha = date(creado, '-6 hours') WHERE fecha = ''`)
	return err
}

// ---------------------------------------------------------------- ajustes

func ajuste(clave string) string {
	var v string
	_ = db.QueryRow(`SELECT valor FROM ajustes WHERE clave = ?`, clave).Scan(&v)
	return v
}

func guardarAjuste(clave, valor string) error {
	_, err := db.Exec(`INSERT INTO ajustes (clave, valor) VALUES (?, ?)
		ON CONFLICT(clave) DO UPDATE SET valor = excluded.valor`, clave, valor)
	return err
}

// ventana devuelve el rango de fechas (AAAA-MM-DD) en el que el bot analiza
// mensajes. Vacío = sin límite.
func ventana() (inicio, fin string) {
	return ajuste("ventana_inicio"), ajuste("ventana_fin")
}

func guardarVentana(inicio, fin string) error {
	if err := guardarAjuste("ventana_inicio", inicio); err != nil {
		return err
	}
	return guardarAjuste("ventana_fin", fin)
}

// ---------------------------------------------------------------- consultas

func guardar(msgID int, usuario, texto, fecha string, r Resuelta) error {
	_, err := db.Exec(`INSERT OR IGNORE INTO consultas
		(message_id, usuario, texto, grupo, codigo, clase, plan, franja, hora, tipo, fecha)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		msgID, usuario, texto, r.Grupo, r.ID, r.Clase, r.Plan, r.Franja, r.Hora, r.Tipo, fecha)
	return err
}

// yaProcesado evita gastar Groq en mensajes que ya se guardaron antes.
func yaProcesado(msgID int) bool {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM consultas WHERE message_id BETWEEN ? AND ?`,
		msgID*10, msgID*10+9).Scan(&n)
	return n > 0
}

// condiciones arma el WHERE según el filtro; estado y fechas solo si se piden.
func condiciones(f Filtro, conEstado, conFechas bool) (string, []any) {
	var sb strings.Builder
	var args []any
	if f.Plan != "" {
		sb.WriteString(" AND plan = ?")
		args = append(args, f.Plan)
	}
	if conEstado && f.Estado != "" {
		sb.WriteString(" AND estado = ?")
		args = append(args, f.Estado)
	}
	if conFechas {
		if f.Desde != "" {
			sb.WriteString(" AND fecha >= ?")
			args = append(args, f.Desde)
		}
		if f.Hasta != "" {
			sb.WriteString(" AND fecha <= ?")
			args = append(args, f.Hasta)
		}
	}
	return sb.String(), args
}

type escaner interface{ Scan(dest ...any) error }

func leerFila(s escaner) (Fila, error) {
	var f Fila
	err := s.Scan(&f.ID, &f.Usuario, &f.Texto, &f.Clase, &f.Plan, &f.Horario, &f.Estado, &f.Fecha)
	if err == nil {
		f.Horario = horarioBonito(f.Horario)
		if f.Fecha != "" {
			f.Fecha = fmtFecha(f.Fecha, false)
		}
	}
	return f, err
}

func filas(f Filtro) ([]Fila, error) {
	where, args := condiciones(f, true, true)
	rows, err := db.Query(`SELECT `+columnasFila+` FROM consultas WHERE 1=1`+where+` ORDER BY id DESC LIMIT 300`, args...)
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

func filaPorID(id string) (Fila, error) {
	return leerFila(db.QueryRow(`SELECT `+columnasFila+` FROM consultas WHERE id = ?`, id))
}

// estadisticas cuenta las consultas por clase (según plan y fechas del filtro).
// Devuelve las barras más grandes y el total de consultas del filtro.
func estadisticas(f Filtro) ([]Barra, int, error) {
	where, args := condiciones(f, false, true)
	rows, err := db.Query(`SELECT clase, plan, `+horarioSQL+` AS h, COUNT(*)
		FROM consultas WHERE 1=1`+where+` GROUP BY clase, plan, h`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var cs []conteo
	total := 0
	for rows.Next() {
		var c conteo
		if err := rows.Scan(&c.Clase, &c.Plan, &c.Horario, &c.N); err != nil {
			return nil, 0, err
		}
		total += c.N
		cs = append(cs, c)
	}
	return armarBarras(cs, 15), total, rows.Err()
}

// armarBarras suma por clase, ordena de más a menos pedida y calcula el
// horario más solicitado de cada una.
func armarBarras(cs []conteo, limite int) []Barra {
	type clave struct{ clase, plan string }
	totales := map[clave]int{}
	horarios := map[clave][]conteo{}
	var orden []clave
	for _, c := range cs {
		k := clave{c.Clase, c.Plan}
		if _, ok := totales[k]; !ok {
			orden = append(orden, k)
		}
		totales[k] += c.N
		horarios[k] = append(horarios[k], c)
	}

	barras := make([]Barra, 0, len(orden))
	for _, k := range orden {
		mejor := horarios[k][0]
		for _, h := range horarios[k][1:] {
			if h.N > mejor.N || (h.N == mejor.N && h.Horario < mejor.Horario) {
				mejor = h
			}
		}
		barras = append(barras, Barra{
			Clase: k.clase, Plan: k.plan, Total: totales[k],
			Horario: horarioBonito(mejor.Horario), HorarioTotal: mejor.N,
		})
	}
	sort.SliceStable(barras, func(i, j int) bool {
		if barras[i].Total != barras[j].Total {
			return barras[i].Total > barras[j].Total
		}
		return barras[i].Clase < barras[j].Clase
	})
	if limite > 0 && len(barras) > limite {
		barras = barras[:limite]
	}
	if len(barras) > 0 {
		mayor := barras[0].Total
		for i := range barras {
			barras[i].Pct = barras[i].Total * 100 / mayor
			if barras[i].Pct < 4 {
				barras[i].Pct = 4 // que siempre se vea un poco de barra
			}
		}
	}
	return barras
}

// diasConConsultas lista los últimos días con consultas (según plan y estado del filtro).
func diasConConsultas(f Filtro) ([]Dia, error) {
	where, args := condiciones(f, true, false)
	rows, err := db.Query(`SELECT fecha, COUNT(*) FROM consultas WHERE fecha <> ''`+where+
		` GROUP BY fecha ORDER BY fecha DESC LIMIT 14`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Dia
	for rows.Next() {
		var d Dia
		if err := rows.Scan(&d.Fecha, &d.Total); err != nil {
			return nil, err
		}
		d.Etiqueta = fmtFecha(d.Fecha, false)
		out = append(out, d)
	}
	return out, rows.Err()
}

func contarSinPlan() int {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM consultas WHERE plan = 'por_confirmar'`).Scan(&n)
	return n
}

func actualizarEstado(id, estado string) error {
	_, err := db.Exec(`UPDATE consultas SET estado = ?, actualizado = CURRENT_TIMESTAMP WHERE id = ?`, estado, id)
	return err
}

// asignarPlan fija el plan de una consulta "por_confirmar" y, si se conoce la
// materia, la cambia por la clase exacta de ese plan (código y nombre).
func asignarPlan(id, plan string) error {
	var grupo string
	if err := db.QueryRow(`SELECT grupo FROM consultas WHERE id = ?`, id).Scan(&grupo); err != nil {
		return err
	}
	for _, o := range porGrupo[grupo] {
		if o.Plan == plan {
			_, err := db.Exec(`UPDATE consultas SET plan = ?, codigo = ?, clase = ? WHERE id = ?`,
				plan, o.ID, o.Nombre, id)
			return err
		}
	}
	_, err := db.Exec(`UPDATE consultas SET plan = ? WHERE id = ?`, plan, id)
	return err
}

func borrar(id string) error {
	_, err := db.Exec(`DELETE FROM consultas WHERE id = ?`, id)
	return err
}

// consultasParaExportar devuelve las consultas con plan y clase ya definidos.
func consultasParaExportar() ([]ConsultaExp, error) {
	rows, err := db.Query(`SELECT codigo, plan, franja, hora, tipo, estado, actualizado
		FROM consultas WHERE plan IN ('nuevo', 'viejo') AND codigo <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConsultaExp
	for rows.Next() {
		var c ConsultaExp
		if err := rows.Scan(&c.ID, &c.Plan, &c.Franja, &c.Hora, &c.Tipo, &c.Estado, &c.Actualizado); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
