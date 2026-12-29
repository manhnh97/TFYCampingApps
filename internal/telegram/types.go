package telegram

// Update is the command input. Telebot fills it from a text message.
type Update struct {
	Message *Message
}

type Message struct {
	Text string
	Chat struct {
		ID int64
	}
	From struct {
		ID int64
	}
}
