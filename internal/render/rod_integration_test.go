//go:build integration

package render

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestRodRenderHTML_JSUpdatesTitle requires a local Chromium (Rod launcher).
func TestRodRenderHTML_JSUpdatesTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>before</title></head><body>
<script>document.title = 'after-js';</script>
</body></html>`))
	}))
	defer srv.Close()

	r, err := NewRod()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	ctx := context.Background()
	html, final, err := r.RenderHTML(ctx, srv.URL, Options{
		Timeout:       45 * time.Second,
		WaitAfterLoad: 200 * time.Millisecond,
		MaxHTMLBytes:  DefaultMaxHTML,
	})
	if err != nil {
		t.Fatal(err)
	}
	if final == nil || !strings.Contains(final.String(), "127.0.0.1") {
		t.Fatalf("final url: %v", final)
	}
	if !strings.Contains(string(html), "after-js") {
		t.Fatalf("expected rendered DOM to reflect JS-updated title; got snippet: %q", truncate(string(html), 400))
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
