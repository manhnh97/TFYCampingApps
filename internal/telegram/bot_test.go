package telegram

import "testing"

func TestCodeFromLink(t *testing.T) {
	got := codeFrom("https://testflight.apple.com/join/Abcd1234?utm=1")
	if got != "Abcd1234" {
		t.Fatal(got)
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
