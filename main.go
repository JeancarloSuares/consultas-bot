// Arranca la aplicación: inicializa la base de datos, carga el catálogo,
// configura el bot de Telegram y levanta el panel web.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Uso:
//
//	go run .                       corre el bot de Telegram y el panel
//	go run . probar "mensaje"      prueba Groq con un mensaje (sin Telegram ni base de datos)
//	go run . importar result.json  procesa el historial exportado desde Telegram Desktop
func main() {
	_ = godotenv.Load()

	ruta := os.Getenv("CATALOGO")
	if ruta == "" {
		ruta = "catalogo.json"
	}
	if err := CargarCatalogo(ruta); err != nil {
		log.Fatal("catálogo: ", err)
	}

	args := os.Args[1:]
	if len(args) >= 2 && args[0] == "probar" {
		probar(strings.Join(args[1:], " "))
		return
	}

	if err := initDB(); err != nil {
		log.Fatal("base de datos: ", err)
	}
	if len(args) == 2 && args[0] == "importar" {
		if err := importar(args[1]); err != nil {
			log.Fatal("importar: ", err)
		}
		return
	}

	go iniciarWeb()
	iniciarTelegram()
}

func probar(texto string) {
	c, err := ExtraerConsulta(texto)
	if err != nil {
		log.Fatal("groq: ", err)
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	fmt.Println("Groq devolvió:")
	fmt.Println(string(b))
	fmt.Println()
	if !c.EsConsulta {
		fmt.Println("Resultado: no es una consulta, se ignora")
		return
	}
	res := Resolver(c)
	if len(res) == 0 {
		fmt.Println("Resultado: consulta sin materia identificada")
		return
	}
	fmt.Println("Resultado:")
	for _, r := range res {
		fmt.Printf("  %s | plan=%s | franja=%s | hora=%s | tipo=%s\n", r.Clase, r.Plan, r.Franja, r.Hora, r.Tipo)
	}
}

// importar procesa el JSON que genera Telegram Desktop en
// "Exportar historial del chat" (formato JSON).
func importar(ruta string) error {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return err
	}
	var exp struct {
		Messages []struct {
			ID   int             `json:"id"`
			Type string          `json:"type"`
			From string          `json:"from"`
			Text json.RawMessage `json:"text"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(b, &exp); err != nil {
		return err
	}

	guardadas := 0
	for i, m := range exp.Messages {
		if m.Type != "message" || yaProcesado(m.ID) {
			continue
		}
		texto := textoExport(m.Text)
		if len([]rune(strings.TrimSpace(texto))) < 12 {
			continue
		}
		n := procesarMensaje(m.ID, m.From, texto)
		guardadas += n
		log.Printf("[%d/%d] %d consulta(s) guardada(s)", i+1, len(exp.Messages), n)
		time.Sleep(2500 * time.Millisecond) // para no pasarse del límite gratuito de Groq
	}
	log.Printf("listo: %d consultas guardadas", guardadas)
	return nil
}

// textoExport junta el texto de un mensaje exportado, que puede venir como
// un string o como una lista de trozos (texto, enlaces, menciones...).
func textoExport(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var partes []json.RawMessage
	if json.Unmarshal(raw, &partes) != nil {
		return ""
	}
	var sb strings.Builder
	for _, p := range partes {
		var t string
		if json.Unmarshal(p, &t) == nil {
			sb.WriteString(t)
			continue
		}
		var o struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(p, &o) == nil {
			sb.WriteString(o.Text)
		}
	}
	return sb.String()
}
