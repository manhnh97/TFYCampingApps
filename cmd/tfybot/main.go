package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"tfy-camp/internal/config"
	"tfy-camp/internal/notify"
	"tfy-camp/internal/poller"
	"tfy-camp/internal/store"
	"tfy-camp/internal/telegram"
	"tfy-camp/internal/tfpublic"
)

type appleFetch struct {
	client *http.Client
	ua     string
}

func (a appleFetch) Fetch(ctx context.Context, code string) (tfpublic.Page, time.Duration, error) {
	return tfpublic.Fetch(ctx, a.client, code, a.ua)
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err.Error())
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database", "err", err.Error())
		os.Exit(1)
	}
	defer st.Close()
	if err := st.EnsureProxies(ctx); err != nil {
		log.Error("proxies", "err", err.Error())
		os.Exit(1)
	}

	apple := tfpublic.Client()
	defer apple.CloseIdleConnections()
	fetch := appleFetch{client: apple, ua: cfg.UserAgent}
	bot, err := telegram.New(cfg, st, fetch, log)
	if err != nil {
		log.Error("telegram", "err", err.Error())
		os.Exit(1)
	}
	notes := notify.New(bot, st.MarkNotified, log)
	poll := poller.New(st, fetch, notes, cfg.PollInterval, cfg.FetchWorkers, cfg.WatchLimit, log)

	var health *http.Server
	if cfg.HealthAddr != "" {
		health = newHealth(cfg.HealthAddr, st)
		go func() {
			if err := health.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Error("health", "err", err.Error())
			}
		}()
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		notes.Run(ctx)
	}()
	go func() {
		defer wg.Done()
		poll.Run(ctx)
	}()
	log.Info("tfybot started", "poll_interval", cfg.PollInterval.String(), "workers", cfg.FetchWorkers)
	if err := bot.Run(ctx); err != nil {
		log.Error("bot", "err", err.Error())
	}
	stop()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if health != nil {
		_ = health.Shutdown(shutdown)
	}
	select {
	case <-done:
	case <-shutdown.Done():
		log.Info("shutdown timed out")
	}
	log.Info("tfybot stopped")
}

func newHealth(addr string, st *store.Store) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := st.Ping(ctx); err != nil {
			http.Error(w, "db", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 2 * time.Second}
}
