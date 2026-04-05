package crawl

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/mzahan/go-seo-analyser/internal/fetch"
	"github.com/mzahan/go-seo-analyser/internal/page"
	"github.com/mzahan/go-seo-analyser/internal/parse"
	robloader "github.com/mzahan/go-seo-analyser/internal/robots"
)

// Config limits BFS crawling to the same registrable host as the seed.
type Config struct {
	MaxPages      int
	MaxDepth      int
	RespectRobots bool
	UserAgent     string
	FetchOpts     fetch.Options
	Robots        *robloader.Loader
}

// Page holds one crawled URL result.
type Page struct {
	URL        string
	Depth      int
	Skipped    bool
	SkipReason string
	Snapshot   *page.Snapshot
	FetchErr   error
}

func normalizeURL(u *url.URL) string {
	c := *u
	c.Fragment = ""
	c.Host = strings.ToLower(c.Host)
	return c.String()
}

// SameRegistrableHost reports whether child is same host as seed (case-insensitive).
func SameRegistrableHost(seed, other *url.URL) bool {
	return strings.EqualFold(hostOnly(seed), hostOnly(other))
}

func hostOnly(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.Hostname()
}

// BFS is phase-1 static crawling: HTTP GET, HTML parse, same-host link discovery
// (no JavaScript execution). Used alone when -render-js is off; with -render-js it
// only discovers URLs for the Rod render queue.
func BFS(client *http.Client, seed *url.URL, cfg Config) []Page {
	if cfg.MaxPages <= 0 {
		cfg.MaxPages = 20
	}
	if cfg.MaxDepth < 0 {
		cfg.MaxDepth = 2
	}
	seedNorm := normalizeURL(seed)
	type item struct {
		raw   string
		u     *url.URL
		depth int
	}
	queue := []item{{raw: seedNorm, u: seed, depth: 0}}
	seen := map[string]bool{seedNorm: true}
	var out []Page

	for len(queue) > 0 && len(out) < cfg.MaxPages {
		it := queue[0]
		queue = queue[1:]

		if cfg.RespectRobots && cfg.Robots != nil {
			h := it.u.Hostname()
			path := it.u.EscapedPath()
			if path == "" {
				path = "/"
			}
			ok, _, err := cfg.Robots.Allowed(h, path, "*")
			if err == nil && !ok {
				out = append(out, Page{
					URL:        it.raw,
					Depth:      it.depth,
					Skipped:    true,
					SkipReason: "disallowed by robots.txt for User-agent: *",
				})
				continue
			}
		}

		res := fetch.Get(client, it.raw, cfg.FetchOpts)
		p := Page{URL: it.raw, Depth: it.depth, FetchErr: res.Err}
		if res.Err != nil {
			out = append(out, p)
			continue
		}
		if res.FinalURL == nil {
			out = append(out, p)
			continue
		}
		if !SameRegistrableHost(seed, res.FinalURL) {
			p.Skipped = true
			p.SkipReason = "redirected off seed host"
			out = append(out, p)
			continue
		}

		ct := res.ContentType
		if !strings.Contains(strings.ToLower(ct), "text/html") && !strings.Contains(strings.ToLower(ct), "application/xhtml+xml") {
			snap := &page.Snapshot{
				FinalURL:      res.FinalURL.String(),
				StatusCode:    res.StatusCode,
				ContentType:   ct,
				ResponseBytes: int64(len(res.Body)),
				RedirectCount: res.RedirectCount,
				XRobotsTag:    res.XRobotsTag,
				ParseError:    "non-HTML response",
			}
			p.Snapshot = snap
			out = append(out, p)
			continue
		}

		snap, err := parse.HTML(res.Body, res.FinalURL, res.StatusCode, res.ContentType, int64(len(res.Body)), res.RedirectCount, res.XRobotsTag)
		if err != nil {
			if snap == nil {
				snap = &page.Snapshot{FinalURL: it.raw, ParseError: err.Error()}
			}
		}
		p.Snapshot = snap
		out = append(out, p)

		if it.depth >= cfg.MaxDepth {
			continue
		}
		if snap == nil {
			continue
		}
		for _, lk := range snap.Links {
			if lk.URL == nil || !SameRegistrableHost(seed, lk.URL) {
				continue
			}
			if strings.HasPrefix(strings.ToLower(lk.Rel), "nofollow") || strings.Contains(strings.ToLower(lk.Rel), "nofollow") {
				continue
			}
			norm := normalizeURL(lk.URL)
			if seen[norm] {
				continue
			}
			seen[norm] = true
			next, err := url.Parse(norm)
			if err != nil {
				continue
			}
			queue = append(queue, item{raw: norm, u: next, depth: it.depth + 1})
		}
	}

	return out
}
