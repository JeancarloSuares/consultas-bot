package app

// sheets.go sincroniza las consultas con un Google Sheet en línea usando la API
// REST de Google Sheets v4 y una cuenta de servicio. Solo usa la biblioteca
// estándar: la firma del JWT y las llamadas HTTP se hacen aquí mismo.

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	sheetsBase     = "https://sheets.googleapis.com/v4/spreadsheets" // cambia en las pruebas
	pausaReintento = 2 * time.Second
	muSheets       sync.Mutex // evita dos sincronizaciones a la vez (y filas duplicadas)
)

// Opciones del desplegable de "Última ocurrencia" en la hoja.
var etapasValidas = []string{"Prematrícula", "Matrícula", "Adiciones y Cancelaciones", "Definitiva"}

// ---------------------------------------------------------------- configuración

func sheetsConfigurado() bool { return strings.TrimSpace(os.Getenv("GOOGLE_SHEET_ID")) != "" }

func urlSheets() string {
	id := strings.TrimSpace(os.Getenv("GOOGLE_SHEET_ID"))
	if id == "" {
		return ""
	}
	return "https://docs.google.com/spreadsheets/d/" + url.PathEscape(id) + "/edit"
}

type credGoogle struct {
	Email    string `json:"client_email"`
	Clave    string `json:"private_key"`
	TokenURI string `json:"token_uri"`
}

func cargarCredenciales() (*credGoogle, error) {
	var raw []byte
	switch {
	case strings.TrimSpace(os.Getenv("GOOGLE_CREDENTIALS_B64")) != "":
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("GOOGLE_CREDENTIALS_B64")))
		if err != nil {
			return nil, fmt.Errorf("GOOGLE_CREDENTIALS_B64 no es base64 válido: %w", err)
		}
		raw = b
	case strings.TrimSpace(os.Getenv("GOOGLE_CREDENTIALS_JSON")) != "":
		raw = []byte(os.Getenv("GOOGLE_CREDENTIALS_JSON"))
	default:
		return nil, errors.New("faltan las credenciales de Google: define GOOGLE_CREDENTIALS_B64")
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")) // BOM
	var c credGoogle
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("las credenciales de Google no son un JSON válido: %w", err)
	}
	if c.Email == "" || c.Clave == "" {
		return nil, errors.New("al JSON de Google le falta client_email o private_key: usa la clave completa que descargaste")
	}
	if c.TokenURI == "" {
		c.TokenURI = "https://oauth2.googleapis.com/token"
	}
	return &c, nil
}

func parsearClave(txt string) (*rsa.PrivateKey, error) {
	bloque, _ := pem.Decode([]byte(txt))
	if bloque == nil {
		return nil, errors.New("la private_key del JSON no tiene formato PEM")
	}
	if k, err := x509.ParsePKCS8PrivateKey(bloque.Bytes); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("la private_key del JSON no es RSA")
	}
	k, err := x509.ParsePKCS1PrivateKey(bloque.Bytes)
	if err != nil {
		return nil, fmt.Errorf("no pude leer la private_key del JSON: %w", err)
	}
	return k, nil
}

// ---------------------------------------------------------------- cliente HTTP

type clienteSheets struct {
	id    string
	cred  *credGoogle
	clave *rsa.PrivateKey
	http  *http.Client

	mu    sync.Mutex
	token string
	vence time.Time
}

func nuevoClienteSheets() (*clienteSheets, error) {
	id := strings.TrimSpace(os.Getenv("GOOGLE_SHEET_ID"))
	if id == "" {
		return nil, errors.New("falta GOOGLE_SHEET_ID")
	}
	cred, err := cargarCredenciales()
	if err != nil {
		return nil, err
	}
	clave, err := parsearClave(cred.Clave)
	if err != nil {
		return nil, err
	}
	return &clienteSheets{id: id, cred: cred, clave: clave, http: &http.Client{Timeout: 45 * time.Second}}, nil
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (c *clienteSheets) tokenAcceso() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.vence.Add(-time.Minute)) {
		return c.token, nil
	}
	ahora := time.Now()
	claims, _ := json.Marshal(map[string]any{
		"iss":   c.cred.Email,
		"scope": "https://www.googleapis.com/auth/spreadsheets",
		"aud":   c.cred.TokenURI,
		"iat":   ahora.Unix(),
		"exp":   ahora.Add(time.Hour).Unix(),
	})
	firmando := b64url([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + b64url(claims)
	h := sha256.Sum256([]byte(firmando))
	firma, err := rsa.SignPKCS1v15(rand.Reader, c.clave, crypto.SHA256, h[:])
	if err != nil {
		return "", fmt.Errorf("no pude firmar la solicitud a Google: %w", err)
	}
	resp, err := c.http.PostForm(c.cred.TokenURI, url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {firmando + "." + b64url(firma)},
	})
	if err != nil {
		return "", fmt.Errorf("no pude conectar con Google para iniciar sesión: %w", err)
	}
	defer resp.Body.Close()
	cuerpo, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var r struct {
		Token   string `json:"access_token"`
		Expira  int    `json:"expires_in"`
		Error   string `json:"error"`
		Detalle string `json:"error_description"`
	}
	_ = json.Unmarshal(cuerpo, &r)
	if resp.StatusCode/100 != 2 || r.Token == "" {
		return "", fmt.Errorf("Google rechazó la cuenta de servicio (%s %s). Revisa que GOOGLE_CREDENTIALS_B64 sea la clave JSON completa y sin cambios", r.Error, r.Detalle)
	}
	c.token = r.Token
	c.vence = ahora.Add(time.Duration(r.Expira) * time.Second)
	return c.token, nil
}

func errorSheets(codigo int, cuerpo []byte, email string) error {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(cuerpo, &e)
	msg := e.Error.Message
	if msg == "" {
		msg = strings.TrimSpace(string(cuerpo))
		if len(msg) > 200 {
			msg = msg[:200]
		}
	}
	pista := ""
	switch {
	case codigo == 400 && strings.Contains(msg, "not supported for this document"):
		pista = "Tu archivo sigue siendo un .xlsx: ábrelo en Google Sheets y usa Archivo > Guardar como hoja de cálculo de Google."
	case codigo == 401:
		pista = "Google no aceptó las credenciales."
	case codigo == 403 && (strings.Contains(msg, "has not been used") || strings.Contains(msg, "is disabled")):
		pista = "Activa la Google Sheets API en tu proyecto de Google Cloud."
	case codigo == 403:
		pista = "Comparte la hoja con " + email + " como Editor."
	case codigo == 404:
		pista = "Revisa GOOGLE_SHEET_ID y que la hoja esté compartida con " + email + "."
	}
	return fmt.Errorf("Google Sheets respondió %d: %s. %s", codigo, msg, pista)
}

// llamar hace una petición a la API. ruta empieza con "/" o ":" y va después del id.
func (c *clienteSheets) llamar(metodo, ruta string, cuerpo, salida any) error {
	var data []byte
	if cuerpo != nil {
		data, _ = json.Marshal(cuerpo)
	}
	for intento := 0; ; intento++ {
		tok, err := c.tokenAcceso()
		if err != nil {
			return err
		}
		req, err := http.NewRequest(metodo, sheetsBase+"/"+url.PathEscape(c.id)+ruta, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		if cuerpo != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("no pude conectar con Google Sheets: %w", err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if (resp.StatusCode == 429 || resp.StatusCode >= 500) && intento < 3 {
			time.Sleep(pausaReintento * time.Duration(intento+1))
			continue
		}
		if resp.StatusCode/100 != 2 {
			return errorSheets(resp.StatusCode, b, c.cred.Email)
		}
		if salida != nil {
			if err := json.Unmarshal(b, salida); err != nil {
				return fmt.Errorf("respuesta inesperada de Google Sheets: %w", err)
			}
		}
		return nil
	}
}

// ---------------------------------------------------------------- utilidades de celdas

func refHoja(h string) string { return "'" + strings.ReplaceAll(h, "'", "''") + "'" }

func letraCol(n int) string {
	s := ""
	for n > 0 {
		n--
		s = string(rune('A'+n%26)) + s
		n /= 26
	}
	return s
}

func refCelda(hoja string, fila, col int) string {
	return refHoja(hoja) + "!" + letraCol(col) + strconv.Itoa(fila)
}

func colorHex(h string) map[string]float64 {
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return map[string]float64{"red": 1, "green": 1, "blue": 1}
	}
	return map[string]float64{
		"red": float64(v>>16&0xff) / 255, "green": float64(v>>8&0xff) / 255, "blue": float64(v&0xff) / 255,
	}
}

var reConteo = regexp.MustCompile(`\s*\(\d+ estudiantes?\)\s*$`)

// baseConsulta quita el "(N estudiantes)" final para reconocer la misma consulta
// aunque cambie el número de estudiantes.
func baseConsulta(s string) string { return norm(reConteo.ReplaceAllString(s, "")) }

// respuestaNueva decide qué poner en Respuesta. Cuando vuelve a pendiente, solo
// borra lo que el propio panel había escrito: una respuesta escrita a mano se queda.
func respuestaNueva(estado, actual string) (string, bool) {
	if estado != "pendiente" {
		return respuestaEstado[estado], true
	}
	a := strings.TrimSpace(actual)
	for _, v := range respuestaEstado {
		if v != "" && a == v {
			return "", true
		}
	}
	return "", false
}

type rangoValores struct {
	Range  string  `json:"range"`
	Values [][]any `json:"values"`
}

// ---------------------------------------------------------------- operaciones

func (c *clienteSheets) hojas() (map[string]int, error) {
	var m struct {
		Sheets []struct {
			Properties struct {
				ID    int    `json:"sheetId"`
				Title string `json:"title"`
			} `json:"properties"`
		} `json:"sheets"`
	}
	if err := c.llamar("GET", "?fields=sheets.properties(sheetId,title)", nil, &m); err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, s := range m.Sheets {
		out[s.Properties.Title] = s.Properties.ID
	}
	return out, nil
}

func (c *clienteSheets) leerHoja(hoja string) ([][]string, error) {
	var v struct {
		Values [][]string `json:"values"`
	}
	if err := c.llamar("GET", "/values/"+url.PathEscape(refHoja(hoja))+"?majorDimension=ROWS", nil, &v); err != nil {
		return nil, err
	}
	return v.Values, nil
}

func (c *clienteSheets) escribirValores(datos []rangoValores) error {
	if len(datos) == 0 {
		return nil
	}
	return c.llamar("POST", "/values:batchUpdate", map[string]any{"valueInputOption": "RAW", "data": datos}, nil)
}

func (c *clienteSheets) estructura(reqs []map[string]any) error {
	if len(reqs) == 0 {
		return nil
	}
	return c.llamar("POST", ":batchUpdate", map[string]any{"requests": reqs}, nil)
}

type resultadoSheets struct{ Actualizadas, Nuevas, SinCambios int }

func filaVacia(filas [][]string, r int, t *tabla) bool {
	for _, col := range []int{t.cCodigo, t.cClase, t.cConsulta, t.cRespuesta, t.cUltima} {
		if strings.TrimSpace(celda(filas, r, col)) != "" {
			return false
		}
	}
	return true
}

func (c *clienteSheets) sincronizarHoja(hoja string, sheetID int, grupos []GrupoExport) (res resultadoSheets, err error) {
	if len(grupos) == 0 {
		return res, nil
	}
	filas, err := c.leerHoja(hoja)
	if err != nil {
		return res, err
	}
	t, err := tablaDesdeFilas(hoja, filas)
	if err != nil {
		return res, err
	}

	var escr []rangoValores
	poner := func(fila, col int, v string) {
		if col > 0 {
			escr = append(escr, rangoValores{Range: refCelda(hoja, fila, col), Values: [][]any{{v}}})
		}
	}
	type pintura struct {
		fila   int
		estado string
	}
	var pintar []pintura
	type porCrear struct {
		c      Clase
		g      GrupoExport
		modelo int // fila existente de la clase, para copiar su código y nombre tal como están en la hoja
	}
	var crear []porCrear
	usadas := map[int]bool{}
	etapa := etapaActual()

	for _, g := range grupos {
		cl, ok := porID[g.ID]
		if !ok {
			continue
		}
		filasClase := t.buscarFilas(filas, cl)
		texto := textoConsulta(g)
		base := baseConsulta(texto)
		destino := 0
		for _, r := range filasClase { // ya tiene esta consulta: se actualiza
			if !usadas[r] && baseConsulta(celda(filas, r, t.cConsulta)) == base {
				destino = r
				break
			}
		}
		if destino == 0 { // fila de la clase todavía sin consulta
			for _, r := range filasClase {
				if !usadas[r] && strings.TrimSpace(celda(filas, r, t.cConsulta)) == "" {
					destino = r
					break
				}
			}
		}
		if destino == 0 {
			modelo := 0
			if len(filasClase) > 0 {
				modelo = filasClase[0]
			}
			crear = append(crear, porCrear{cl, g, modelo})
			continue
		}
		usadas[destino] = true
		cambio := false
		if strings.TrimSpace(celda(filas, destino, t.cConsulta)) != texto {
			poner(destino, t.cConsulta, texto)
			cambio = true
		}
		actual := celda(filas, destino, t.cRespuesta)
		if v, escribir := respuestaNueva(g.Estado, actual); escribir && v != actual {
			poner(destino, t.cRespuesta, v)
			cambio = true
		}
		if strings.TrimSpace(celda(filas, destino, t.cUltima)) != etapa {
			poner(destino, t.cUltima, etapa)
			cambio = true
		}
		pintar = append(pintar, pintura{destino, g.Estado})
		if cambio {
			res.Actualizadas++
		} else {
			res.SinCambios++
		}
	}

	var validar []int // filas nuevas que necesitan el desplegable de Última ocurrencia
	if len(crear) > 0 {
		ult := t.filaEnc
		for r := t.filaEnc + 1; r <= t.ultimaDatos; r++ {
			if strings.TrimSpace(celda(filas, r, t.cClase)) != "" {
				ult = r
			}
		}
		var libres []int // filas en blanco justo después de la última clase
		for r := ult + 1; r <= t.ultimaDatos && filaVacia(filas, r, t); r++ {
			libres = append(libres, r)
		}
		if extra := len(crear) - len(libres); extra > 0 {
			var req map[string]any
			if t.hayLeyenda { // se insertan antes de la leyenda de abajo
				req = map[string]any{"insertDimension": map[string]any{
					"range":             map[string]any{"sheetId": sheetID, "dimension": "ROWS", "startIndex": t.ultimaDatos, "endIndex": t.ultimaDatos + extra},
					"inheritFromBefore": true,
				}}
			} else {
				req = map[string]any{"appendDimension": map[string]any{"sheetId": sheetID, "dimension": "ROWS", "length": extra}}
			}
			if err := c.estructura([]map[string]any{req}); err != nil {
				return res, err
			}
			for k := 0; k < extra; k++ {
				libres = append(libres, t.ultimaDatos+1+k)
			}
		}
		for i, n := range crear {
			fila := libres[i]
			codigo, nombre := n.c.Codigo, n.c.Nombre
			if n.modelo > 0 {
				if v := strings.TrimSpace(celda(filas, n.modelo, t.cCodigo)); v != "" {
					codigo = v
				}
				if v := strings.TrimSpace(celda(filas, n.modelo, t.cClase)); v != "" {
					nombre = v
				}
			}
			poner(fila, t.cCodigo, codigo)
			poner(fila, t.cClase, nombre)
			poner(fila, t.cConsulta, textoConsulta(n.g))
			if v := respuestaEstado[n.g.Estado]; v != "" {
				poner(fila, t.cRespuesta, v)
			}
			poner(fila, t.cUltima, etapa)
			pintar = append(pintar, pintura{fila, n.g.Estado})
			validar = append(validar, fila)
			res.Nuevas++
		}
	}

	if err := c.escribirValores(escr); err != nil {
		return res, err
	}

	// colores de la fila y desplegable de Última ocurrencia en las filas nuevas
	ini, fin := 0, 0
	for _, col := range []int{t.cCodigo, t.cClase, t.cConsulta, t.cRespuesta, t.cUltima} {
		if col <= 0 {
			continue
		}
		if ini == 0 || col < ini {
			ini = col
		}
		if col > fin {
			fin = col
		}
	}
	var reqs []map[string]any
	for _, p := range pintar {
		reqs = append(reqs, map[string]any{"repeatCell": map[string]any{
			"range":  map[string]any{"sheetId": sheetID, "startRowIndex": p.fila - 1, "endRowIndex": p.fila, "startColumnIndex": ini - 1, "endColumnIndex": fin},
			"cell":   map[string]any{"userEnteredFormat": map[string]any{"backgroundColor": colorHex(colorEstado[p.estado])}},
			"fields": "userEnteredFormat.backgroundColor",
		}})
	}
	if t.cUltima > 0 {
		var vals []map[string]string
		for _, e := range etapasValidas {
			vals = append(vals, map[string]string{"userEnteredValue": e})
		}
		for _, fila := range validar {
			reqs = append(reqs, map[string]any{"setDataValidation": map[string]any{
				"range": map[string]any{"sheetId": sheetID, "startRowIndex": fila - 1, "endRowIndex": fila, "startColumnIndex": t.cUltima - 1, "endColumnIndex": t.cUltima},
				"rule":  map[string]any{"condition": map[string]any{"type": "ONE_OF_LIST", "values": vals}, "showCustomUi": true, "strict": false},
			}})
		}
	}
	return res, c.estructura(reqs)
}

// filasResumen arma la hoja "Resumen (bot)": clases más pedidas por plan y horario.
func filasResumen(grupos []GrupoExport) [][]any {
	nombres := map[string]string{"pendiente": "Pendiente", "verde": "Hay posibilidad", "rojo": "No es posible"}
	var out [][]any
	for _, p := range []struct{ plan, titulo string }{{"nuevo", "Plan nuevo (ISC)"}, {"viejo", "Plan viejo (IS)"}} {
		out = append(out, []any{p.titulo}, []any{"Clase", "Horario", "Solicitudes", "Estado"})
		for _, g := range grupos {
			if g.Plan != p.plan {
				continue
			}
			nombre := g.ID
			if c, ok := porID[g.ID]; ok {
				nombre = c.Nombre
			}
			out = append(out, []any{nombre, horarioLegible(g), g.Total, nombres[g.Estado]})
		}
		out = append(out, []any{}, []any{})
	}
	return out
}

func (c *clienteSheets) escribirResumen(ids map[string]int, grupos []GrupoExport) error {
	if _, existe := ids[hojaResumen]; !existe {
		req := map[string]any{"addSheet": map[string]any{"properties": map[string]any{"title": hojaResumen}}}
		if err := c.estructura([]map[string]any{req}); err != nil {
			return err
		}
	}
	if err := c.llamar("POST", "/values/"+url.PathEscape(refHoja(hojaResumen))+":clear", map[string]any{}, nil); err != nil {
		return err
	}
	return c.escribirValores([]rangoValores{{Range: refHoja(hojaResumen) + "!A1", Values: filasResumen(grupos)}})
}

func (c *clienteSheets) sincronizar(grupos []GrupoExport) (resultadoSheets, error) {
	var total resultadoSheets
	ids, err := c.hojas()
	if err != nil {
		return total, err
	}
	for _, p := range []struct{ plan, hoja string }{{"viejo", hojaViejo}, {"nuevo", hojaNuevo}} {
		id, ok := ids[p.hoja]
		if !ok {
			return total, fmt.Errorf("la hoja de Google no tiene una pestaña llamada %q", p.hoja)
		}
		var delPlan []GrupoExport
		for _, g := range grupos {
			if g.Plan == p.plan {
				delPlan = append(delPlan, g)
			}
		}
		r, err := c.sincronizarHoja(p.hoja, id, delPlan)
		total.Actualizadas += r.Actualizadas
		total.Nuevas += r.Nuevas
		total.SinCambios += r.SinCambios
		if err != nil {
			return total, err
		}
	}
	return total, c.escribirResumen(ids, grupos)
}

// SincronizarSheets lee las consultas del panel y las vuelca en el Google Sheet.
func SincronizarSheets() (resultadoSheets, error) {
	muSheets.Lock()
	defer muSheets.Unlock()
	cl, err := nuevoClienteSheets()
	if err != nil {
		return resultadoSheets{}, err
	}
	raw, err := consultasParaExportar()
	if err != nil {
		return resultadoSheets{}, err
	}
	return cl.sincronizar(agrupar(raw))
}

func sincronizarSheetsHTTP(w http.ResponseWriter, r *http.Request) {
	res, err := SincronizarSheets()
	if err != nil {
		d := estadoHerramientas("⚠ "+err.Error(), true)
		d.Pestana = "sheets"
		render(w, "herramientas", d)
		return
	}
	msg := fmt.Sprintf("✅ Google Sheets al día: %d filas actualizadas, %d nuevas, %d sin cambios.", res.Actualizadas, res.Nuevas, res.SinCambios)
	d := estadoHerramientas(msg, false)
	d.Pestana = "sheets"
	render(w, "herramientas", d)
}

func registrarSheets(mux *http.ServeMux) {
	mux.HandleFunc("POST /sheets/sincronizar", sincronizarSheetsHTTP)
}
