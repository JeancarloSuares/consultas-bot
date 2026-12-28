package app

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const maxPlantilla = 15 << 20 // 15 MB

func rutaPlantilla() string {
	if p := os.Getenv("EXCEL_PLANTILLA"); p != "" {
		return p
	}
	return "data/plantilla.xlsx"
}

type datosHerramientas struct {
	Existe  bool
	Fecha   string // última vez que se subió la plantilla
	Mensaje string
	Error   bool
	Pestana string

	SheetsURL string // enlace a la hoja en línea; vacío si no está configurada
}

func estadoHerramientas(mensaje string, esError bool) datosHerramientas {
	d := datosHerramientas{Mensaje: mensaje, Error: esError, SheetsURL: urlSheets(), Pestana: "excel"}
	if info, err := os.Stat(rutaPlantilla()); err == nil {
		d.Existe = true
		d.Fecha = info.ModTime().In(zonaHN).Format("2006-01-02 15:04")
	}
	return d
}

// validarPlantilla comprueba que el archivo sea un Excel con las hojas
// "Consultas IS" y "Consultas ISC" y sus encabezados.
func validarPlantilla(ruta string) error {
	f, err := excelize.OpenFile(ruta)
	if err != nil {
		return fmt.Errorf("no es un Excel (.xlsx) válido")
	}
	defer f.Close()
	for _, hoja := range []string{hojaViejo, hojaNuevo} {
		if _, _, err := detectarTabla(f, hoja); err != nil {
			return err
		}
	}
	return nil
}

func subirPlantilla(w http.ResponseWriter, r *http.Request) {
	aviso := func(msg string) { render(w, "herramientas", estadoHerramientas("⚠ "+msg, true)) }

	r.Body = http.MaxBytesReader(w, r.Body, maxPlantilla)
	if err := r.ParseMultipartForm(maxPlantilla); err != nil {
		aviso("El archivo es muy grande (máximo 15 MB) o el envío falló.")
		return
	}
	file, cab, err := r.FormFile("archivo")
	if err != nil {
		aviso("Elegí primero un archivo .xlsx.")
		return
	}
	defer file.Close()
	if !strings.EqualFold(filepath.Ext(cab.Filename), ".xlsx") {
		aviso("El archivo debe ser un Excel .xlsx.")
		return
	}

	destino := rutaPlantilla()
	if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
		falla(w, err)
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(destino), "plantilla-*.xlsx")
	if err != nil {
		falla(w, err)
		return
	}
	defer os.Remove(tmp.Name()) // si todo sale bien ya no existe y no pasa nada
	_, err = io.Copy(tmp, file)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		falla(w, err)
		return
	}

	if err := validarPlantilla(tmp.Name()); err != nil {
		aviso("No se cambió nada. " + err.Error())
		return
	}
	if _, err := os.Stat(destino); err == nil {
		_ = os.Rename(destino, destino+".bak") // copia de la plantilla anterior
	}
	if err := os.Rename(tmp.Name(), destino); err != nil {
		falla(w, err)
		return
	}
	render(w, "herramientas", estadoHerramientas("✅ Plantilla actualizada. La próxima exportación ya la usa.", false))
}

// descargarRespaldo manda una copia consistente de la base de datos.
func descargarRespaldo(w http.ResponseWriter, r *http.Request) {
	nombre := "consultas-respaldo-" + time.Now().In(zonaHN).Format("2006-01-02_150405") + ".db"
	ruta := filepath.Join(os.TempDir(), nombre)
	defer os.Remove(ruta)
	if _, err := db.Exec(`VACUUM INTO ?`, ruta); err != nil {
		falla(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+nombre+`"`)
	http.ServeFile(w, r, ruta)
}

func registrarHerramientas(mux *http.ServeMux) {
	mux.HandleFunc("GET /herramientas", func(w http.ResponseWriter, r *http.Request) {
		render(w, "herramientas", estadoHerramientas("", false))
	})
	mux.HandleFunc("POST /plantilla", subirPlantilla)
	mux.HandleFunc("GET /respaldo", descargarRespaldo)
	registrarSheets(mux)
}
