package tfpublic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const MaxPage = 2 << 20

var codePattern = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)

// ErrGone means Apple answered that this public beta no longer exists.
// A timeout or a 5xx response is not gone.
var ErrGone = errors.New("beta is gone")

// joinURL adds a unique nocache value so each check is a fresh request.
// The value is the last 8 digits of the current time in milliseconds.
func joinURL(code string, now time.Time) string {
	unique := now.UnixMilli() % 100_000_000
	return "https://testflight.apple.com/join/" + code + "?nocache=" + strconv.FormatInt(unique, 10)
}

// ValidCode reports whether code can be a public TestFlight join code.
func ValidCode(code string) bool {
	return codePattern.MatchString(code)
}

// CacheMaxAge reads max-age from a Cache-Control header. A missing or unusable
// value returns 0, so the caller keeps its own schedule.
func CacheMaxAge(value string) time.Duration {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if len(part) < 8 || !strings.EqualFold(part[:8], "max-age=") {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(part[8:]), 10, 32)
		if err != nil {
			return 0
		}
		return time.Duration(n) * time.Second
	}
	return 0
}

func RetryDelay(value string, now time.Time) time.Duration {
	if n, err := strconv.ParseUint(value, 10, 32); err == nil {
		return time.Duration(n) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil {
		if d := date.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

// Fetch loads one public join page. A non-200 response, a redirect, an oversized
// body, or an unrecognized page is an error. Status is never inferred from failure.
func Fetch(ctx context.Context, client *http.Client, code, userAgent string) (Page, time.Duration, error) {
	if !ValidCode(code) {
		return Page{}, 0, errors.New("invalid join code")
	}
	if strings.ContainsAny(userAgent, "\r\n") || userAgent == "" {
		return Page{}, 0, errors.New("invalid user agent")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, joinURL(code, time.Now()), nil)
	if err != nil {
		return Page{}, 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Accept", "text/html")
	res, err := client.Do(req)
	if err != nil {
		return Page{}, 0, errors.New("request failed or timed out")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		return Page{Status: "gone"}, 0, ErrGone
	}
	if res.StatusCode != http.StatusOK {
		return Page{}, RetryDelay(res.Header.Get("Retry-After"), time.Now()), fmt.Errorf("HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxPage+1))
	if err != nil || len(body) > MaxPage {
		return Page{}, 0, errors.New("incomplete or oversized response")
	}
	page, err := Parse(body)
	return page, 0, err
}

// Client is the shared public-page client. Redirects are not followed.
func Client() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			MaxIdleConns:        8,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}
