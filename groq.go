package main

// Cliente de Groq y construcción del prompt para clasificar las consultas recibidas.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Consulta es lo que Groq extrae de un mensaje.
type Consulta struct {
	EsConsulta   bool     `json:"es_consulta"`
	Grupos       []string `json:"grupos"`
	PlanDicho    string   `json:"plan"`
	Franja       string   `json:"franja"`
	Hora         string   `json:"hora"`
	TipoConsulta string   `json:"tipo_consulta"`
}

// Resuelta es una consulta ya cruzada con el catálogo (una por materia).
type Resuelta struct {
	ID, Grupo, Clase, Plan, Franja, Hora, Tipo string
}

var (
	clienteHTTP = &http.Client{Timeout: 40 * time.Second}
	reHora      = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)
)

func promptSistema() string {
	return `Clasificas mensajes de un grupo de estudiantes de Ingeniería en Sistemas. Materias (formato: grupo = nombres posibles):
` + gruposPrompt + `
Devuelve SOLO un JSON con estos campos:
- "es_consulta": true solo si el mensaje pregunta por la apertura de una sección nueva, o por un cambio de sección u horario de una materia. Saludos, avisos, memes, dudas de tareas o charla = false.
- "grupos": lista con los grupos (el texto antes del "=") de las materias mencionadas. Los estudiantes casi nunca dan el código: identifica la materia por su nombre aunque esté mal escrito o abreviado ("progra estructurada", "redes 1", "SO 2"). Usa [] si ninguna coincide.
- "plan": "nuevo" o "viejo" SOLO si el estudiante lo dice con claridad; si no, "desconocido".
- "franja": "manana", "tarde", "noche", "sabado", "virtual" o "desconocido".
- "hora": HH:MM en 24 horas solo si el estudiante menciona una hora concreta (ejemplo: "1 de la tarde" = "13:00"); si no, "".
- "tipo_consulta": "apertura_seccion", "cambio_horario" u "otro".
Si no es consulta, deja "grupos": [] y el resto con valores vacíos o "desconocido".`
}

// ExtraerConsulta manda el mensaje a Groq y devuelve el JSON ya validado.
func ExtraerConsulta(mensaje string) (*Consulta, error) {
	key := os.Getenv("GROQ_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("falta GROQ_API_KEY")
	}
	modelo := os.Getenv("GROQ_MODEL")
	if modelo == "" {
		modelo = "llama-3.3-70b-versatile"
	}
	cuerpo, err := json.Marshal(map[string]any{
		"model":           modelo,
		"temperature":     0,
		"response_format": map[string]string{"type": "json_object"},
		"messages": []map[string]string{
			{"role": "system", "content": promptSistema()},
			{"role": "user", "content": mensaje},
		},
	})
	if err != nil {
		return nil, err
	}

	var ultimo error
	for intento := 0; intento < 4; intento++ {
		req, err := http.NewRequest("POST", "https://api.groq.com/openai/v1/chat/completions", bytes.NewReader(cuerpo))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")

		resp, err := clienteHTTP.Do(req)
		if err != nil {
			ultimo = err
			time.Sleep(2 * time.Second)
			continue
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode == http.StatusTooManyRequests {
			espera := 5 * time.Second
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
				espera = time.Duration(s) * time.Second
			}
			ultimo = fmt.Errorf("groq 429: límite de uso, reintentando")
			time.Sleep(espera)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("groq %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
		}

		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		if len(out.Choices) == 0 {
			return nil, fmt.Errorf("groq respondió sin contenido")
		}
		return parsearConsulta(out.Choices[0].Message.Content)
	}
	return nil, ultimo
}

func parsearConsulta(contenido string) (*Consulta, error) {
	var c Consulta
	if err := json.Unmarshal([]byte(contenido), &c); err != nil {
		return nil, fmt.Errorf("JSON inválido de Groq: %w", err)
	}
	normalizar(&c)
	return &c, nil
}

// normalizar corrige lo que el modelo pueda devolver fuera de formato.
func normalizar(c *Consulta) {
	c.PlanDicho = strings.ToLower(strings.TrimSpace(c.PlanDicho))
	if c.PlanDicho != "nuevo" && c.PlanDicho != "viejo" {
		c.PlanDicho = "desconocido"
	}

	c.Franja = quitarTildes.Replace(strings.ToLower(strings.TrimSpace(c.Franja)))
	switch c.Franja {
	case "manana", "tarde", "noche", "sabado", "virtual":
	default:
		c.Franja = "desconocido"
	}

	c.Hora = strings.TrimSpace(c.Hora)
	if m := reHora.FindStringSubmatch(c.Hora); m != nil {
		h, _ := strconv.Atoi(m[1])
		c.Hora = fmt.Sprintf("%02d:%s", h, m[2])
		if c.Franja == "desconocido" {
			switch {
			case h < 12:
				c.Franja = "manana"
			case h < 18:
				c.Franja = "tarde"
			default:
				c.Franja = "noche"
			}
		}
	} else {
		c.Hora = ""
	}

	switch c.TipoConsulta {
	case "apertura_seccion", "cambio_horario", "otro":
	default:
		c.TipoConsulta = "apertura_seccion"
	}

	vistos := map[string]bool{}
	var grupos []string
	for _, g := range c.Grupos {
		g = strings.TrimSpace(g)
		if g != "" && !vistos[g] {
			vistos[g] = true
			grupos = append(grupos, g)
		}
	}
	c.Grupos = grupos
}

// activas deja solo las clases que todavía se dan. Si todas están cerradas
// devuelve todas, para que la consulta se registre igual.
func activas(opts []Clase) []Clase {
	var out []Clase
	for _, o := range opts {
		if o.Activa {
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		return opts
	}
	return out
}

// Resolver cruza lo que dijo Groq con el catálogo y decide el plan:
// si la materia solo se da en un plan, ese es; si se da en ambos y el
// estudiante no lo dijo, queda "por_confirmar" para asignarlo en el panel.
func Resolver(c *Consulta) []Resuelta {
	var out []Resuelta
	for _, g := range c.Grupos {
		opts := activas(porGrupo[g])
		if len(opts) == 0 {
			continue
		}
		r := Resuelta{
			Grupo: g, Clase: nombreGrupo[g], Plan: "por_confirmar",
			Franja: c.Franja, Hora: c.Hora, Tipo: c.TipoConsulta,
		}
		for _, o := range opts {
			if len(opts) == 1 || o.Plan == c.PlanDicho {
				r.ID, r.Clase, r.Plan = o.ID, o.Nombre, o.Plan
				break
			}
		}
		out = append(out, r)
		if len(out) >= 9 { // el message_id se guarda como id*10+i
			break
		}
	}
	return out
}
