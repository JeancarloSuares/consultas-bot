package app

import (
	"strings"
	"testing"
)

func cargar(t *testing.T) {
	t.Helper()
	if err := CargarCatalogo("../../config/catalogo.json"); err != nil {
		t.Fatalf("no se pudo cargar el catálogo de prueba: %v", err)
	}
}

func TestPareceConsulta(t *testing.T) {
	cargar(t)
	extras, err := CargarPalabras("../../config/palabras.txt")
	if err != nil {
		t.Fatal(err)
	}
	if extras == 0 {
		t.Fatal("palabras.txt debería tener líneas extra")
	}

	pasan := []string{
		"hay posibilidades de apertura de una nueva sección de programación estructurada?",
		"buenas, necesito una seccion de redes 1 en la noche",
		"redes 1 en la tarde porfa",
		"alguien sabe si abren poo en la mañana",
		"cuando abren la matricula",
		"quiero ver contabilidad financiera de noche",
		"¿se podrá cambiar de horario?",
	}
	for _, m := range pasan {
		if !pareceConsulta(m) {
			t.Errorf("debía pasar el filtro: %q", m)
		}
	}

	noPasan := []string{
		"buenos días a todos",
		"gracias por la ayuda compañeros",
		"ya subieron las notas del parcial",
		"buenas tardes",
		"nos vemos mañana en la reunión",
	}
	for _, m := range noPasan {
		if pareceConsulta(m) {
			t.Errorf("no debía pasar el filtro: %q", m)
		}
	}
}

func TestPromptSistemaIncluyePistasDePalabras(t *testing.T) {
	cargar(t)
	if _, err := CargarPalabras("../../config/palabras.txt"); err != nil {
		t.Fatal(err)
	}

	prompt := promptSistema()
	for _, pista := range []string{
		"frase: nueva seccion",
		"prefijo: tempranito",
		"coincidencia exacta: poo",
		"frase: estructuras de datos",
	} {
		if !strings.Contains(prompt, pista) {
			t.Errorf("el prompt no incluye la pista %q", pista)
		}
	}
}
