# Imagen para Railway (y para cualquier otro hosting con Docker).

# --- 1) Compilar ---------------------------------------------------------
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# CGO desactivado: el driver de SQLite es Go puro, así que el binario es estático.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/consultas-bot ./cmd/consultas-bot

# --- 2) Ejecutar ---------------------------------------------------------
FROM alpine:3.21
# ca-certificates: hace falta para hablar por HTTPS con Telegram y Groq.
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/consultas-bot /app/consultas-bot
COPY config /app/config

# Los datos van a /data: montá ahí el volumen de Railway.
# Se pueden cambiar con variables del servicio.
ENV DB_PATH=/data/consultas.db \
    EXCEL_PLANTILLA=/data/plantilla.xlsx \
    EXCEL_EXPORT_DIR=/data/export

# Corre como root a propósito: Railway monta los volúmenes como root y un
# usuario sin privilegios no podría escribir en /data.
CMD ["/app/consultas-bot"]
