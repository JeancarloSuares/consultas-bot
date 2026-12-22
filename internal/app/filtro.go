package app

import (
	"bufio"
	"os"
	"strings"
	"unicode"
)

// Prefijos básicos: si una palabra del mensaje EMPIEZA así, se analiza con Groq.
var prefijosBase = []string{
	"secci", "apertur", "reapertur", "abrir", "abren", "abran", "abrira", "abriran", "abrieran",
	"habilit", "cupo", "ampliar", "horario", "posibilidad", "jornada", "turno",
	"matricul", "prematricul", "teledocencia", "learning", "virtual",
	"nocturn", "matutin", "vespertin", "sabado",
}

var (
	prefijos     []string
	exactos      = map[string]bool{}
	frases       []string
	pistasPrompt []string
)

func normTxt(s string) string { return quitarTildes.Replace(strings.ToLower(strings.TrimSpace(s))) }

func esSeparador(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// CargarPalabras prepara el filtro previo a Groq: los prefijos básicos, el
// nombre de cada clase del catálogo y las palabras extra de palabras.txt
// (opcional). Devuelve cuántas líneas extra leyó del archivo.
func CargarPalabras(ruta string) (int, error) {
	prefijos = append([]string(nil), prefijosBase...)
	exactos = map[string]bool{}
	frases = nil
	pistasPrompt = nil
	for _, c := range catalogo {
		if n := norm(c.Nombre); len(n) >= 6 {
			frases = append(frases, n)
		}
	}

	f, err := os.Open(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	defer f.Close()

	extras := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		original := strings.TrimSpace(sc.Text())
		l := normTxt(original)
		switch {
		case l == "" || strings.HasPrefix(l, "#"):
			continue
		case strings.HasPrefix(l, "="):
			palabra := strings.TrimSpace(l[1:])
			exactos[palabra] = true
			pistasPrompt = append(pistasPrompt, "- coincidencia exacta: "+strings.TrimSpace(original[1:]))
		case strings.Contains(l, " "):
			frases = append(frases, l)
			pistasPrompt = append(pistasPrompt, "- frase: "+original)
		default:
			prefijos = append(prefijos, l)
			pistasPrompt = append(pistasPrompt, "- prefijo: "+original)
		}
		extras++
	}
	return extras, sc.Err()
}

// pareceConsulta es un filtro barato que corre ANTES de llamar a Groq: deja
// pasar solo los mensajes con signo de pregunta, con palabras típicas de una
// consulta o que mencionen una clase. Todo lo demás (saludos, avisos, charla)
// se descarta sin gastar Groq.
func pareceConsulta(texto string) bool {
	if strings.ContainsAny(texto, "?¿") {
		return true
	}
	n := normTxt(texto)
	for _, f := range frases {
		if strings.Contains(n, f) {
			return true
		}
	}
	for _, tok := range strings.FieldsFunc(n, esSeparador) {
		if exactos[tok] {
			return true
		}
		for _, p := range prefijos {
			if strings.HasPrefix(tok, p) {
				return true
			}
		}
	}
	return false
}
