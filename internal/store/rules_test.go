package store

import (
	"testing"
	"time"
)

func TestEffectiveLimit(t *testing.T) {
	if effectiveLimit("free", 10) != 1 {
		t.Fatal("free tier is capped at 1")
	}
	if effectiveLimit("premium", 10) != 10 {
		t.Fatal("premium uses max_apps")
	}
	if effectiveLimit("vip", 0) != 1 {
		t.Fatal("a non-positive limit becomes 1")
	}
}

func TestExpiredUsesUTCDate(t *testing.T) {
	today := time.Date(2026, 12, 29, 23, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	yesterday := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	same := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	if !expired(&yesterday, today) {
		t.Fatal("yesterday is expired")
	}
	if expired(&same, today) {
		t.Fatal("today is still valid")
	}
	if expired(nil, today) {
		t.Fatal("a null expiry does not expire")
	}
}
