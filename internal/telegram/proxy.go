package telegram

import (
	"context"
	"html"
	"strings"

	"tfy-camp/internal/store"
)

func (b *Bot) proxyList(ctx context.Context, chatID, userID int64) {
	if !b.cfg.IsAdmin(userID) {
		b.reply(ctx, chatID, "Only an admin can list proxies.")
		return
	}
	proxies, err := b.store.ListProxies(ctx)
	if err != nil {
		b.log.Info("proxylist", "err", err.Error())
		b.reply(ctx, chatID, "Could not read the proxies.")
		return
	}
	if len(proxies) == 0 {
		b.reply(ctx, chatID, "No proxies saved.\n\nReplace the list with /proxyset\nhttp:1.2.3.4:8080 | on")
		return
	}
	var buf strings.Builder
	buf.WriteString("🌐 <b>Proxies</b> · " + itoa(len(proxies)) + "\n")
	for _, proxy := range proxies {
		health := "dead"
		if proxy.Alive(ctx) {
			health = "alive"
		}
		buf.WriteString("\n<code>")
		buf.WriteString(html.EscapeString(proxy.Line()))
		buf.WriteString("</code> · ")
		buf.WriteString(health)
	}
	b.reply(ctx, chatID, buf.String())
}

func (b *Bot) proxySet(ctx context.Context, chatID, userID int64, text string) {
	if !b.cfg.IsAdmin(userID) {
		b.reply(ctx, chatID, "Only an admin can change proxies.")
		return
	}
	lines := proxyLines(text)
	if len(lines) == 0 {
		b.reply(ctx, chatID, "Send the full list, one proxy on each line:\n<code>http:1.2.3.4:8080 | on</code>\n<code>socks5:10.0.0.8:1080:user:pass | off</code>")
		return
	}
	proxies := make([]store.Proxy, 0, len(lines))
	for _, line := range lines {
		proxy, err := parseProxyStatus(line)
		if err != nil {
			b.reply(ctx, chatID, err.Error()+" Nothing was changed.")
			return
		}
		proxies = append(proxies, proxy)
	}
	if err := b.store.ReplaceProxies(ctx, proxies); err != nil {
		b.log.Info("proxyset", "err", err.Error())
		b.reply(ctx, chatID, "Could not replace the proxies. The old list is unchanged.")
		return
	}
	b.reply(ctx, chatID, "Replaced the proxy list with "+itoa(len(proxies))+" proxies.")
}

func parseProxyStatus(line string) (store.Proxy, error) {
	body := line
	status := "on"
	if cut := strings.LastIndex(line, "|"); cut >= 0 {
		body = strings.TrimSpace(line[:cut])
		status = strings.ToLower(strings.TrimSpace(line[cut+1:]))
	}
	if status != "on" && status != "off" {
		return store.Proxy{}, errStatus
	}
	proxy, err := store.ParseProxy(body)
	if err != nil {
		return store.Proxy{}, err
	}
	proxy.Active = status == "on"
	return proxy, nil
}

type statusError struct{}

func (statusError) Error() string { return "Status must be on or off." }

var errStatus = statusError{}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func proxyLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	rows := strings.Split(text, "\n")
	if len(rows) > 0 {
		if i := strings.IndexByte(rows[0], ' '); i >= 0 {
			rows[0] = strings.TrimSpace(rows[0][i+1:])
		} else {
			rows = rows[1:]
		}
	}
	var out []string
	for _, row := range rows {
		row = strings.TrimSpace(row)
		if row != "" {
			out = append(out, row)
		}
	}
	return out
}
