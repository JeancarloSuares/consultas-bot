package main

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

type datosPanel struct {
	Filas              []Fila
	TopNuevo, TopViejo []Top
	SinPlan            int
}

func falla(w http.ResponseWriter, err error) {
	log.Println("web:", err)
	http.Error(w, "Error interno: "+err.Error(), http.StatusInternalServerError)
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

func iniciarWeb() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		fs, err := filas("", "")
		if err != nil {
			falla(w, err)
			return
		}
		nuevo, err := topPedidas("nuevo")
		if err != nil {
			falla(w, err)
			return
		}
		viejo, err := topPedidas("viejo")
		if err != nil {
			falla(w, err)
			return
		}
		if err := tpl.ExecuteTemplate(w, "panel.html", datosPanel{fs, nuevo, viejo, contarSinPlan()}); err != nil {
			log.Println("web:", err)
		}
	})

	mux.HandleFunc("GET /tabla", func(w http.ResponseWriter, r *http.Request) {
		fs, err := filas(r.URL.Query().Get("plan"), r.URL.Query().Get("estado"))
		if err != nil {
			falla(w, err)
			return
		}
		if err := tpl.ExecuteTemplate(w, "tabla", fs); err != nil {
			log.Println("web:", err)
		}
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
		devolverFila(w, id)
	})

	mux.HandleFunc("POST /borrar/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := borrar(r.PathValue("id")); err != nil {
			falla(w, err)
			return
		}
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
	if err := tpl.ExecuteTemplate(w, "fila", f); err != nil {
		log.Println("web:", err)
	}
}
