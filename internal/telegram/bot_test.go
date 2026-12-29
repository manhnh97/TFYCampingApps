package telegram

import (
	"strings"
	"testing"

	"tfy-camp/internal/store"
)

func TestCodeFromLink(t *testing.T) {
	got := codeFrom("https://testflight.apple.com/join/Abcd1234?utm=1")
	if got != "Abcd1234" {
		t.Fatal(got)
	}
}

func TestFollowsMessageUsesHTMLAndButtons(t *testing.T) {
	text, rows := followsMessage([]store.App{
		{Code: "T5SHW9VQ", Title: "Join the Google Gemini beta", Status: "full"},
		{Code: "NLskzwi5", Title: "Join the GitHub beta", Status: "open"},
		{Code: "wvuuKsd7", Title: "Some App", Status: "closed"},
	}, 5999530592, true)
	if !strings.Contains(text, "<b>Follows of 5999530592</b>") {
		t.Fatal(text)
	}
	text, rows = followsMessage([]store.App{
		{Code: "T5SHW9VQ", Title: "Join the Google Gemini beta", Status: "full"},
		{Code: "NLskzwi5", Title: "Join the GitHub beta", Status: "open"},
		{Code: "wvuuKsd7", Title: "Some App", Status: "closed"},
	}, 863875519, false)
	if text != "📋 <b>Your follows</b> · 3\n🟢 1 open · 🔴 1 full · 🟣 1 closed" {
		t.Fatal(text)
	}
	if strings.Contains(text, "T5SHW9VQ") || strings.Contains(text, "Google Gemini") {
		t.Fatal(text)
	}
	if len(rows) != 3 || rows[0][0].URL != "https://testflight.apple.com/join/T5SHW9VQ" {
		t.Fatalf("%+v", rows)
	}
	if rows[0][0].Text != "🔴 Google Gemini" || rows[1][0].Text != "🟢 GitHub" || rows[2][0].Text != "🟣 Some App" {
		t.Fatalf("%+v", rows)
	}
}

func TestRemovedCommands(t *testing.T) {
	for _, cmd := range []string{"autojoin", "headers", "addappleid"} {
		if !removed(cmd) {
			t.Fatal(cmd)
		}
	}
	if removed("follow") {
		t.Fatal("follow")
	}
}
