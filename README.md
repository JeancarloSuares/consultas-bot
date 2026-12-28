# Consultas Bot

Sistema para el comité de consultas de la asociación de estudiantes. Lee los mensajes del grupo de Telegram, detecta las consultas sobre apertura de secciones, identifica la materia y el plan (nuevo o viejo) con Groq, las organiza en un panel web (pendiente / posible / no posible) y genera el Excel de matrícula con las más solicitadas por horario.

**Stack:** Go · Groq API · Telegram Bot API · SQLite · HTMX + Tailwind · excelize

## Cómo funciona

1. El bot lee los mensajes del grupo y le pasa cada uno a Groq.
2. Groq devuelve un JSON: si es consulta, qué materia, y el horario si lo dieron.
3. Go cruza la materia con `config/catalogo.json` y decide el plan:
   - si la clase del plan viejo ya cerró, la consulta va al plan nuevo;
   - si la materia sigue abierta en los dos planes y el estudiante no dijo cuál, queda **por confirmar** y se elige con un botón en el panel.
4. En el panel marcás cada consulta: 🟦 pendiente, 🟩 hay posibilidad, 🟥 no es posible.
5. **Exportar a Excel** copia tu plantilla, llena las hojas `Consultas IS` / `Consultas ISC` y agrega la hoja `Resumen (bot)` con las clases más pedidas por plan y horario.

## Puesta en marcha

```bash
go mod tidy
cp .env.example .env        # y llenar GROQ_API_KEY, TELEGRAM_TOKEN, etc.
cp "Consultas - Matrícula.xlsx" data/plantilla.xlsx
go run ./cmd/consultas-bot
```

Panel: http://localhost:8080

### Telegram

1. Crear el bot con @BotFather y agregarlo al grupo.
2. En BotFather: `/setprivacy` → **Disable** (si no, el bot solo ve comandos).
3. Dejar `GRUPO_ID` vacío y correr el bot: escribe en la consola el id del grupo. Copiarlo al `.env`.

### Probar Groq sin Telegram

```bash
go run ./cmd/consultas-bot probar "hay posibilidades de apertura de una nueva sección de programación estructurada?"
```

### Importar el historial del grupo

El bot solo ve los mensajes desde que entra. Para el historial: Telegram Desktop → ⋮ → *Exportar historial del chat* → formato **JSON**.

```bash
go run ./cmd/consultas-bot importar result.json
```

## Fechas de captura, días y estadísticas

- **Barra de fechas (arriba del panel):** el bot solo analiza mensajes cuya fecha cae dentro del rango. Fuera del rango los ignora sin llamar a Groq. Sin fechas guardadas analiza todo. Aplica también a `importar`, según la fecha de cada mensaje.
- **Botones de días:** cada día con consultas tiene su botón (con el total); sirven para ver solo las de ese día.
- **Estadísticas:** barras con las clases más solicitadas, cuántas consultas tuvo cada una y su horario más pedido. Cambian según el plan y el rango de fechas elegidos en los filtros.
- **Filtro previo a Groq:** antes de llamar a Groq se descartan los mensajes que no parecen consultas (sin signo de pregunta, sin palabras típicas ni nombre de clase). Para agregar palabras, editá `config/palabras.txt` y reiniciá el bot.

## Herramientas del panel

- **Subir plantilla:** carga tu Excel de matrícula desde el navegador. Solo lo reemplaza si es un `.xlsx` con las hojas `Consultas IS` y `Consultas ISC`; la plantilla anterior queda como `plantilla.xlsx.bak`.
- **Descargar respaldo (.db):** baja una copia consistente de la base de datos SQLite.

## Google Sheets en línea (opcional)

En vez de generar un Excel cada vez, el panel puede escribir en un **Google Sheet** que siempre es el mismo. Si no defines `GOOGLE_SHEET_ID`, esta parte no aparece y todo sigue como antes.

**Qué hace el botón *Sincronizar con Google Sheets*:** llena Consulta, Respuesta y Última ocurrencia, y pinta la fila de azul, verde o rojo. Si la consulta ya está en la hoja la actualiza; si es nueva, agrega una fila antes de la leyenda de abajo. No pisa lo escrito a mano: solo borra una respuesta cuando la había puesto el propio panel y la consulta vuelve a pendiente. También mantiene la pestaña `Resumen (bot)`. **Abrir en Google Sheets** lleva a la hoja.

**Configuración (una sola vez):**
1. Sube la plantilla a Google Drive y conviértela con *Archivo > Guardar como hoja de cálculo de Google* (la API no escribe en un `.xlsx`). Deja las pestañas `Consultas IS` y `Consultas ISC` con esos nombres.
2. En Google Cloud: crea un proyecto, activa **Google Sheets API**, crea una **cuenta de servicio** (sin roles) y descarga su clave **JSON**. La API de Sheets no tiene costo.
3. Comparte la hoja con el `client_email` del JSON, como **Editor**.
4. Convierte el JSON a una línea y guárdalo como variable (en PowerShell):
   `[Convert]::ToBase64String([IO.File]::ReadAllBytes("C:\ruta\clave.json"))`
5. Define las variables en Railway (o en tu `.env`):
   - `GOOGLE_SHEET_ID`: lo que va entre `/d/` y `/edit` en la URL de la hoja.
   - `GOOGLE_CREDENTIALS_B64`: el texto del paso 4.

**Cuidado:** el JSON da acceso de edición a la hoja. No lo subas al repositorio. Si se filtra, bórralo en Google Cloud (*Cuentas de servicio > Claves*) y crea otro. `ETAPA_ACTUAL` debe ser una opción del desplegable (`Prematrícula`, `Matrícula`, `Adiciones y Cancelaciones` o `Definitiva`).

## Mantener el catálogo (`config/catalogo.json`)

- **Cerrar una clase del plan viejo:** agregarle `"activa": false`.
- **Unir una materia entre planes:** en la clase del plan viejo, `"equivale_a": "ID_DE_LA_CLASE_NUEVA"`.

No hace falta tocar el código. Las equivalencias vienen de la tabla oficial de la UNAH (plan 2003 → nuevo plan).

## Estructura del proyecto

- `cmd/consultas-bot`: ejecutable y entrada de la aplicación.
- `internal/app`: lógica del bot, panel, base de datos, exportación y pruebas del paquete.
- `internal/app/templates`: plantilla HTML incluida en el binario.
- `config`: catálogo y palabras que filtran o describen consultas.
- `data`: base de datos, plantilla Excel local y exportaciones.
- `Dockerfile`: imagen para Railway.
- `render.yaml`: configuración alternativa para Render.

## Archivos

| Archivo | Qué hace |
|---|---|
| `cmd/consultas-bot/main.go`, `internal/app/app.go` | arranca todo; comandos `probar` e `importar` |
| `internal/app/telegram.go` | escucha el grupo y guarda las consultas |
| `internal/app/groq.go` | cliente de Groq, prompt y reglas de plan |
| `internal/app/catalogo.go` / `config/catalogo.json` | clases de ambos planes, equivalencias y clases cerradas |
| `internal/app/filtro.go` / `config/palabras.txt` | filtro previo a Groq y palabras que lo activan |
| `internal/app/tiempo.go` | fechas (hora de Honduras) y rango de captura |
| `internal/app/db.go` | SQLite |
| `internal/app/web.go` / `internal/app/templates/panel.html` | panel (HTMX + Tailwind) |
| `internal/app/excel.go` | exportación al Excel |
| `internal/app/herramientas.go` / `internal/app/templates/herramientas.html` | subir plantilla y descargar respaldo |

## Privacidad

Los mensajes del grupo son de estudiantes. `.gitignore` deja fuera `.env`, la base de datos y el Excel de trabajo: no los subas al repo. Si publicás el panel en internet, poné `PANEL_USER` y `PANEL_PASS`.

## Despliegue en Railway

El `Dockerfile` de la raíz compila `./cmd/consultas-bot` y Railway lo detecta solo. La base SQLite, la plantilla de Excel y las exportaciones se guardan en un volumen montado en `/data`: el `Dockerfile` ya apunta `DB_PATH`, `EXCEL_PLANTILLA` y `EXCEL_EXPORT_DIR` a esa carpeta.

1. En railway.com elegí *New Project* → *Deploy from GitHub repo* → `consultas-bot`.
2. Agregale un **volumen** al servicio con ruta de montaje `/data`.
3. En *Variables* cargá `GROQ_API_KEY`, `TELEGRAM_TOKEN`, `GRUPO_ID`, `PANEL_USER` y `PANEL_PASS`. Opcionales: `GROQ_MODEL`, `RESPONDER` y `ETAPA_ACTUAL` (ver `.env.example`). Para Google Sheets: `GOOGLE_SHEET_ID` y `GOOGLE_CREDENTIALS_B64` (ver *Google Sheets en línea*). No definas `PORT`: Railway lo asigna.
4. En *Settings* → *Networking* generá el dominio público. Ya viene con HTTPS.
5. Abrí el dominio, entrá con `PANEL_USER` y `PANEL_PASS`, subí tu Excel con **Subir plantilla** y definí las fechas de captura.
6. En los *Logs* tiene que aparecer `bot conectado como @...`.

Cosas a tener en cuenta:

- Sin `PANEL_USER` y `PANEL_PASS` el panel solo escucha dentro del contenedor y Railway no puede llegar a él.
- Telegram solo deja que un programa a la vez lea los mensajes de un bot: apagá el que corra en tu computadora antes de prender el de Railway.
- El contenedor corre como root a propósito: Railway monta los volúmenes como root y un usuario sin privilegios no podría escribir en `/data`.
- El volumen es una sola copia de los datos. Bajá un respaldo con **Descargar respaldo (.db)** de vez en cuando.
- En el plan Free, al terminar el trial de 30 días hay que pasarse al plan Free desde *Plans* y volver a desplegar; verificá que el volumen conserve los datos. Los nombres de los menús de Railway pueden variar.

`render.yaml` queda como alternativa para Render, pero su disco persistente es de pago.
