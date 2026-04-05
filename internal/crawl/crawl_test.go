package crawl

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mzahan/go-seo-analyser/internal/fetch"
)

func TestBFS_sameHost(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>Home</title>
<meta name="description" content="` + strings.Repeat("x", 80) + `">
<meta name="viewport" content="width=device-width"></head><body>
<h1>Home</h1><a href="/two">two</a></body></html>`))
	})
	mux.HandleFunc("/two", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>Two</title>
<meta name="description" content="` + strings.Repeat("y", 80) + `">
<meta name="viewport" content="width=device-width"></head><body>
<h1>Two</h1></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	seed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := srv.Client()
	pages := BFS(client, seed, Config{
		MaxPages:  10,
		MaxDepth:  2,
		FetchOpts: fetch.Options{UserAgent: "test", MaxBodyBytes: 1 << 20},
	})
	if len(pages) != 2 {
		t.Fatalf("pages: %d", len(pages))
	}
	if pages[0].Snapshot == nil || pages[1].Snapshot == nil {
		t.Fatal("expected snapshots")
	}
	if pages[0].Snapshot.Title != "Home" || pages[1].Snapshot.Title != "Two" {
		t.Fatalf("titles %q %q", pages[0].Snapshot.Title, pages[1].Snapshot.Title)
	}
}
