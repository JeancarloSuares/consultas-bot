package main

import (
	"regexp"
	"strings"
)

var (
	quitarTildes = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")
	reParentesis = regexp.MustCompile(`\(.*?\)`)
	reEspacios   = regexp.MustCompile(`\s+`)
)

// norm deja un texto en minúsculas, sin tildes, sin paréntesis y sin espacios
// repetidos. Sirve para comparar nombres de clases y encabezados del Excel.
func norm(s string) string {
	s = quitarTildes.Replace(strings.ToLower(s))
	s = reParentesis.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "ing.", "ingenieria")
	return reEspacios.ReplaceAllString(strings.TrimSpace(s), " ")
}
