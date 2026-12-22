package main

import (
	"database/sql"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

var db *sql.DB

// Horario a mostrar: la hora si la dieron, si no la franja, si no "sin horario".
const horarioSQL = `CASE WHEN hora <> '' THEN hora WHEN franja IN ('', 'desconocido') THEN 'sin horario' ELSE franja END`

type Fila struct {
	ID                                           int
	Usuario, Texto, Clase, Plan, Horario, Estado string
}

type Top struct {
	Clase, Horario string
	Total          int
}

type ConsultaExp struct {
	ID, Plan, Franja, Hora, Tipo, Estado, Actualizado string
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
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS consultas (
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
		creado TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		actualizado TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`)
	return err
}

func guardar(msgID int, usuario, texto string, r Resuelta) error {
	_, err := db.Exec(`INSERT OR IGNORE INTO consultas
		(message_id, usuario, texto, grupo, codigo, clase, plan, franja, hora, tipo)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		msgID, usuario, texto, r.Grupo, r.ID, r.Clase, r.Plan, r.Franja, r.Hora, r.Tipo)
	return err
}

// yaProcesado evita gastar Groq en mensajes que ya se guardaron antes.
func yaProcesado(msgID int) bool {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM consultas WHERE message_id BETWEEN ? AND ?`,
		msgID*10, msgID*10+9).Scan(&n)
	return n > 0
}

func filas(plan, estado string) ([]Fila, error) {
	q := `SELECT id, usuario, texto, clase, plan, ` + horarioSQL + `, estado FROM consultas WHERE 1=1`
	var args []any
	if plan != "" {
		q += ` AND plan = ?`
		args = append(args, plan)
	}
	if estado != "" {
		q += ` AND estado = ?`
		args = append(args, estado)
	}
	rows, err := db.Query(q+` ORDER BY id DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Fila
	for rows.Next() {
		var f Fila
		if err := rows.Scan(&f.ID, &f.Usuario, &f.Texto, &f.Clase, &f.Plan, &f.Horario, &f.Estado); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func filaPorID(id string) (Fila, error) {
	var f Fila
	err := db.QueryRow(`SELECT id, usuario, texto, clase, plan, `+horarioSQL+`, estado
		FROM consultas WHERE id = ?`, id).
		Scan(&f.ID, &f.Usuario, &f.Texto, &f.Clase, &f.Plan, &f.Horario, &f.Estado)
	return f, err
}

func topPedidas(plan string) ([]Top, error) {
	rows, err := db.Query(`SELECT clase, `+horarioSQL+` AS h, COUNT(*) AS c
		FROM consultas WHERE plan = ? GROUP BY clase, h ORDER BY c DESC, clase LIMIT 10`, plan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Top
	for rows.Next() {
		var t Top
		if err := rows.Scan(&t.Clase, &t.Horario, &t.Total); err != nil {
			return nil, err
		}
		out = append(out, t)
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
// materia, la cambia por la clase exacta de ese plan (cÃ³digo y nombre).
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
