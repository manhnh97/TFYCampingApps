package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotApproved    = errors.New("not approved")
	ErrExpired        = errors.New("expired")
	ErrLimit          = errors.New("limit reached")
	ErrAlready        = errors.New("already following")
	ErrInvalidCode    = errors.New("invalid code")
	ErrNotFollowing   = errors.New("not following")
	ErrDuplicateCodes = errors.New("duplicate app codes")
)

type App struct {
	Code          string
	Title         string
	Status        string
	LastCheckedAt *time.Time
}

type User struct {
	ID       string
	TgUserID int64
	Tier     string
	MaxApps  int
	Expire   *time.Time
}

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 8
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Follow inserts one public-link subscription.
func (s *Store) Follow(ctx context.Context, tgUserID int64, code, title, status string) error {
	if status != "open" && status != "full" && status != "closed" {
		status = "full"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var userID, tier string
	var maxApps int
	var expire *time.Time
	err = tx.QueryRow(ctx, `
		SELECT id::text, user_tier, max_apps, user_expire
		FROM approved_users
		WHERE tg_user_id = $1
		FOR UPDATE`, tgUserID).Scan(&userID, &tier, &maxApps, &expire)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotApproved
	}
	if err != nil {
		return err
	}
	if expired(expire, time.Now()) {
		return ErrExpired
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM user_subscriptions WHERE approved_id = $1`, userID).Scan(&count); err != nil {
		return err
	}
	limit := effectiveLimit(tier, maxApps)
	var appID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM testflightapps WHERE app_code = $1 ORDER BY id LIMIT 2`, code).Scan(&appID)
	if errors.Is(err, pgx.ErrNoRows) {
		if count >= limit {
			return ErrLimit
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO testflightapps (app_code, title, status)
			VALUES ($1, $2, $3)
			RETURNING id::text`, code, title, status).Scan(&appID); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		var extra int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM testflightapps WHERE app_code = $1`, code).Scan(&extra); err != nil {
			return err
		}
		if extra > 1 {
			return ErrDuplicateCodes
		}
	}
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_subscriptions WHERE approved_id = $1 AND tf_id = $2
		)`, userID, appID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrAlready
	}
	if count >= limit {
		return ErrLimit
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_subscriptions (approved_id, tf_id)
		VALUES ($1, $2)`, userID, appID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) Unfollow(ctx context.Context, tgUserID int64, code string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		DELETE FROM user_subscriptions
		WHERE approved_id = (SELECT id FROM approved_users WHERE tg_user_id = $1)
		  AND tf_id IN (SELECT id FROM testflightapps WHERE app_code = $2)`, tgUserID, code)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFollowing
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM testflightapps a
		WHERE a.app_code = $1
		  AND NOT EXISTS (SELECT 1 FROM user_subscriptions s WHERE s.tf_id = a.id)`, code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RemoveApp deletes one public app and every follow pointing at it.
func (s *Store) RemoveApp(ctx context.Context, code string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		DELETE FROM user_subscriptions
		WHERE tf_id IN (SELECT id FROM testflightapps WHERE app_code = $1)`, code); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM testflightapps WHERE app_code = $1`, code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ListFollows(ctx context.Context, tgUserID int64) ([]App, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.app_code, COALESCE(a.title, ''), a.status, a.last_checked_at
		FROM user_subscriptions s
		JOIN approved_users u ON u.id = s.approved_id
		JOIN testflightapps a ON a.id = s.tf_id
		WHERE u.tg_user_id = $1
		ORDER BY a.app_code`, tgUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []App
	for rows.Next() {
		var app App
		if err := rows.Scan(&app.Code, &app.Title, &app.Status, &app.LastCheckedAt); err != nil {
			return nil, err
		}
		out = append(out, app)
	}
	return out, rows.Err()
}

type Watched struct {
	Code   string
	Title  string
	Status string
}

func (s *Store) ListWatched(ctx context.Context, limit int) ([]Watched, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.app_code, COALESCE(a.title, ''), a.status
		FROM testflightapps a
		WHERE EXISTS (SELECT 1 FROM user_subscriptions s WHERE s.tf_id = a.id)
		ORDER BY a.last_checked_at NULLS FIRST
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Watched
	for rows.Next() {
		var w Watched
		if err := rows.Scan(&w.Code, &w.Title, &w.Status); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// ConfirmStatus writes a confirmed status. changed is false when the stored status already matches.
func (s *Store) ConfirmStatus(ctx context.Context, code, title, status string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE testflightapps
		SET title = CASE WHEN $2 <> '' THEN $2 ELSE title END, status = $3, last_checked_at = NOW()
		WHERE app_code = $1 AND status IS DISTINCT FROM $3`, code, title, status)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() > 0 {
		return true, nil
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE testflightapps
		SET title = CASE WHEN $2 <> '' AND title IS DISTINCT FROM $2 THEN $2 ELSE title END,
		    last_checked_at = NOW()
		WHERE app_code = $1`, code, title)
	return false, err
}

func (s *Store) Followers(ctx context.Context, code string) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.tg_user_id
		FROM user_subscriptions s
		JOIN approved_users u ON u.id = s.approved_id
		JOIN testflightapps a ON a.id = s.tf_id
		WHERE a.app_code = $1
		  AND (u.user_expire IS NULL OR u.user_expire >= CURRENT_DATE)`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) MarkNotified(ctx context.Context, code string, tgUserID int64, at time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE user_subscriptions s
		SET last_notified_at = $3
		FROM approved_users u, testflightapps a
		WHERE s.approved_id = u.id AND s.tf_id = a.id
		  AND u.tg_user_id = $2 AND a.app_code = $1`, code, tgUserID, at)
	return err
}

type Approved struct {
	TgUserID int64
	Tier     string
	MaxApps  int
	Expire   *time.Time
	Follows  int
}

func (s *Store) ListApproved(ctx context.Context) ([]Approved, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.tg_user_id, u.user_tier, u.max_apps, u.user_expire,
		       (SELECT count(*) FROM user_subscriptions s WHERE s.approved_id = u.id)
		FROM approved_users u
		ORDER BY u.tg_user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Approved
	for rows.Next() {
		var u Approved
		if err := rows.Scan(&u.TgUserID, &u.Tier, &u.MaxApps, &u.Expire, &u.Follows); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) User(ctx context.Context, tgUserID int64) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, tg_user_id, user_tier, max_apps, user_expire
		FROM approved_users WHERE tg_user_id = $1`, tgUserID).
		Scan(&u.ID, &u.TgUserID, &u.Tier, &u.MaxApps, &u.Expire)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotApproved
	}
	return u, err
}

func (s *Store) Approve(ctx context.Context, tgUserID, adminID int64, tier string, maxApps int, expire *time.Time) error {
	if tier != "free" && tier != "vip" {
		return errors.New("invalid tier")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO approved_users (tg_user_id, tg_approved_by, user_tier, max_apps, user_expire)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tg_user_id) DO UPDATE
		SET user_tier = EXCLUDED.user_tier,
		    max_apps = EXCLUDED.max_apps,
		    user_expire = EXCLUDED.user_expire,
		    tg_approved_by = EXCLUDED.tg_approved_by`,
		tgUserID, adminID, tier, maxApps, expire)
	return err
}
