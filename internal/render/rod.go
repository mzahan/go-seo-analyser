package render

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

var _ Renderer = (*Rod)(nil)

// Rod uses headless Chromium via go-rod.
type Rod struct {
	browser *rod.Browser
}

// NewRod launches a browser process and connects. Caller must Close().
func NewRod() (*Rod, error) {
	wsURL := launcher.New().
		Headless(true).
		NoSandbox(true).
		MustLaunch()
	browser := rod.New().ControlURL(wsURL).MustConnect()
	return &Rod{browser: browser}, nil
}

// Close shuts down the browser.
func (r *Rod) Close() error {
	if r == nil || r.browser == nil {
		return nil
	}
	return r.browser.Close()
}

// RenderHTML navigates to pageURL, waits for load, returns serialized DOM.
func (r *Rod) RenderHTML(ctx context.Context, pageURL string, opts Options) ([]byte, *url.URL, error) {
	if r == nil || r.browser == nil {
		return nil, nil, fmt.Errorf("render: nil browser")
	}
	max := opts.MaxHTMLBytes
	if max <= 0 {
		max = DefaultMaxHTML
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	page := r.browser.MustPage()
	defer func() { _ = page.Close() }()

	page = page.Context(ctx)

	if ua := opts.UserAgent; ua != "" {
		page = page.MustSetUserAgent(&proto.NetworkSetUserAgentOverride{UserAgent: ua})
	}

	if err := page.Navigate(pageURL); err != nil {
		return nil, nil, fmt.Errorf("navigate: %w", err)
	}
	if err := page.WaitLoad(); err != nil {
		return nil, nil, fmt.Errorf("wait load: %w", err)
	}
	if opts.WaitAfterLoad > 0 {
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(opts.WaitAfterLoad):
		}
	}

	info, err := page.Info()
	if err != nil {
		return nil, nil, fmt.Errorf("page info: %w", err)
	}
	final, err := url.Parse(info.URL)
	if err != nil {
		return nil, nil, fmt.Errorf("parse final url: %w", err)
	}

	html, err := page.HTML()
	if err != nil {
		return nil, nil, fmt.Errorf("html: %w", err)
	}
	b := []byte(html)
	if int64(len(b)) > max {
		b = b[:max]
	}
	return b, final, nil
}
