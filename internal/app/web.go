package app

import (
	"crypto/subtle"
	"embed"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

//go:embed templates/*.html
var plantillasFS embed.FS

var tpl = template.Must(template.ParseFS(plantillasFS, "templates/*.html"))

// Captura es el estado de la barra de fechas en la que el bot analiza mensajes.
type Captura struct {
	Inicio, Fin, Mensaje string
	Activa               bool
}

type datosStats struct {
	F           Filtro
	Barras      []Barra
	Total       int
	MostrarPlan bool
	TituloPlan  string
	Rango       string
}

type datosVista struct {
	F       Filtro
	Filas   []Fila
	Dias    []Dia
	Stats   datosStats
	SinPlan int
}

type datosPanel struct {
	Captura Captura
	Vista   datosVista
}

func falla(w http.ResponseWriter, err error) {
	log.Println("web:", err)
	http.Error(w, "Error interno: "+err.Error(), http.StatusInternalServerError)
}

func render(w http.ResponseWriter, nombre string, datos any) {
	if err := tpl.ExecuteTemplate(w, nombre, datos); err != nil {
		log.Println("web:", err)
	}
}

func auth(usuario, clave string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		okU := subtle.ConstantTimeCompare([]byte(u), []byte(usuario)) == 1
		okP := subtle.ConstantTimeCompare([]byte(p), []byte(clave)) == 1
		if !ok || !okU || !okP {
			w.Header().Set("WWW-Authenticate", `Basic realm="Panel de consultas"`)
			http.Error(w, "No autorizado", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// rangoFiltro describe un rango de fechas en palabras ("del 1 dic 2026 al 15 dic 2026").
func rangoFiltro(f Filtro) string {
	switch {
	case f.Desde != "" && f.Desde == f.Hasta:
		return fmtFecha(f.Desde, true)
	case f.Desde != "" && f.Hasta != "":
		return "del " + fmtFecha(f.Desde, true) + " al " + fmtFecha(f.Hasta, true)
	case f.Desde != "":
		return "desde el " + fmtFecha(f.Desde, true)
	case f.Hasta != "":
		return "hasta el " + fmtFecha(f.Hasta, true)
	}
	return ""
}

func estadoCaptura() Captura {
	ini, fin := ventana()
	c := Captura{Inicio: ini, Fin: fin, Activa: dentroDeVentana(hoyHN())}
	rango := rangoFiltro(Filtro{Desde: ini, Hasta: fin})
	switch {
	case ini == "" && fin == "":
		c.Mensaje = "Sin fechas definidas: se analizan todos los mensajes del grupo."
	case c.Activa:
		c.Mensaje = "Se analizan los mensajes " + rango + ". Fuera de ese rango no se usa Groq."
	default:
		c.Mensaje = "Hoy está fuera del rango (" + rango + "): los mensajes se ignoran y no se usa Groq."
	}
	return c
}

func filtroDe(r *http.Request) Filtro {
	q := r.URL.Query()
	f := Filtro{Plan: q.Get("plan"), Estado: q.Get("estado"), Desde: q.Get("desde"), Hasta: q.Get("hasta")}
	switch f.Plan {
	case "", "nuevo", "viejo", "por_confirmar":
	default:
		f.Plan = ""
	}
	switch f.Estado {
	case "", "pendiente", "verde", "rojo":
	default:
		f.Estado = ""
	}
	if !fechaValida(f.Desde) {
		f.Desde = ""
	}
	if !fechaValida(f.Hasta) {
		f.Hasta = ""
	}
	if f.Desde != "" && f.Hasta != "" && f.Desde > f.Hasta {
		f.Desde, f.Hasta = f.Hasta, f.Desde
	}
	return f
}

func armarStats(f Filtro) (datosStats, error) {
	barras, total, err := estadisticas(f)
	s := datosStats{F: f, Barras: barras, Total: total, MostrarPlan: f.Plan == "", Rango: rangoFiltro(f)}
	s.TituloPlan = map[string]string{
		"nuevo": "Plan nuevo (ISC)", "viejo": "Plan viejo (IS)", "por_confirmar": "Por confirmar",
	}[f.Plan]
	return s, err
}

func armarVista(f Filtro) (datosVista, error) {
	v := datosVista{F: f, SinPlan: contarSinPlan()}
	var err error
	if v.Filas, err = filas(f); err != nil {
		return v, err
	}
	if v.Dias, err = diasConConsultas(f); err != nil {
		return v, err
	}
	v.Stats, err = armarStats(f)
	return v, err
}

func iniciarWeb() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		v, err := armarVista(Filtro{})
		if err != nil {
			falla(w, err)
			return
		}
		render(w, "panel.html", datosPanel{Captura: estadoCaptura(), Vista: v})
	})

	// Filtros, botones de días y tabla: todo se recarga junto.
	mux.HandleFunc("GET /vista", func(w http.ResponseWriter, r *http.Request) {
		v, err := armarVista(filtroDe(r))
		if err != nil {
			falla(w, err)
			return
		}
		w.Header().Set("HX-Trigger", "refrescar-stats")
		render(w, "vista", v)
	})

	// Solo las barras de estadísticas (se piden al cambiar o borrar consultas).
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		s, err := armarStats(filtroDe(r))
		if err != nil {
			falla(w, err)
			return
		}
		render(w, "stats", s)
	})

	mux.HandleFunc("POST /ventana", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "formulario inválido", http.StatusBadRequest)
			return
		}
		ini, fin := r.FormValue("inicio"), r.FormValue("fin")
		c := estadoCaptura()
		switch {
		case (ini != "" && !fechaValida(ini)) || (fin != "" && !fechaValida(fin)):
			c.Mensaje = "⚠ Fecha inválida. No se guardó nada."
		case ini != "" && fin != "" && fin < ini:
			c.Mensaje = "⚠ La fecha final no puede ser anterior a la inicial. No se guardó nada."
		default:
			if err := guardarVentana(ini, fin); err != nil {
				falla(w, err)
				return
			}
			c = estadoCaptura()
		}
		render(w, "captura", c)
	})

	mux.HandleFunc("POST /ventana/quitar", func(w http.ResponseWriter, r *http.Request) {
		if err := guardarVentana("", ""); err != nil {
			falla(w, err)
			return
		}
		render(w, "captura", estadoCaptura())
	})

	mux.HandleFunc("POST /estado/{id}/{estado}", func(w http.ResponseWriter, r *http.Request) {
		e := r.PathValue("estado")
		if e != "pendiente" && e != "verde" && e != "rojo" {
			http.Error(w, "estado inválido", http.StatusBadRequest)
			return
		}
		id := r.PathValue("id")
		if err := actualizarEstado(id, e); err != nil {
			falla(w, err)
			return
		}
		devolverFila(w, id)
	})

	mux.HandleFunc("POST /plan/{id}/{plan}", func(w http.ResponseWriter, r *http.Request) {
		p := r.PathValue("plan")
		if p != "nuevo" && p != "viejo" {
			http.Error(w, "plan inválido", http.StatusBadRequest)
			return
		}
		id := r.PathValue("id")
		if err := asignarPlan(id, p); err != nil {
			falla(w, err)
			return
		}
		w.Header().Set("HX-Trigger", "refrescar-stats")
		devolverFila(w, id)
	})

	mux.HandleFunc("POST /borrar/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := borrar(r.PathValue("id")); err != nil {
			falla(w, err)
			return
		}
		w.Header().Set("HX-Trigger", "refrescar-stats")
		w.WriteHeader(http.StatusOK) // respuesta vacía: HTMX quita la fila
	})

	mux.HandleFunc("GET /exportar", func(w http.ResponseWriter, r *http.Request) {
		ruta, err := ExportarExcel()
		if err != nil {
			falla(w, err)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(ruta)+`"`)
		http.ServeFile(w, r, ruta)
	})

	registrarHerramientas(mux)

	puerto := os.Getenv("PORT")
	if puerto == "" {
		puerto = "8080"
	}
	var h http.Handler = mux
	addr := "127.0.0.1:" + puerto
	usuario, clave := os.Getenv("PANEL_USER"), os.Getenv("PANEL_PASS")
	if usuario != "" && clave != "" {
		addr = ":" + puerto
		h = auth(usuario, clave, mux)
	} else {
		log.Println("PANEL_USER/PANEL_PASS vacíos: el panel solo escucha en 127.0.0.1 (esta computadora)")
	}
	log.Println("panel en http://localhost:" + puerto)
	if err := http.ListenAndServe(addr, h); err != nil {
		log.Fatal(err)
	}
}

func devolverFila(w http.ResponseWriter, id string) {
	f, err := filaPorID(id)
	if err != nil {
		falla(w, err)
		return
	}
	render(w, "fila", f)
}
