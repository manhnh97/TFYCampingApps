package telegram

import (
	"context"
	"strings"
	"time"

	tele "gopkg.in/telebot.v3"
)

// Tele adapts telebot to the small send and poll surface the rest of the process uses.
type Tele struct {
	bot *tele.Bot
}

func NewTele(token string) (*Tele, error) {
	bot, err := tele.NewBot(tele.Settings{
		Token:  token,
		Poller: &tele.LongPoller{Timeout: 30 * time.Second},
	})
	if err != nil {
		return nil, err
	}
	return &Tele{bot: bot}, nil
}

func (t *Tele) Send(ctx context.Context, chatID int64, text, buttonURL string) error {
	return t.SendMarkup(ctx, chatID, text, urlRows(buttonURL))
}

func urlRows(buttonURL string) [][]Button {
	if buttonURL == "" {
		return nil
	}
	return [][]Button{{{Text: "Open", URL: buttonURL}}}
}

// SendMarkup sends one HTML message. Each inner slice is one row of buttons.
func (t *Tele) SendMarkup(ctx context.Context, chatID int64, text string, rows [][]Button) error {
	opts := &tele.SendOptions{
		ParseMode:             tele.ModeHTML,
		DisableNotification:   false,
		DisableWebPagePreview: true,
	}
	if len(rows) > 0 {
		menu := &tele.ReplyMarkup{}
		var markup []tele.Row
		for _, row := range rows {
			var buttons []tele.Btn
			for _, button := range row {
				if button.URL == "" || button.Text == "" {
					continue
				}
				buttons = append(buttons, menu.URL(button.Text, button.URL))
			}
			if len(buttons) > 0 {
				markup = append(markup, menu.Row(buttons...))
			}
		}
		if len(markup) > 0 {
			menu.Inline(markup...)
			opts.ReplyMarkup = menu
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := t.bot.Send(tele.ChatID(chatID), text, opts)
		done <- err
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		return err
	}
}

func (t *Tele) Run(ctx context.Context, handle func(context.Context, Update)) error {
	t.bot.Handle(tele.OnText, func(c tele.Context) error {
		msg := c.Message()
		if msg == nil || msg.Chat == nil || !strings.HasPrefix(strings.TrimSpace(msg.Text), "/") {
			return nil
		}
		userID := int64(0)
		if msg.Sender != nil {
			userID = msg.Sender.ID
		}
		hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		update := Update{Message: &Message{Text: msg.Text}}
		update.Message.Chat.ID = msg.Chat.ID
		update.Message.From.ID = userID
		handle(hctx, update)
		return nil
	})
	go func() {
		<-ctx.Done()
		t.bot.Stop()
	}()
	t.bot.Start()
	return nil
}
