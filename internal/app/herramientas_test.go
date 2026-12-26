package app

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHerramientasRenderiza(t *testing.T) {
	var sb strings.Builder
	d := datosHerramientas{Existe: true, Fecha: "2026-12-26 15:30", Mensaje: "✅ listo"}
	if err := tpl.ExecuteTemplate(&sb, "herramientas", d); err != nil {
		t.Fatal(err)
	}
	html := sb.String()
	for _, trozo := range []string{
		`id="herramientas"`, `hx-post="/plantilla"`, `hx-encoding="multipart/form-data"`,
		`href="/respaldo"`, "última actualización 2026-12-26 15:30", "✅ listo", "text-green-700",
	} {
		if !strings.Contains(html, trozo) {
			t.Errorf("falta %q en el HTML", trozo)
		}
	}

	sb.Reset()
	if err := tpl.ExecuteTemplate(&sb, "herramientas", datosHerramientas{Mensaje: "⚠ mal", Error: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), "Todavía no hay plantilla") || !strings.Contains(sb.String(), "text-red-700") {
		t.Error("sin plantilla y con error debía avisarlo en rojo")
	}
}

func enviarPlantilla(t *testing.T, nombre string, contenido []byte) string {
	t.Helper()
	var cuerpo bytes.Buffer
	mp := multipart.NewWriter(&cuerpo)
	if nombre != "" {
		parte, err := mp.CreateFormFile("archivo", nombre)
		if err != nil {
			t.Fatal(err)
		}
		parte.Write(contenido)
	}
	mp.Close()
	req := httptest.NewRequest(http.MethodPost, "/plantilla", &cuerpo)
	req.Header.Set("Content-Type", mp.FormDataContentType())
	rec := httptest.NewRecorder()
	subirPlantilla(rec, req)
	return rec.Body.String()
}

func TestSubirPlantillaRechazaLoQueNoEsXlsx(t *testing.T) {
	dir := t.TempDir()
	destino := filepath.Join(dir, "plantilla.xlsx")
	t.Setenv("EXCEL_PLANTILLA", destino)

	if out := enviarPlantilla(t, "", nil); !strings.Contains(out, "Elegí primero un archivo") {
		t.Errorf("sin archivo debía avisar: %s", out)
	}
	if out := enviarPlantilla(t, "datos.txt", []byte("hola")); !strings.Contains(out, "debe ser un Excel .xlsx") {
		t.Errorf("un .txt debía rechazarse: %s", out)
	}
	if _, err := os.Stat(destino); err == nil {
		t.Error("no debía crearse la plantilla con un archivo rechazado")
	}
}
