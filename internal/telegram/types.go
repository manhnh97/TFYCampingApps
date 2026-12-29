package telegram

// Button is one inline button. URL opens a link.
type Button struct {
	Text string
	URL  string
}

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
