package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Clase es una asignatura de uno de los dos planes.
type Clase struct {
	ID     string
	Codigo string
	Grupo  string // id de la clase equivalente del plan nuevo (o el propio id si no tiene)
	Nombre string
	Plan   string // "viejo" o "nuevo"
	Activa bool   // false = el plan viejo ya cerró esta clase
}

type asignaturaJSON struct {
	ID        string `json:"id"`
	Codigo    string `json:"codigo"`
	Nombre    string `json:"nombre"`
	EquivaleA string `json:"equivale_a"` // id de la clase equivalente en el plan nuevo
	Activa    *bool  `json:"activa"`     // si no aparece, la clase está activa
}

type archivoCatalogo struct {
	Planes []struct {
		Prefijo     string           `json:"prefijo_codigo"`
		Asignaturas []asignaturaJSON `json:"asignaturas"`
	} `json:"planes_estudio"`
}

var (
	catalogo     []Clase
	porID        = map[string]Clase{}
	porGrupo     = map[string][]Clase{}
	nombreGrupo  = map[string]string{}
	gruposPrompt string
)

// CargarCatalogo lee catalogo.json. Para cerrar una clase del plan viejo basta
// con ponerle "activa": false; para unir materias de ambos planes, "equivale_a".
func CargarCatalogo(ruta string) error {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return err
	}
	var f archivoCatalogo
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("%s no es un JSON válido: %w", ruta, err)
	}

	catalogo, porID, porGrupo, nombreGrupo, gruposPrompt = nil, map[string]Clase{}, map[string][]Clase{}, map[string]string{}, ""

	existentes := map[string]bool{}
	for _, p := range f.Planes {
		for _, a := range p.Asignaturas {
			if existentes[a.ID] {
				return fmt.Errorf("id repetido en el catálogo: %s", a.ID)
			}
			existentes[a.ID] = true
		}
	}

	for _, p := range f.Planes {
		plan := "nuevo"
		if p.Prefijo == "IS" {
			plan = "viejo"
		}
		for _, a := range p.Asignaturas {
			grupo := a.ID
			if a.EquivaleA != "" {
				if !existentes[a.EquivaleA] {
					return fmt.Errorf("%s: equivale_a apunta a un id que no existe (%s)", a.ID, a.EquivaleA)
				}
				grupo = a.EquivaleA
			}
			c := Clase{
				ID: a.ID, Codigo: a.Codigo, Grupo: grupo, Nombre: a.Nombre,
				Plan: plan, Activa: a.Activa == nil || *a.Activa,
			}
			catalogo = append(catalogo, c)
			porID[c.ID] = c
			porGrupo[grupo] = append(porGrupo[grupo], c)
			if _, ok := nombreGrupo[grupo]; !ok || plan == "nuevo" {
				nombreGrupo[grupo] = a.Nombre
			}
		}
	}

	// Lista para el prompt: cada grupo con todos sus nombres, porque el
	// estudiante puede usar el nombre del plan viejo o el del nuevo.
	vistos := map[string]bool{}
	var sb strings.Builder
	for _, c := range catalogo {
		if vistos[c.Grupo] {
			continue
		}
		vistos[c.Grupo] = true
		var nombres []string
		for _, o := range porGrupo[c.Grupo] {
			if !slices.Contains(nombres, o.Nombre) {
				nombres = append(nombres, o.Nombre)
			}
		}
		sb.WriteString(c.Grupo + " = " + strings.Join(nombres, " / ") + "\n")
	}
	gruposPrompt = sb.String()
	return nil
}
