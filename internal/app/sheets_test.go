package app

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// googleFalso imita lo mínimo de Google (token + Sheets v4) con hojas en memoria.
type googleFalso struct {
	t        *testing.T
	pub      *rsa.PublicKey
	email    string
	srv      *httptest.Server
	hojas    map[string][][]string
	ids      map[string]int
	colores  map[string]string // "hoja!fila" -> estado de color (rojo, verde, azul claro...)
	valids   []string
	tokens   int32
	falla429 int32
	pedidos  []string
}

func leerCuerpo(r *http.Request, v any) { _ = json.NewDecoder(r.Body).Decode(v) }

func colorNombre(m map[string]any) string {
	rj, _ := m["red"].(float64)
	vd, _ := m["green"].(float64)
	az, _ := m["blue"].(float64)
	return strconv.Itoa(int(rj*255+0.5)) + "," + strconv.Itoa(int(vd*255+0.5)) + "," + strconv.Itoa(int(az*255+0.5))
}

func nuevoGoogleFalso(t *testing.T) *googleFalso {
	t.Helper()
	clave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	g := &googleFalso{t: t, pub: &clave.PublicKey, email: "bot@proyecto.iam.gserviceaccount.com",
		hojas: map[string][][]string{}, ids: map[string]int{}, colores: map[string]string{}}
	g.srv = httptest.NewServer(http.HandlerFunc(g.atender))
	t.Cleanup(g.srv.Close)

	sheetsBase = g.srv.URL + "/v4/spreadsheets"
	pausaReintento = time.Millisecond
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(clave)
	pemTxt := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}))
	cred, _ := json.Marshal(map[string]string{"client_email": g.email, "private_key": pemTxt, "token_uri": g.srv.URL + "/token"})
	t.Setenv("GOOGLE_SHEET_ID", "hoja123")
	t.Setenv("GOOGLE_CREDENTIALS_B64", base64.StdEncoding.EncodeToString(cred))
	t.Setenv("GOOGLE_CREDENTIALS_JSON", "")
	t.Setenv("ETAPA_ACTUAL", "Prematrícula")
	return g
}

func (g *googleFalso) atender(w http.ResponseWriter, r *http.Request) {
	g.pedidos = append(g.pedidos, r.Method+" "+r.URL.Path)
	if r.URL.Path == "/token" {
		_ = r.ParseForm()
		partes := strings.Split(r.Form.Get("assertion"), ".")
		if len(partes) != 3 {
			http.Error(w, `{"error":"invalid_grant","error_description":"mal formado"}`, 400)
			return
		}
		firma, _ := base64.RawURLEncoding.DecodeString(partes[2])
		h := sha256.Sum256([]byte(partes[0] + "." + partes[1]))
		if rsa.VerifyPKCS1v15(g.pub, crypto.SHA256, h[:], firma) != nil {
			http.Error(w, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`, 400)
			return
		}
		var cl map[string]any
		b, _ := base64.RawURLEncoding.DecodeString(partes[1])
		_ = json.Unmarshal(b, &cl)
		if cl["iss"] != g.email || !strings.Contains(cl["scope"].(string), "spreadsheets") || cl["aud"] != g.srv.URL+"/token" {
			http.Error(w, `{"error":"invalid_grant","error_description":"claims incorrectos"}`, 400)
			return
		}
		atomic.AddInt32(&g.tokens, 1)
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok" {
		http.Error(w, `{"error":{"message":"sin token"}}`, 401)
		return
	}
	if atomic.LoadInt32(&g.falla429) > 0 {
		atomic.AddInt32(&g.falla429, -1)
		http.Error(w, `{"error":{"message":"cuota"}}`, 429)
		return
	}
	ruta := strings.TrimPrefix(r.URL.Path, "/v4/spreadsheets/hoja123")
	switch {
	case ruta == "" && r.Method == "GET":
		var hs []map[string]any
		for n, id := range g.ids {
			hs = append(hs, map[string]any{"properties": map[string]any{"sheetId": id, "title": n}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sheets": hs})
	case strings.HasPrefix(ruta, "/values/") && strings.HasSuffix(ruta, ":clear"):
		nombre := strings.Trim(strings.TrimSuffix(strings.TrimPrefix(ruta, "/values/"), ":clear"), "'")
		g.hojas[nombre] = nil
		_, _ = w.Write([]byte(`{}`))
	case strings.HasPrefix(ruta, "/values/") && r.Method == "GET":
		nombre := strings.Trim(strings.TrimPrefix(ruta, "/values/"), "'")
		_ = json.NewEncoder(w).Encode(map[string]any{"values": g.hojas[nombre]})
	case ruta == "/values:batchUpdate":
		var cuerpo struct {
			Opcion string `json:"valueInputOption"`
			Data   []struct {
				Range  string  `json:"range"`
				Values [][]any `json:"values"`
			} `json:"data"`
		}
		leerCuerpo(r, &cuerpo)
		if cuerpo.Opcion != "RAW" {
			g.t.Errorf("valueInputOption = %q, debía ser RAW (evita fórmulas)", cuerpo.Opcion)
		}
		for _, d := range cuerpo.Data {
			i := strings.LastIndex(d.Range, "!")
			hoja, cel := strings.Trim(d.Range[:i], "'"), d.Range[i+1:]
			col := int(cel[0] - 'A' + 1)
			fila, _ := strconv.Atoi(cel[1:])
			for k, f := range d.Values {
				for j, v := range f {
					g.poner(hoja, fila+k, col+j, fmt.Sprint(v))
				}
			}
		}
		_, _ = w.Write([]byte(`{}`))
	case ruta == ":batchUpdate":
		var cuerpo struct {
			Requests []map[string]map[string]any `json:"requests"`
		}
		leerCuerpo(r, &cuerpo)
		for _, rq := range cuerpo.Requests {
			g.aplicar(rq)
		}
		_, _ = w.Write([]byte(`{}`))
	default:
		g.t.Errorf("ruta inesperada: %s %s", r.Method, r.URL.Path)
		http.NotFound(w, r)
	}
}

func (g *googleFalso) poner(hoja string, fila, col int, v string) {
	for len(g.hojas[hoja]) < fila {
		g.hojas[hoja] = append(g.hojas[hoja], nil)
	}
	f := g.hojas[hoja][fila-1]
	for len(f) < col {
		f = append(f, "")
	}
	f[col-1] = v
	g.hojas[hoja][fila-1] = f
}

func (g *googleFalso) nombreHoja(id int) string {
	for n, i := range g.ids {
		if i == id {
			return n
		}
	}
	return ""
}

func (g *googleFalso) aplicar(rq map[string]map[string]any) {
	for tipo, c := range rq {
		switch tipo {
		case "insertDimension":
			rg := c["range"].(map[string]any)
			hoja := g.nombreHoja(int(rg["sheetId"].(float64)))
			ini, fin := int(rg["startIndex"].(float64)), int(rg["endIndex"].(float64))
			filas := g.hojas[hoja]
			for len(filas) < ini {
				filas = append(filas, nil)
			}
			nuevas := append([][]string{}, filas[:ini]...)
			for k := ini; k < fin; k++ {
				nuevas = append(nuevas, nil)
			}
			g.hojas[hoja] = append(nuevas, filas[ini:]...)
		case "repeatCell":
			rg := c["range"].(map[string]any)
			hoja := g.nombreHoja(int(rg["sheetId"].(float64)))
			fila := int(rg["startRowIndex"].(float64)) + 1
			bg := c["cell"].(map[string]any)["userEnteredFormat"].(map[string]any)["backgroundColor"].(map[string]any)
			g.colores[hoja+"!"+strconv.Itoa(fila)] = colorNombre(bg)
		case "setDataValidation":
			rg := c["range"].(map[string]any)
			g.valids = append(g.valids, g.nombreHoja(int(rg["sheetId"].(float64)))+"!"+strconv.Itoa(int(rg["startRowIndex"].(float64))+1))
		case "addSheet":
			p := c["properties"].(map[string]any)
			g.ids[p["title"].(string)] = len(g.ids) + 100
		case "appendDimension":
			// la hoja de prueba no tiene límite de filas
		default:
			g.t.Errorf("solicitud no esperada: %s", tipo)
		}
	}
}

// hojaBase arma una hoja como la plantilla: encabezado, clases, filas en blanco y leyenda.
func hojaBase(clases [][2]string, enBlanco int) [][]string {
	h := [][]string{{"Código", "Clase", "Sección (En caso de ser existente)", "Consulta", "Respuesta", "Última ocurrencia"}}
	for _, c := range clases {
		h = append(h, []string{c[0], c[1]})
	}
	for i := 0; i < enBlanco; i++ {
		h = append(h, nil)
	}
	return append(h, []string{"Consulta", "Respuesta", "Última ocurrencia"})
}

const (
	azul  = "189,215,238" // BDD7EE
	verde = "198,239,206" // C6EFCE
	rojo  = "255,199,206" // FFC7CE
)

func TestSheetsSincronizaYEsIdempotente(t *testing.T) {
	cargar(t)
	g := nuevoGoogleFalso(t)
	g.ids = map[string]int{hojaViejo: 1, hojaNuevo: 2}
	g.hojas[hojaViejo] = hojaBase([][2]string{{"IS-511", "Redes de Datos I"}}, 3)
	g.hojas[hojaNuevo] = hojaBase([][2]string{
		{"ISC-102", "Programación Estructurada"}, {"ISC-331", "Redes de Datos I"}, {"AGE-102", "Administración"},
	}, 2)
	atomic.StoreInt32(&g.falla429, 1) // el primer intento recibe 429 y debe reintentar

	redes := GrupoExport{ID: "ISC_331", Plan: "nuevo", Franja: "tarde", Tipo: "apertura_seccion", Estado: "verde", Total: 2}
	prog := GrupoExport{ID: "ISC_102", Plan: "nuevo", Franja: "noche", Tipo: "apertura_seccion", Estado: "pendiente", Total: 1}
	grupos := []GrupoExport{redes, prog}

	cl, err := nuevoClienteSheets()
	if err != nil {
		t.Fatal(err)
	}
	res, err := cl.sincronizar(grupos)
	if err != nil {
		t.Fatal(err)
	}
	if res.Actualizadas != 2 || res.Nuevas != 0 {
		t.Errorf("primera vez: %+v, esperaba 2 actualizadas y 0 nuevas", res)
	}
	h := g.hojas[hojaNuevo]
	// fila 3 = Redes de Datos I (ISC-331)
	if h[2][3] != textoConsulta(redes) || h[2][4] != "Hay posibilidad de apertura" || h[2][5] != "Prematrícula" {
		t.Errorf("fila de Redes mal escrita: %q", h[2])
	}
	if g.colores[hojaNuevo+"!3"] != verde || g.colores[hojaNuevo+"!2"] != azul {
		t.Errorf("colores: %v", g.colores)
	}
	if h[1][4] != "" {
		t.Errorf("pendiente no debe escribir respuesta: %q", h[1][4])
	}
	if _, ok := g.hojas[hojaResumen]; !ok && g.ids[hojaResumen] == 0 {
		t.Error("no creó la hoja de resumen")
	}
	if len(g.hojas[hojaResumen]) == 0 || g.hojas[hojaResumen][0][0] != "Plan nuevo (ISC)" {
		t.Errorf("resumen mal: %v", g.hojas[hojaResumen])
	}

	// segunda vez, con más estudiantes y cambio de estado: actualiza la misma fila, sin duplicar
	redes.Total, redes.Estado = 3, "rojo"
	res, err = cl.sincronizar([]GrupoExport{redes, prog})
	if err != nil {
		t.Fatal(err)
	}
	h = g.hojas[hojaNuevo]
	if res.Nuevas != 0 || res.Actualizadas != 1 || res.SinCambios != 1 {
		t.Errorf("segunda vez: %+v", res)
	}
	if !strings.Contains(h[2][3], "(3 estudiantes)") || h[2][4] != "Negativo, no hay posibilidad" || g.colores[hojaNuevo+"!3"] != rojo {
		t.Errorf("no actualizó la fila: %q color=%s", h[2], g.colores[hojaNuevo+"!3"])
	}
	// una tercera sincronización sin cambios no cambia nada
	res, _ = cl.sincronizar([]GrupoExport{redes, prog})
	if res.Actualizadas != 0 || res.Nuevas != 0 || res.SinCambios != 2 {
		t.Errorf("tercera vez: %+v", res)
	}
	if atomic.LoadInt32(&g.tokens) != 1 {
		t.Errorf("pidió %d tokens, debía reutilizar uno", g.tokens)
	}
}

func TestSheetsFilasNuevasYRespuestasManuales(t *testing.T) {
	cargar(t)
	g := nuevoGoogleFalso(t)
	g.ids = map[string]int{hojaViejo: 1, hojaNuevo: 2}
	g.hojas[hojaViejo] = hojaBase([][2]string{{"IS-511", "Redes de Datos I"}}, 0)
	g.hojas[hojaNuevo] = hojaBase([][2]string{{"ISC-331", "Redes de Datos I"}, {"ISC-102", "Programación Estructurada"}}, 1)
	// la fila de Redes ya tiene una consulta vieja escrita a mano con su respuesta
	g.hojas[hojaNuevo][1] = []string{"ISC-331", "Redes de Datos I", "", "¿Otra consulta de antes?", "Respuesta escrita a mano", "Matrícula"}
	g.hojas[hojaNuevo][2] = []string{"ISC-102", "Programación Estructurada", "", "¿Qué posibilidad hay de abrir una sección en la jornada de la noche?", "Hay posibilidad de apertura", "Prematrícula"}

	a := GrupoExport{ID: "ISC_331", Plan: "nuevo", Franja: "tarde", Tipo: "apertura_seccion", Estado: "verde", Total: 1}
	b := GrupoExport{ID: "ISC_331", Plan: "nuevo", Franja: "noche", Tipo: "apertura_seccion", Estado: "pendiente", Total: 1}
	c := GrupoExport{ID: "ISC_331", Plan: "nuevo", Franja: "sabado", Tipo: "apertura_seccion", Estado: "rojo", Total: 1}
	prog := GrupoExport{ID: "ISC_102", Plan: "nuevo", Franja: "noche", Tipo: "apertura_seccion", Estado: "pendiente", Total: 1}

	cl, _ := nuevoClienteSheets()
	res, err := cl.sincronizar([]GrupoExport{a, b, c, prog})
	if err != nil {
		t.Fatal(err)
	}
	h := g.hojas[hojaNuevo]
	if h[1][3] != "¿Otra consulta de antes?" || h[1][4] != "Respuesta escrita a mano" {
		t.Errorf("pisó una fila escrita a mano: %q", h[1])
	}
	if res.Nuevas != 3 {
		t.Errorf("esperaba 3 filas nuevas, hubo %d", res.Nuevas)
	}
	// vuelve a pendiente: la respuesta que puso el bot se borra
	if h[2][4] != "" {
		t.Errorf("la respuesta del bot debía borrarse al volver a pendiente: %q", h[2][4])
	}
	// 1 fila en blanco + 2 insertadas antes de la leyenda; la leyenda sigue al final
	if len(h) != 1+2+3+1 || h[len(h)-1][0] != "Consulta" {
		t.Errorf("la leyenda debía quedar al final (%d filas): %v", len(h), h[len(h)-1])
	}
	for i := 3; i <= 5; i++ {
		if h[i][0] != "ISC-331" || h[i][1] != "Redes de Datos I" {
			t.Errorf("fila nueva %d sin código/clase: %q", i+1, h[i])
		}
	}
	if len(g.valids) != 3 {
		t.Errorf("las 3 filas nuevas necesitan el desplegable: %v", g.valids)
	}
}

func TestSheetsErroresClaros(t *testing.T) {
	cargar(t)
	g := nuevoGoogleFalso(t)
	g.ids = map[string]int{hojaViejo: 1} // falta la pestaña del plan nuevo
	g.hojas[hojaViejo] = hojaBase(nil, 0)
	cl, _ := nuevoClienteSheets()
	if _, err := cl.sincronizar(nil); err == nil || !strings.Contains(err.Error(), hojaNuevo) {
		t.Errorf("debía avisar que falta la pestaña %q: %v", hojaNuevo, err)
	}

	if err := errorSheets(403, []byte(`{"error":{"message":"The caller does not have permission"}}`), "bot@x"); !strings.Contains(err.Error(), "Comparte la hoja con bot@x") {
		t.Error(err)
	}
	if err := errorSheets(400, []byte(`{"error":{"message":"This operation is not supported for this document"}}`), "bot@x"); !strings.Contains(err.Error(), "Guardar como hoja de cálculo de Google") {
		t.Error(err)
	}
	t.Setenv("GOOGLE_CREDENTIALS_B64", "esto-no-es-base64!!")
	if _, err := nuevoClienteSheets(); err == nil || !strings.Contains(err.Error(), "base64") {
		t.Errorf("credenciales inválidas deben explicarse: %v", err)
	}
}

func TestSheetsBotonEnElPanel(t *testing.T) {
	t.Setenv("GOOGLE_SHEET_ID", "")
	var sb strings.Builder
	if err := tpl.ExecuteTemplate(&sb, "herramientas", estadoHerramientas("", false)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sb.String(), "/sheets/sincronizar") {
		t.Error("sin GOOGLE_SHEET_ID no debe mostrarse el botón")
	}
	t.Setenv("GOOGLE_SHEET_ID", "abc123")
	sb.Reset()
	if err := tpl.ExecuteTemplate(&sb, "herramientas", estadoHerramientas("", false)); err != nil {
		t.Fatal(err)
	}
	for _, trozo := range []string{`hx-post="/sheets/sincronizar"`, "https://docs.google.com/spreadsheets/d/abc123/edit", "Abrir en Google Sheets"} {
		if !strings.Contains(sb.String(), trozo) {
			t.Errorf("falta %q", trozo)
		}
	}
}
