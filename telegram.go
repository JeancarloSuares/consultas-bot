// Escucha los mensajes del grupo de Telegram y filtra los que contienen consultas válidas.
package main

import (
	"log"
	"os"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// procesarMensaje clasifica un mensaje y guarda las consultas que encuentre.
// Devuelve cuántas consultas guardó (0 si no era una consulta).
func procesarMensaje(msgID int, usuario, texto string) int {
	texto = strings.TrimSpace(texto)
	if len([]rune(texto)) < 12 {
		return 0
	}
	c, err := ExtraerConsulta(texto)
	if err != nil {
		log.Println("groq:", err)
		return 0
	}
	if !c.EsConsulta {
		return 0
	}
	res := Resolver(c)
	if len(res) == 0 { // que no se pierda ninguna consulta
		res = []Resuelta{{
			Clase: "(sin identificar)", Plan: "por_confirmar",
			Franja: c.Franja, Hora: c.Hora, Tipo: c.TipoConsulta,
		}}
	}
	guardadas := 0
	for i, r := range res {
		if err := guardar(msgID*10+i, usuario, texto, r); err != nil {
			log.Println("db:", err)
			continue
		}
		guardadas++
	}
	return guardadas
}

func nombreUsuario(u *tgbotapi.User) string {
	if u == nil {
		return ""
	}
	if u.UserName != "" {
		return "@" + u.UserName
	}
	return strings.TrimSpace(u.FirstName + " " + u.LastName)
}

func iniciarTelegram() {
	token := os.Getenv("TELEGRAM_TOKEN")
	if token == "" {
		log.Println("TELEGRAM_TOKEN vacío: corre solo el panel")
		select {}
	}
	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatal("telegram: ", err)
	}
	log.Printf("bot conectado como @%s", bot.Self.UserName)

	grupoID, _ := strconv.ParseInt(os.Getenv("GRUPO_ID"), 10, 64)
	responder := os.Getenv("RESPONDER") == "1"

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	for upd := range bot.GetUpdatesChan(u) {
		m := upd.Message
		if m == nil || m.Text == "" {
			continue
		}
		if grupoID == 0 {
			log.Printf("GRUPO_ID no está configurado. Este chat es %q y su id es %d", m.Chat.Title, m.Chat.ID)
			continue
		}
		if m.Chat.ID != grupoID {
			continue
		}
		n := procesarMensaje(m.MessageID, nombreUsuario(m.From), m.Text)
		if n > 0 && responder {
			msg := tgbotapi.NewMessage(m.Chat.ID, "✅ Tu consulta quedó registrada. La llevaremos con el jefe de la carrera y te avisamos por aquí.")
			msg.ReplyToMessageID = m.MessageID
			if _, err := bot.Send(msg); err != nil {
				log.Println("no pude responder:", err)
			}
		}
	}
}
