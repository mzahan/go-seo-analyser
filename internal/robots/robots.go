package robots

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/temoto/robotstxt"
)

// Loader fetches and caches robots.txt per host.
type Loader struct {
	Client  *http.Client
	UA      string
	MaxBody int64
	// Scheme is used for robots.txt URL (http or https); default https.
	Scheme string

	mu    sync.Mutex
	cache map[string]*entry
}

type entry struct {
	data   *robotstxt.RobotsData
	status int
	err    error
}

func (l *Loader) getEntry(host string) *entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cache == nil {
		l.cache = make(map[string]*entry)
	}
	if e, ok := l.cache[host]; ok {
		return e
	}
	e := l.fetch(host)
	l.cache[host] = e
	return e
}

// Data returns parsed robots rules for host (e.g. example.com:443 not included — use host only).
func (l *Loader) Data(host string) (*robotstxt.RobotsData, int, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	e := l.getEntry(host)
	return e.data, e.status, e.err
}

func (l *Loader) fetch(host string) *entry {
	e := &entry{}
	scheme := strings.ToLower(strings.TrimSpace(l.Scheme))
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	raw := &url.URL{Scheme: scheme, Host: host, Path: "/robots.txt"}
	req, err := http.NewRequest(http.MethodGet, raw.String(), nil)
	if err != nil {
		e.err = err
		return e
	}
	if l.UA != "" {
		req.Header.Set("User-Agent", l.UA)
	}
	resp, err := l.Client.Do(req)
	if err != nil {
		e.err = err
		return e
	}
	defer resp.Body.Close()

	max := l.MaxBody
	if max <= 0 {
		max = 256 << 10
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		e.err = err
		e.status = resp.StatusCode
		return e
	}
	if int64(len(body)) > max {
		body = body[:max]
	}
	e.status = resp.StatusCode
	data, err := robotstxt.FromStatusAndBytes(resp.StatusCode, body)
	if err != nil {
		e.err = fmt.Errorf("parse robots.txt: %w", err)
		return e
	}
	e.data = data
	return e
}

// Allowed reports whether path is allowed for agent (e.g. "*", "GPTBot").
func (l *Loader) Allowed(host, path, agent string) (bool, int, error) {
	data, status, err := l.Data(host)
	if err != nil || data == nil {
		// No usable rules: be conservative and allow when we couldn't load.
		return true, status, err
	}
	return data.TestAgent(path, agent), status, nil
}

// DefaultLoader builds a loader with a short-lived client per call site can override.
func DefaultLoader(ua string, timeout time.Duration) *Loader {
	return &Loader{
		Client: &http.Client{Timeout: timeout},
		UA:     ua,
	}
}
