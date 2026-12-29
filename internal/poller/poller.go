package poller

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"tfy-camp/internal/notify"
	"tfy-camp/internal/store"
	"tfy-camp/internal/tfpublic"
)

type Fetcher interface {
	Fetch(ctx context.Context, code string) (tfpublic.Page, time.Duration, error)
}

type Poller struct {
	store    *store.Store
	fetch    Fetcher
	notify   *notify.Notifier
	interval time.Duration
	workers  int
	limit    int
	log      *slog.Logger
	mu       sync.Mutex
	until    map[string]time.Time
	wait     map[string]time.Duration
}

func New(st *store.Store, fetch Fetcher, n *notify.Notifier, interval time.Duration, workers, limit int, log *slog.Logger) *Poller {
	if log == nil {
		log = slog.Default()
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
		interval: interval, workers: workers, limit: limit, log: log,
		until: map[string]time.Time{},
		wait:  map[string]time.Duration{},
	}
}

func (p *Poller) Run(ctx context.Context) {
	p.tick(ctx)
	timer := time.NewTimer(p.interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			p.tick(ctx)
			timer.Reset(p.interval)
		}
	}
}

func (p *Poller) tick(ctx context.Context) {
	apps, err := p.store.ListWatched(ctx, p.limit)
	if err != nil {
		p.log.Error("list watched", "err", err.Error())
		return
	}
	jobs := make(chan store.Watched)
	var wg sync.WaitGroup
	for i := 0; i < p.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for app := range jobs {
				p.one(ctx, app)
			}
		}()
	}
	defer func() {
		close(jobs)
		wg.Wait()
	}()
	now := time.Now()
	for _, app := range apps {
		if ctx.Err() != nil {
			return
		}
		if p.backingOff(app.Code, now) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case jobs <- app:
		}
	}
}

func (p *Poller) backingOff(code string, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.until[code].After(now)
}

func (p *Poller) one(ctx context.Context, app store.Watched) {
	page, retry, err := p.fetch.Fetch(ctx, app.Code)
	if err != nil {
		if ctx.Err() == nil {
			p.postpone(app.Code, retry)
			p.log.Info("fetch failed", "app_code", app.Code, "err", err.Error())
		}
		return
	}
	p.clearBackoff(app.Code)
	if page.Status != "open" && page.Status != "full" {
		p.log.Info("ignored status", "app_code", app.Code)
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
	ids, err := p.store.Followers(ctx, app.Code)
	if err != nil {
		p.log.Error("followers", "app_code", app.Code, "err", err.Error())
		return
	}
	if len(ids) == 0 {
		return
	}
	if !p.notify.Enqueue(ctx, notify.Job{
		AppCode: app.Code,
		Title:   page.Title,
		Open:    page.Status == "open",
		UserIDs: ids,
	}) {
		p.log.Info("notify saturated", "app_code", app.Code)
	}
}

func (p *Poller) clearBackoff(code string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.until, code)
	delete(p.wait, code)
}

func (p *Poller) postpone(code string, retry time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	wait := p.wait[code]
	if wait < p.interval {
		wait = p.interval
	}
	wait *= 2
	if wait > time.Hour {
		wait = time.Hour
	}
	if retry > wait {
		wait = retry
	}
	p.wait[code] = wait
	p.until[code] = time.Now().Add(wait)
}
