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

## Privacidad

Los mensajes del grupo son de estudiantes. `.gitignore` deja fuera `.env`, la base de datos y el Excel de trabajo: no los subas al repo. Si publicás el panel en internet, poné `PANEL_USER` y `PANEL_PASS`.

## Despliegue en Render

El archivo `render.yaml` define un único servicio Go con un disco persistente montado en `/var/data`. La base SQLite, la plantilla Excel y los archivos exportados se guardan en ese disco. Se usa una sola instancia porque SQLite y el disco pertenecen a ese servicio.

1. Sube el repositorio a GitHub y crea un Blueprint en Render usando `render.yaml`.
2. Completa `GROQ_API_KEY`, `TELEGRAM_TOKEN`, `GRUPO_ID`, `PANEL_USER` y `PANEL_PASS` cuando Render los solicite. Usa contraseñas propias y no subas `.env` al repositorio.
3. Configura una clave SSH en Render y usa el comando SSH que aparece en el servicio. Desde PowerShell, copia la plantilla con `scp -s .\data\plantilla.xlsx SERVICIO@ssh.REGION.render.com:/var/data/plantilla.xlsx`. Sustituye `SERVICIO` y `REGION` por los valores que muestra Render. El archivo no se incluye en Git.
4. Despliega el servicio y abre la URL que Render muestra. El panel requiere el usuario y contraseña configurados.

El servicio escucha en el puerto que Render proporciona. Los archivos descargables se conservan en `/var/data/export`.
