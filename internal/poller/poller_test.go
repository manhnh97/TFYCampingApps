package poller

import (
	"testing"
	"time"
)

func TestClosedWaitsAnHour(t *testing.T) {
	now := time.Now()
	again := now.Add(time.Minute)
	if got := nextCheckAt("closed", again, now); got.Sub(now) != time.Hour {
		t.Fatal(got.Sub(now))
	}
	if got := nextCheckAt("full", again, now); !got.Equal(again) {
		t.Fatal(got)
	}
	if got := nextCheckAt("open", again, now); !got.Equal(again) {
		t.Fatal(got)
	}
}

func TestCycleGrowsWithTheCodeCount(t *testing.T) {
	gap := 2 * time.Second
	if got := Cycle(3, 1, gap); got != 6*time.Second {
		t.Fatalf("few codes = %s", got)
	}
	if got := Cycle(100, 1, gap); got != 200*time.Second {
		t.Fatalf("many codes = %s", got)
	}
	if got := Cycle(100, 4, gap); got != 50*time.Second {
		t.Fatalf("four proxies = %s", got)
	}
	if got := Cycle(3, 10, gap); got != gap {
		t.Fatalf("floor = %s", got)
	}
	if got := Cycle(2000, 1, gap); got != 30*time.Minute {
		t.Fatalf("cap = %s", got)
	}
}
