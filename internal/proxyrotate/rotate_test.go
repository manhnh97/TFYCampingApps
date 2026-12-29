package proxyrotate

import (
	"fmt"
	"testing"
	"time"

	"tfy-camp/internal/store"
)

func chosen(t *testing.T, r *Rotator, code string, proxies []store.Proxy, now time.Time) string {
	t.Helper()
	proxy, ok := r.pick(code, proxies, now)
	if !ok {
		t.Fatal("no proxy")
	}
	return proxy.ID
}

func TestPickMovesOffTheLastProxy(t *testing.T) {
	r := New(nil, "test")
	proxies := []store.Proxy{{ID: "p1", Active: true}, {ID: "p2", Active: true}, {ID: "p3", Active: true}}
	now := time.Now()
	for i, want := range []string{"p1", "p2", "p3", "p1"} {
		if got := chosen(t, r, "AbCd1234", proxies, now); got != want {
			t.Fatalf("pick %d = %s", i+1, got)
		}
	}
}

func TestPickSkipsARestingProxy(t *testing.T) {
	r := New(nil, "test")
	r.rest["p1"] = time.Now().Add(time.Minute)
	proxies := []store.Proxy{{ID: "p1", Active: true}, {ID: "p2", Active: true}}
	if got := chosen(t, r, "AbCd1234", proxies, time.Now()); got != "p2" {
		t.Fatalf("got %s", got)
	}
}

func TestPickUsesTheOnlyProxy(t *testing.T) {
	r := New(nil, "test")
	proxies := []store.Proxy{{ID: "p1", Active: true}}
	now := time.Now()
	if got := chosen(t, r, "AbCd1234", proxies, now); got != "p1" {
		t.Fatalf("first = %s", got)
	}
	if got := chosen(t, r, "AbCd1234", proxies, now); got != "p1" {
		t.Fatalf("second = %s", got)
	}
}

func TestNoProxyAvailable(t *testing.T) {
	r := New(nil, "test")
	now := time.Now()
	cases := [][]store.Proxy{
		nil,
		{{ID: "p1", Active: false}},
		{{ID: "p1", Active: true}},
	}
	r.rest["p1"] = now.Add(time.Minute)
	for _, proxies := range cases {
		if _, ok := r.pick("AbCd1234", proxies, now); ok {
			t.Fatalf("available from %v", proxies)
		}
	}
}

func TestFewCodesSpreadAcrossProxies(t *testing.T) {
	r := New(nil, "test")
	proxies := []store.Proxy{{ID: "p1", Active: true}, {ID: "p2", Active: true}}
	now := time.Now()
	codes := []string{"aaaaaaaa", "bbbbbbbb"}
	got := map[string]string{}
	for _, code := range codes {
		got[code] = chosen(t, r, code, proxies, now)
	}
	if got["aaaaaaaa"] == got["bbbbbbbb"] {
		t.Fatal("both codes used the same proxy")
	}
	for _, code := range codes {
		if again := chosen(t, r, code, proxies, now); again == got[code] {
			t.Fatalf("%s stayed on %s", code, again)
		}
	}
}

func TestManyCodesDoNotRepeatAProxy(t *testing.T) {
	r := New(nil, "test")
	proxies := make([]store.Proxy, 5)
	for i := range proxies {
		proxies[i] = store.Proxy{ID: fmt.Sprintf("p%d", i+1), Active: true}
	}
	now := time.Now()
	for n := 0; n < 100; n++ {
		code := fmt.Sprintf("code%04d", n)
		first := chosen(t, r, code, proxies, now)
		second := chosen(t, r, code, proxies, now)
		if first == second {
			t.Fatalf("%s repeated %s", code, first)
		}
	}
	if len(r.last) != 100 {
		t.Fatalf("remembered %d codes", len(r.last))
	}
}
