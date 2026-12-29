package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"tfy-camp/internal/config"
	"tfy-camp/internal/store"
	"tfy-camp/internal/tfpublic"
)

type Fetcher interface {
	Fetch(ctx context.Context, code string) (tfpublic.Page, time.Duration, error)
}

type Sender interface {
	Send(ctx context.Context, chatID int64, text, buttonURL string) error
}

// Bot serves public-link commands. It does not join betas.
type Bot struct {
	tele  *Tele
	cfg   config.Config
	store *store.Store
	fetch Fetcher
	log   *slog.Logger
}

func New(cfg config.Config, st *store.Store, fetch Fetcher, log *slog.Logger) (*Bot, error) {
	if log == nil {
		log = slog.Default()
	}
	client, err := NewTele(cfg.BotToken)
	if err != nil {
		return nil, err
	}
	return &Bot{tele: client, cfg: cfg, store: st, fetch: fetch, log: log}, nil
}

func (b *Bot) Send(ctx context.Context, chatID int64, text, buttonURL string) error {
	return b.tele.Send(ctx, chatID, text, buttonURL)
}

func (b *Bot) Run(ctx context.Context) error {
	return b.tele.Run(ctx, b.handle)
}

func (b *Bot) handle(ctx context.Context, u Update) {
	if u.Message == nil || u.Message.Chat.ID == 0 {
		return
	}
	fields := strings.Fields(strings.TrimSpace(u.Message.Text))
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return
	}
	cmd := strings.TrimPrefix(fields[0], "/")
	if i := strings.IndexByte(cmd, '@'); i >= 0 {
		cmd = cmd[:i]
	}
	chatID := u.Message.Chat.ID
	userID := u.Message.From.ID
	hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	switch cmd {
	case "start":
		b.reply(hctx, chatID, "Send /follow and a public TestFlight link. The bot notifies you when the page changes. It does not join the beta.")
	case "help":
		b.reply(hctx, chatID, "/follow &lt;code or link&gt;\n/unfollow &lt;code or link&gt;\n/listapps\n/check &lt;code or link&gt;\n/id\n/proxylist")
	case "id":
		b.reply(hctx, chatID, fmt.Sprintf("Your Telegram id is %d.", userID))
	case "follow":
		b.follow(hctx, chatID, userID, fields)
	case "unfollow":
		b.unfollow(hctx, chatID, userID, fields)
	case "listapps":
		b.list(hctx, chatID, userID)
	case "check":
		b.check(hctx, chatID, userID, fields)
	case "adduser", "useradd":
		b.addUser(hctx, chatID, userID, fields)
	case "proxylist":
		b.proxyList(hctx, chatID, userID)
	case "proxyset":
		b.proxySet(hctx, chatID, userID, u.Message.Text)
	default:
		if removed(cmd) {
			b.reply(hctx, chatID, "Auto-join is no longer offered. Use /follow with a public TestFlight link. The bot does not join the beta.")
		}
	}
}

func removed(cmd string) bool {
	switch cmd {
	case "autojoin", "stopautojoin", "autostatus", "autojoinstatus", "reloadautojoin",
		"addappleid", "appleid", "appleids", "joinedapps", "reactivate", "headers",
		"cleanupautojoin", "cleanautojoin":
		return true
	default:
		return false
	}
}

func (b *Bot) follow(ctx context.Context, chatID, userID int64, fields []string) {
	if len(fields) < 2 {
		b.reply(ctx, chatID, "Usage: /follow &lt;public code or link&gt;")
		return
	}
	code := codeFrom(fields[1])
	if !tfpublic.ValidCode(code) {
		b.reply(ctx, chatID, "That is not an 8-character public TestFlight code.")
		return
	}
	page, _, err := b.fetch.Fetch(ctx, code)
	if err != nil {
		b.reply(ctx, chatID, "The public page could not be read. Nothing was saved.")
		return
	}
	err = b.store.Follow(ctx, userID, code, page.Title, page.Status)
	switch {
	case err == nil:
		b.reply(ctx, chatID, "Following "+code+". You will be notified when the public page changes.")
	case errors.Is(err, store.ErrNotApproved):
		b.reply(ctx, chatID, "You are not approved. Ask an admin.")
	case errors.Is(err, store.ErrExpired):
		b.reply(ctx, chatID, "Your approval has expired.")
	case errors.Is(err, store.ErrLimit):
		b.reply(ctx, chatID, "You are at your follow limit.")
	case errors.Is(err, store.ErrAlready):
		b.reply(ctx, chatID, "You are already following "+code+".")
	default:
		b.log.Info("follow", "err", err.Error())
		b.reply(ctx, chatID, "Could not save that follow.")
	}
}

func (b *Bot) unfollow(ctx context.Context, chatID, userID int64, fields []string) {
	if len(fields) < 2 {
		b.reply(ctx, chatID, "Usage: /unfollow &lt;code or link&gt;")
		return
	}
	code := codeFrom(fields[1])
	err := b.store.Unfollow(ctx, userID, code)
	if errors.Is(err, store.ErrNotFollowing) {
		b.reply(ctx, chatID, "You are not following that code.")
		return
	}
	if err != nil {
		b.log.Info("unfollow", "err", err.Error())
		b.reply(ctx, chatID, "Could not remove that follow.")
		return
	}
	b.reply(ctx, chatID, "Removed "+code+".")
}

func (b *Bot) list(ctx context.Context, chatID, userID int64) {
	apps, err := b.store.ListFollows(ctx, userID)
	if err != nil {
		b.log.Info("list", "err", err.Error())
		b.reply(ctx, chatID, "Could not read your follows.")
		return
	}
	if len(apps) == 0 {
		b.reply(ctx, chatID, "You are not following any public links.")
		return
	}
	var buf strings.Builder
	buf.WriteString("Your public follows:\n")
	for _, app := range apps {
		title := app.Title
		if title == "" {
			title = app.Code
		}
		fmt.Fprintf(&buf, "%s %s (%s)\n", app.Code, title, app.Status)
	}
	b.reply(ctx, chatID, buf.String())
}

func (b *Bot) check(ctx context.Context, chatID, userID int64, fields []string) {
	if len(fields) < 2 {
		b.reply(ctx, chatID, "Usage: /check &lt;code or https://testflight.apple.com/join/CODE&gt;")
		return
	}
	code := codeFrom(fields[1])
	if !tfpublic.ValidCode(code) {
		b.reply(ctx, chatID, "That is not an 8-character public TestFlight code.")
		return
	}
	apps, err := b.store.ListFollows(ctx, userID)
	if err != nil {
		b.reply(ctx, chatID, "Could not read your follows.")
		return
	}
	owned := false
	for _, app := range apps {
		if strings.EqualFold(app.Code, code) {
			owned = true
			break
		}
	}
	if !owned && !b.cfg.IsAdmin(userID) {
		b.reply(ctx, chatID, "Follow that code before checking it.")
		return
	}
	page, _, err := b.fetch.Fetch(ctx, code)
	if err != nil {
		b.reply(ctx, chatID, "The public page could not be read.")
		return
	}
	b.reply(ctx, chatID, code+" is "+page.Status+".")
}

func (b *Bot) addUser(ctx context.Context, chatID, userID int64, fields []string) {
	if !b.cfg.IsAdmin(userID) {
		b.reply(ctx, chatID, "Only an admin can approve users.")
		return
	}
	if len(fields) < 3 {
		b.reply(ctx, chatID, "Usage: /adduser &lt;telegram id&gt; &lt;free|premium|vip&gt; [max apps]")
		return
	}
	var target int64
	if _, err := fmt.Sscan(fields[1], &target); err != nil || target <= 0 {
		b.reply(ctx, chatID, "That Telegram id is not valid.")
		return
	}
	tier := strings.ToLower(fields[2])
	maxApps := 1
	if len(fields) >= 4 {
		if _, err := fmt.Sscan(fields[3], &maxApps); err != nil || maxApps < 1 || maxApps > 500 {
			b.reply(ctx, chatID, "Max apps must be 1 to 500.")
			return
		}
	}
	if err := b.store.Approve(ctx, target, userID, tier, maxApps, nil); err != nil {
		b.log.Info("approve", "err", err.Error())
		b.reply(ctx, chatID, "Could not save that approval.")
		return
	}
	b.reply(ctx, chatID, "Approved.")
}

func codeFrom(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "https://")
	raw = strings.TrimPrefix(raw, "http://")
	raw = strings.TrimPrefix(raw, "testflight.apple.com/join/")
	raw = strings.Trim(raw, "/")
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw = raw[:i]
	}
	return raw
}

func (b *Bot) reply(ctx context.Context, chatID int64, text string) {
	if err := b.tele.Send(ctx, chatID, text, ""); err != nil {
		b.log.Info("reply", "err", err.Error())
	}
}
