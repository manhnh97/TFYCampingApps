package store

import (
	"strings"
	"testing"
)

func TestParseProxyLines(t *testing.T) {
	plain, err := ParseProxy("http:1.2.3.4:8080")
	if err != nil || plain.Protocol != "http" || plain.Port != 8080 {
		t.Fatal(err, plain)
	}
	auth, err := ParseProxy("socks5:10.0.0.8:1080:alice:secret")
	if err != nil || auth.Username != "alice" || auth.Password != "secret" {
		t.Fatal(err, auth)
	}
	if _, err := ParseProxy("https:1.2.3.4:8080"); err == nil {
		t.Fatal("https should be rejected")
	}
	line := Proxy{ID: "3", Protocol: "http", Host: "1.2.3.4", Port: 8080, Username: "alice", Password: "secret", Active: true}.Line()
	if line != "3 | http:1.2.3.4:8080 | on" {
		t.Fatal(line)
	}
	if strings.Contains(line, "secret") || strings.Contains(line, "alice") {
		t.Fatal("line exposes proxy auth")
	}
}
