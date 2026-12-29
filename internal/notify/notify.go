package notify

import (
	"context"
	"html"
	"log/slog"
	"time"
)

type Sender interface {
	Send(ctx context.Context, chatID int64, text, buttonURL string) error
}

type Job struct {
	AppCode string
	Title   string
	Status  string
	UserIDs []int64
}

type Notifier struct {
	sender Sender
	mark   func(ctx context.Context, code string, userID int64, at time.Time) error
	log    *slog.Logger
	jobs   chan Job
	pace   time.Duration
}

func New(sender Sender, mark func(context.Context, string, int64, time.Time) error, log *slog.Logger) *Notifier {
	if log == nil {
		log = slog.Default()
	}
	return &Notifier{
		sender: sender,
		mark:   mark,
		log:    log,
		jobs:   make(chan Job, 8),
		pace:   time.Second / 20,
	}
}

// Enqueue waits until the job is queued or ctx is cancelled. It does not drop a confirmed change.
func (n *Notifier) Enqueue(ctx context.Context, job Job) bool {
	select {
	case n.jobs <- job:
		return true
	case <-ctx.Done():
		return false
	}
}

func (n *Notifier) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-n.jobs:
			n.send(ctx, job)
		}
	}
}

func (n *Notifier) send(ctx context.Context, job Job) {
	text, button := Message(job)
	for _, id := range job.UserIDs {
		if ctx.Err() != nil {
			return
		}
		if err := n.sender.Send(ctx, id, text, button); err != nil {
			n.log.Info("notify failed", "app_code", job.AppCode, "err", err.Error())
			continue
		}
		if n.mark != nil {
			if err := n.mark(ctx, job.AppCode, id, time.Now().UTC()); err != nil {
				n.log.Info("mark notified failed", "app_code", job.AppCode)
			}
		}
		if n.pace <= 0 {
			continue
		}
		timer := time.NewTimer(n.pace)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func Message(job Job) (string, string) {
	title := html.EscapeString(job.Title)
	if title == "" {
		title = html.EscapeString(job.AppCode)
	}
	switch job.Status {
	case "open":
		return "The app <b>" + title + "</b> on TestFlight <b>has available slots</b>.",
			"https://testflight.apple.com/join/" + job.AppCode
	case "gone":
		return "The public beta for <b>" + title + "</b> <b>is gone</b>. The link no longer exists.", ""
	case "closed":
		return "The beta for <b>" + title + "</b> <b>is not accepting new testers</b>.", ""
	default:
		return "The beta program for <b>" + title + "</b> on TestFlight <b>is currently full</b>.", ""
	}
}
