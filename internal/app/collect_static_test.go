package app

import (
	"net/url"
	"testing"

	"github.com/mzahan/go-seo-analyser/internal/checks"
	"github.com/mzahan/go-seo-analyser/internal/crawl"
	"github.com/mzahan/go-seo-analyser/internal/page"
)

func TestCollectStaticPhaseFindingsAndJobs_skipsNonHTML(t *testing.T) {
	u, _ := url.Parse("https://example.com/x.pdf")
	pages := []crawl.Page{{
		URL: "https://example.com/x.pdf",
		Snapshot: &page.Snapshot{
			FinalURL:    "https://example.com/x.pdf",
			StatusCode:  200,
			ContentType: "application/pdf",
			ParseError:  "non-HTML response",
		},
	}}
	chk := &checks.Context{Seed: u}
	urls, findings, n := collectStaticPhaseFindingsAndJobs(pages, chk)
	if len(urls) != 0 {
		t.Fatalf("urls: %v", urls)
	}
	if n != 1 {
		t.Fatalf("static analyzed: %d", n)
	}
	if len(findings) < 1 {
		t.Fatal("expected non-HTML findings")
	}
}

func TestCollectStaticPhaseFindingsAndJobs_enqueuesHTML(t *testing.T) {
	u, _ := url.Parse("https://example.com/")
	pages := []crawl.Page{{
		URL: "https://example.com/",
		Snapshot: &page.Snapshot{
			FinalURL: "https://example.com/",
		},
	}}
	chk := &checks.Context{Seed: u}
	urls, _, _ := collectStaticPhaseFindingsAndJobs(pages, chk)
	if len(urls) != 1 || urls[0] != "https://example.com/" {
		t.Fatalf("urls: %v", urls)
	}
}
