package poller

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"tfy-camp/internal/notify"
	"tfy-camp/internal/store"
	"tfy-camp/internal/tfpublic"
)

const (
	minGap      = 2 * time.Second
	maxCycle    = 30 * time.Minute
	closedEvery = time.Hour
)

type Fetcher interface {
	Fetch(ctx context.Context, code string) (tfpublic.Page, time.Duration, error)
}

type Poller struct {
	store   *store.Store
	fetch   Fetcher
	notify  *notify.Notifier
	gap     time.Duration
	workers int
	limit   int
	log     *slog.Logger
	mu      sync.Mutex
	next    map[string]time.Time
	wait    map[string]time.Duration
}

func New(st *store.Store, fetch Fetcher, n *notify.Notifier, gap time.Duration, workers, limit int, log *slog.Logger) *Poller {
	if log == nil {
		log = slog.Default()
	}
	if gap < minGap {
		gap = minGap
	}
	if workers < 1 {
		workers = 1
	}
	if workers > 8 {
		workers = 8
	}
	if limit < 1 {
		limit = 500
	}
	return &Poller{
		store: st, fetch: fetch, notify: n,
		gap: gap, workers: workers, limit: limit, log: log,
		next: map[string]time.Time{},
		wait: map[string]time.Duration{},
	}
}

func (p *Poller) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			timer.Reset(p.tick(ctx))
		}
	}
}

func (p *Poller) tick(ctx context.Context) time.Duration {
	apps, err := p.store.ListWatched(ctx, p.limit)
	if err != nil {
		p.log.Error("list watched", "err", err.Error())
		return p.gap
	}
	now := time.Now()
	due := make([]store.Watched, 0, len(apps))
	for _, app := range apps {
		if !p.nextCheck(app.Code, now).After(now) {
			due = append(due, app)
		}
	}
	if len(due) == 0 {
		return p.soonest(apps, now)
	}
	proxies, err := p.store.ListProxies(ctx)
	if err != nil {
		p.log.Error("list proxies", "err", err.Error())
		return p.gap
	}
	cycle := Cycle(len(apps), activeProxies(proxies), p.gap)
	p.run(ctx, due, now.Add(cycle))
	return p.soonest(apps, time.Now())
}

func (p *Poller) run(ctx context.Context, due []store.Watched, again time.Time) {
	jobs := make(chan store.Watched)
	var wg sync.WaitGroup
	for i := 0; i < p.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for app := range jobs {
				p.one(ctx, app, again)
			}
		}()
	}
	defer func() {
		close(jobs)
		wg.Wait()
	}()
	for _, app := range due {
		select {
		case <-ctx.Done():
			return
		case jobs <- app:
		}
	}
}

func (p *Poller) nextCheck(code string, now time.Time) time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.next[code]
}

func (p *Poller) soonest(apps []store.Watched, now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := map[string]bool{}
	wait := maxCycle
	for _, app := range apps {
		seen[app.Code] = true
		if next := p.next[app.Code]; next.After(now) {
			if d := next.Sub(now); d < wait {
				wait = d
			}
		} else {
			return p.gap
		}
	}
	for code := range p.next {
		if !seen[code] {
			delete(p.next, code)
			delete(p.wait, code)
		}
	}
	if wait < p.gap {
		return p.gap
	}
	return wait
}

func (p *Poller) one(ctx context.Context, app store.Watched, again time.Time) {
	page, retry, err := p.fetch.Fetch(ctx, app.Code)
	if err != nil && !errors.Is(err, tfpublic.ErrGone) {
		if ctx.Err() == nil {
			p.postpone(app.Code, retry)
			p.log.Info("fetch failed", "app_code", app.Code, "err", err.Error())
		}
		return
	}
	p.schedule(app.Code, nextCheckAt(page.Status, again, time.Now()))
	if page.Status != "open" && page.Status != "full" && page.Status != "closed" && page.Status != "gone" {
		p.log.Info("ignored status", "app_code", app.Code)
		return
	}
	if page.Status == "gone" {
		p.removeGone(ctx, app, page.Title)
		return
	}
	changed, err := p.store.ConfirmStatus(ctx, app.Code, page.Title, page.Status)
	if err != nil {
		p.log.Error("confirm status", "app_code", app.Code, "err", err.Error())
		return
	}
	if !changed {
		return
	}
	p.notifyFollowers(ctx, app.Code, page)
}

func (p *Poller) removeGone(ctx context.Context, app store.Watched, title string) {
	if app.Status == "gone" {
		if err := p.store.RemoveApp(ctx, app.Code); err != nil {
			p.log.Error("remove gone", "app_code", app.Code, "err", err.Error())
		}
		return
	}
	ids, err := p.store.Followers(ctx, app.Code)
	if err != nil {
		p.log.Error("followers", "app_code", app.Code, "err", err.Error())
		return
	}
	if err := p.store.RemoveApp(ctx, app.Code); err != nil {
		p.log.Error("remove gone", "app_code", app.Code, "err", err.Error())
		return
	}
	p.log.Info("removed gone link", "app_code", app.Code)
	if title == "" {
		title = app.Title
	}
	if len(ids) == 0 {
		return
	}
	if !p.notify.Enqueue(ctx, notify.Job{
		AppCode: app.Code,
		Title:   title,
		Status:  "gone",
		UserIDs: ids,
	}) {
		p.log.Info("notify saturated", "app_code", app.Code)
	}
}

func (p *Poller) notifyFollowers(ctx context.Context, code string, page tfpublic.Page) {
	ids, err := p.store.Followers(ctx, code)
	if err != nil {
		p.log.Error("followers", "app_code", code, "err", err.Error())
		return
	}
	if len(ids) == 0 {
		return
	}
	if !p.notify.Enqueue(ctx, notify.Job{
		AppCode: code,
		Title:   page.Title,
		Status:  page.Status,
		UserIDs: ids,
	}) {
		p.log.Info("notify saturated", "app_code", code)
	}
}

// nextCheckAt keeps a closed beta on a long interval. Open and full stay on the normal cycle.
func nextCheckAt(status string, again, now time.Time) time.Time {
	if status == "closed" && now.Add(closedEvery).After(again) {
		return now.Add(closedEvery)
	}
	return again
}

func (p *Poller) schedule(code string, when time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.wait, code)
	p.next[code] = when
}

func (p *Poller) postpone(code string, retry time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	wait := p.wait[code]
	if wait < p.gap {
		wait = p.gap
	}
	wait *= 2
	if wait > time.Hour {
		wait = time.Hour
	}
	if retry > wait {
		wait = retry
	}
	p.wait[code] = wait
	p.next[code] = time.Now().Add(wait)
}

func activeProxies(proxies []store.Proxy) int {
	n := 0
	for _, proxy := range proxies {
		if proxy.Active {
			n++
		}
	}
	if n == 0 {
		return 1
	}
	return n
}

func Cycle(codes, proxies int, gap time.Duration) time.Duration {
	if codes < 1 {
		codes = 1
	}
	if proxies < 1 {
		proxies = 1
	}
	if gap < minGap {
		gap = minGap
	}
	cycle := time.Duration(codes) * gap / time.Duration(proxies)
	if cycle < gap {
		return gap
	}
	if cycle > maxCycle {
		return maxCycle
	}
	return cycle
}
