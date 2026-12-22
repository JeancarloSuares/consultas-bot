package app

import (
	"regexp"
	"strings"
)

var (
	quitarTildes = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")
	reParentesis = regexp.MustCompile(`\(.*?\)`)
	reEspacios   = regexp.MustCompile(`\s+`)
)

// horarioBonito convierte lo que se guarda ("13:00", "manana") en texto para mostrar.
func horarioBonito(h string) string {
	switch {
	case strings.Contains(h, ":"):
		return hora12(h)
	case h == "manana":
		return "mañana"
	case h == "sabado":
		return "sábado"
	case h == "" || h == "desconocido":
		return "sin horario"
	}
	return h
}

// norm deja un texto en minúsculas, sin tildes, sin paréntesis y sin espacios
// repetidos. Sirve para comparar nombres de clases y encabezados del Excel.
func norm(s string) string {
	s = quitarTildes.Replace(strings.ToLower(s))
	s = reParentesis.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "ing.", "ingenieria")
	return reEspacios.ReplaceAllString(strings.TrimSpace(s), " ")
}
