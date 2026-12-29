package notify

import (
	"context"
	"testing"
	"time"
)

type fakeSender struct {
	got []int64
}

func (f *fakeSender) Send(ctx context.Context, chatID int64, text, buttonURL string) error {
	f.got = append(f.got, chatID)
	return nil
}

func TestOneMessagePerFollower(t *testing.T) {
	sender := &fakeSender{}
	var marked []int64
	n := New(sender, func(ctx context.Context, code string, userID int64, at time.Time) error {
		marked = append(marked, userID)
		return nil
	}, nil)
	n.pace = 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		n.Run(ctx)
		close(done)
	}()
	if !n.Enqueue(context.Background(), Job{AppCode: "abcd1234", Title: "A & B", Status: "open", UserIDs: []int64{1, 2}}) {
		t.Fatal("enqueue")
	}
	deadline := time.After(time.Second)
	for len(sender.got) < 2 {
		select {
		case <-deadline:
			t.Fatalf("sent %v", sender.got)
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	cancel()
	<-done
	if sender.got[0] != 1 || sender.got[1] != 2 || len(marked) != 2 {
		t.Fatalf("sent %v marked %v", sender.got, marked)
	}
	text, button := Message(Job{AppCode: "abcd1234", Title: "A & B", Status: "open"})
	if text != "The app <b>A &amp; B</b> on TestFlight <b>has available slots</b>." {
		t.Fatal(text)
	}
	if button != "https://testflight.apple.com/join/abcd1234" {
		t.Fatal(button)
	}
}
