package store

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

var ErrProxyNotFound = errors.New("proxy not found")

type Proxy struct {
	ID       string
	Protocol string
	Host     string
	Port     int
	Username string
	Password string
	Active   bool
}

func (p Proxy) Line() string {
	auth := ""
	if p.Username != "" || p.Password != "" {
		auth = ":" + p.Username + ":" + p.Password
	}
	state := "off"
	if p.Active {
		state = "on"
	}
	return fmt.Sprintf("%s | %s:%s:%d%s | %s", p.ID, p.Protocol, p.Host, p.Port, auth, state)
}

func (p Proxy) URL() (*url.URL, error) {
	u := &url.URL{Scheme: p.Protocol, Host: net.JoinHostPort(p.Host, strconv.Itoa(p.Port))}
	if p.Username != "" || p.Password != "" {
		u.User = url.UserPassword(p.Username, p.Password)
	}
	return u, nil
}

func ParseProxy(line string) (Proxy, error) {
	line = strings.TrimSpace(line)
	if cut := strings.Index(line, "|"); cut >= 0 {
		line = strings.TrimSpace(line[:cut])
	}
	parts := strings.Split(line, ":")
	if len(parts) != 3 && len(parts) != 5 {
		return Proxy{}, errors.New("use protocol:host:port or protocol:host:port:user:pass")
	}
	protocol := strings.ToLower(strings.TrimSpace(parts[0]))
	if protocol != "http" && protocol != "socks5" {
		return Proxy{}, errors.New("protocol must be http or socks5")
	}
	host := strings.TrimSpace(parts[1])
	if host == "" || strings.Contains(host, " ") {
		return Proxy{}, errors.New("host is empty")
	}
	port, err := strconv.Atoi(strings.TrimSpace(parts[2]))
	if err != nil || port < 1 || port > 65535 {
		return Proxy{}, errors.New("port must be 1 to 65535")
	}
	proxy := Proxy{Protocol: protocol, Host: host, Port: port, Active: true}
	if len(parts) == 5 {
		proxy.Username = parts[3]
		proxy.Password = parts[4]
	}
	return proxy, nil
}

func (s *Store) EnsureProxies(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `ALTER TABLE proxies ADD COLUMN IF NOT EXISTS protocol TEXT`)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE proxies SET protocol = 'http' WHERE protocol IS NULL OR protocol = ''`)
	return err
}

func (s *Store) AddProxy(ctx context.Context, proxy Proxy) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
INSERT INTO proxies (protocol, host, port, username, password, is_active)
VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6)
		RETURNING id::text`, proxy.Protocol, proxy.Host, proxy.Port, proxy.Username, proxy.Password, proxy.Active).Scan(&id)
	return id, err
}

func (s *Store) ListProxies(ctx context.Context) ([]Proxy, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, COALESCE(protocol, 'http'), host, port,
       COALESCE(username, ''), COALESCE(password, ''), is_active
FROM proxies
ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Proxy
	for rows.Next() {
		var p Proxy
		if err := rows.Scan(&p.ID, &p.Protocol, &p.Host, &p.Port, &p.Username, &p.Password, &p.Active); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) UpdateProxy(ctx context.Context, id string, proxy Proxy) error {
	tag, err := s.pool.Exec(ctx, `
UPDATE proxies
SET protocol = $2, host = $3, port = $4,
    username = NULLIF($5, ''), password = NULLIF($6, '')
WHERE id = $1`, id, proxy.Protocol, proxy.Host, proxy.Port, proxy.Username, proxy.Password)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProxyNotFound
	}
	return nil
}

func (s *Store) SetProxyActive(ctx context.Context, id string, active bool) error {
	tag, err := s.pool.Exec(ctx, `UPDATE proxies SET is_active = $2 WHERE id = $1`, id, active)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProxyNotFound
	}
	return nil
}

func (s *Store) DeleteProxy(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM proxies WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrProxyNotFound
	}
	return nil
}

func (s *Store) NextProxy(ctx context.Context) (Proxy, error) {
	var p Proxy
	err := s.pool.QueryRow(ctx, `
UPDATE proxies
SET use_count = use_count + 1, last_used_at = NOW()
WHERE id = (
SELECT id FROM proxies
WHERE is_active
ORDER BY last_used_at NULLS FIRST, id
LIMIT 1
)
		RETURNING id::text, COALESCE(protocol, 'http'), host, port,
          COALESCE(username, ''), COALESCE(password, ''), is_active`).
		Scan(&p.ID, &p.Protocol, &p.Host, &p.Port, &p.Username, &p.Password, &p.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return Proxy{}, ErrProxyNotFound
	}
	return p, err
}

func (s *Store) ReplaceProxies(ctx context.Context, proxies []Proxy) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM proxies`); err != nil {
		return err
	}
	for _, proxy := range proxies {
		if _, err := tx.Exec(ctx, `
INSERT INTO proxies (protocol, host, port, username, password, is_active)
VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), $6)`,
			proxy.Protocol, proxy.Host, proxy.Port, proxy.Username, proxy.Password, proxy.Active); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
