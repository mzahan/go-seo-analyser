package fetch

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const defaultMaxBodyBytes = 2 << 20 // 2 MiB

// Result is the outcome of fetching one URL.
type Result struct {
	FinalURL      *url.URL
	StatusCode    int
	ContentType   string
	Body          []byte
	Truncated     bool
	RedirectCount int
	XRobotsTag    string
	Err           error
}

// Options configure HTTP behavior.
type Options struct {
	Timeout      int // seconds
	UserAgent    string
	MaxBodyBytes int64
	MaxRedirects int
}

// Get performs a GET with limits and returns body bytes for HTML parsing.
func Get(client *http.Client, rawURL string, opt Options) Result {
	if opt.MaxBodyBytes <= 0 {
		opt.MaxBodyBytes = defaultMaxBodyBytes
	}
	if opt.UserAgent == "" {
		opt.UserAgent = "go-seo-analyser/0.1 (+https://github.com/mzahan/go-seo-analyser)"
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return Result{Err: fmt.Errorf("parse url: %w", err)}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Result{Err: fmt.Errorf("only http/https URLs supported")}
	}

	redirects := 0
	maxRed := opt.MaxRedirects
	if maxRed <= 0 {
		maxRed = 10
	}

	// Clone client with CheckRedirect counter
	c := *client
	prev := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		redirects = len(via)
		if redirects >= maxRed {
			return fmt.Errorf("stopped after %d redirects", maxRed)
		}
		if prev != nil {
			return prev(req, via)
		}
		return nil
	}

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return Result{Err: err}
	}
	req.Header.Set("User-Agent", opt.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")

	resp, err := c.Do(req)
	if err != nil {
		return Result{Err: err}
	}
	defer resp.Body.Close()

	final := resp.Request.URL
	xRobots := strings.Join(resp.Header.Values("X-Robots-Tag"), ", ")

	ct := resp.Header.Get("Content-Type")
	lim := resp.Body
	if opt.MaxBodyBytes > 0 {
		lim = io.NopCloser(io.LimitReader(resp.Body, opt.MaxBodyBytes+1))
	}
	body, err := io.ReadAll(lim)
	if err != nil {
		return Result{Err: err}
	}

	trunc := int64(len(body)) > opt.MaxBodyBytes
	if trunc {
		body = body[:opt.MaxBodyBytes]
	}

	return Result{
		FinalURL:      final,
		StatusCode:    resp.StatusCode,
		ContentType:   ct,
		Body:          body,
		Truncated:     trunc,
		RedirectCount: redirects,
		XRobotsTag:    xRobots,
	}
}
