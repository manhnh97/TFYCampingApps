package config

import "testing"

func TestLoadRequiresNamesOnly(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_USER", "")
	t.Setenv("DB_PASS", "")
	t.Setenv("BOT_TOKEN", "")
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("ADMIN_USER_ID", "")
	if _, err := Load(); err == nil || !stringsContains(err.Error(), "DB_USER") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadAcceptsSingleAdmin(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://db/test")
	t.Setenv("BOT_TOKEN", "token")
	t.Setenv("ADMIN_USER_ID", "42")
	t.Setenv("POLL_INTERVAL", "45s")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsAdmin(42) || cfg.PollInterval.Seconds() != 45 {
		t.Fatalf("%+v", cfg)
	}
}

func TestPollFloor(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://db/test")
	t.Setenv("BOT_TOKEN", "token")
	t.Setenv("ADMIN_USER_ID", "7")
	t.Setenv("POLL_INTERVAL", "5s")
	if _, err := Load(); err == nil {
		t.Fatal("expected floor error")
	}
}

func stringsContains(s, part string) bool {
	return len(s) >= len(part) && (s == part || len(part) == 0 || (len(s) > 0 && contains(s, part)))
}

func contains(s, part string) bool {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return true
		}
	}
	return false
}
