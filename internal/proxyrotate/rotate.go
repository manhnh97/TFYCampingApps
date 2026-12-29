package proxyrotate

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	"tfy-camp/internal/store"
	"tfy-camp/internal/tfpublic"
)

var ErrNoProxy = errors.New("no proxy available")

type Rotator struct {
	store *store.Store
	ua    string
	mu    sync.Mutex
	last  map[string]string
	rest  map[string]time.Time
	cache map[string]*http.Client
}

func New(st *store.Store, userAgent string) *Rotator {
	return &Rotator{
		store: st,
		ua:    userAgent,
		last:  map[string]string{},
		rest:  map[string]time.Time{},
		cache: map[string]*http.Client{},
	}
}

func (r *Rotator) Fetch(ctx context.Context, code string) (tfpublic.Page, time.Duration, error) {
	proxies, err := r.store.ListProxies(ctx)
	if err != nil {
		return tfpublic.Page{}, 0, err
	}
	now := time.Now()
	first, ok := r.pick(code, proxies, now)
	if !ok {
		if !hasActive(proxies) {
			return r.fetchDirect(ctx, code)
		}
		return tfpublic.Page{}, 0, ErrNoProxy
	}
	page, wait, err := r.fetch(ctx, code, first)
	if err == nil || wait == 0 {
		return page, wait, err
	}
	r.restProxy(first.ID, wait, now)
	second, ok := r.pick(code, proxies, time.Now())
	if !ok || second.ID == first.ID {
		return page, wait, err
	}
	return r.fetch(ctx, code, second)
}

func hasActive(proxies []store.Proxy) bool {
	for _, proxy := range proxies {
		if proxy.Active {
			return true
		}
	}
	return false
}

func (r *Rotator) fetchDirect(ctx context.Context, code string) (tfpublic.Page, time.Duration, error) {
	return tfpublic.Fetch(ctx, direct(), code, r.ua)
}

func (r *Rotator) fetch(ctx context.Context, code string, proxy store.Proxy) (tfpublic.Page, time.Duration, error) {
	client, err := r.client(proxy)
	if err != nil {
		return tfpublic.Page{}, 0, err
	}
	page, wait, err := tfpublic.Fetch(ctx, client, code, r.ua)
	if err == nil {
		r.remember(code, proxy.ID)
	}
	return page, wait, err
}

func (r *Rotator) pick(code string, proxies []store.Proxy, now time.Time) (store.Proxy, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prune(now)
	if len(proxies) == 0 {
		return store.Proxy{}, false
	}
	previous := r.last[code]
	start := len(r.last) % len(proxies)
	for i, proxy := range proxies {
		if proxy.ID == previous {
			start = i + 1
			break
		}
	}
	var fallback store.Proxy
	for n := range proxies {
		proxy := proxies[(start+n)%len(proxies)]
		if !proxy.Active || r.rest[proxy.ID].After(now) {
			continue
		}
		if fallback.ID == "" {
			fallback = proxy
		}
		if proxy.ID != previous {
			r.last[code] = proxy.ID
			return proxy, true
		}
	}
	if fallback.ID != "" {
		r.last[code] = fallback.ID
		return fallback, true
	}
	return store.Proxy{}, false
}

func (r *Rotator) remember(code, proxyID string) {
	if proxyID == "" {
		return
	}
	r.mu.Lock()
	r.last[code] = proxyID
	r.mu.Unlock()
}

func (r *Rotator) restProxy(proxyID string, wait time.Duration, now time.Time) {
	if wait < 30*time.Second {
		wait = 30 * time.Second
	}
	if wait > 15*time.Minute {
		wait = 15 * time.Minute
	}
	r.mu.Lock()
	r.rest[proxyID] = now.Add(wait)
	r.mu.Unlock()
}

func (r *Rotator) prune(now time.Time) {
	for id, until := range r.rest {
		if !until.After(now) {
			delete(r.rest, id)
		}
	}
	if len(r.last) <= 10000 {
		return
	}
	for code := range r.last {
		delete(r.last, code)
		if len(r.last) <= 10000 {
			return
		}
	}
}

func (r *Rotator) client(proxy store.Proxy) (*http.Client, error) {
	if proxy.ID == "" {
		return nil, ErrNoProxy
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if client := r.cache[proxy.ID]; client != nil {
		return client, nil
	}
	if len(r.cache) >= 32 {
		for id, client := range r.cache {
			client.CloseIdleConnections()
			delete(r.cache, id)
			break
		}
	}
	target, err := proxy.URL()
	if err != nil {
		return nil, ErrNoProxy
	}
	client := direct()
	client.Transport = transport(target)
	r.cache[proxy.ID] = client
	return client, nil
}

func direct() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: transport(nil),
	}
}

func transport(target *url.URL) *http.Transport {
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.MaxIdleConns = 8
	base.MaxIdleConnsPerHost = 2
	base.IdleConnTimeout = 90 * time.Second
	if target != nil {
		base.Proxy = http.ProxyURL(target)
	}
	return base
}

func (r *Rotator) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, client := range r.cache {
		client.CloseIdleConnections()
	}
}
