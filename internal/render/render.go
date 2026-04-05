package render

import (
	"context"
	"net/url"
	"time"
)

// Options tune headless rendering.
type Options struct {
	Timeout       time.Duration // hard cap for navigate + wait + HTML
	WaitAfterLoad time.Duration // extra sleep after window.onload (SPA hydration)
	MaxHTMLBytes  int64
	UserAgent     string
}

// Renderer loads documents with JavaScript executed (headless browser).
type Renderer interface {
	RenderHTML(ctx context.Context, pageURL string, opts Options) (html []byte, final *url.URL, err error)
	Close() error
}

// DefaultMaxHTML is the cap on returned HTML bytes before parsing.
const DefaultMaxHTML = 2 << 20
