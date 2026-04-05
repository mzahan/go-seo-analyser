package checks

import (
	"net/url"
	"testing"

	"github.com/mzahan/go-seo-analyser/internal/page"
	"github.com/mzahan/go-seo-analyser/internal/report"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestRunAll_titleMissing(t *testing.T) {
	ctx := &Context{Seed: mustURL(t, "https://example.com/")}
	s := &page.Snapshot{FinalURL: "https://example.com/", StatusCode: 200}
	fs := RunAll(ctx, s)
	found := false
	for _, f := range fs {
		if f.Code == "TITLE_MISSING" {
			found = true
			if f.Severity != report.SeverityFail {
				t.Fatalf("severity: %s", f.Severity)
			}
		}
	}
	if !found {
		t.Fatal("expected TITLE_MISSING")
	}
}

func TestRunAll_noindex(t *testing.T) {
	ctx := &Context{Seed: mustURL(t, "https://example.com/a")}
	s := &page.Snapshot{
		FinalURL:       "https://example.com/a",
		StatusCode:     200,
		Title:          "Hello world example title here",
		MetaDesc:       stringsOfLen(120),
		RobotsMeta:     "noindex, nofollow",
		Viewport:       "width=device-width",
		Lang:           "en",
		Headings:       []page.Heading{{Level: 1, Text: "Hi"}},
		PlainTextWords: 200,
	}
	out := RunAll(ctx, s)
	var noindex bool
	for _, f := range out {
		if f.Code == "NOINDEX_DIRECTIVE" {
			noindex = true
		}
	}
	if !noindex {
		t.Fatalf("expected NOINDEX_DIRECTIVE, got %#v", out)
	}
}

func TestRunAll_nonHTMLLimited(t *testing.T) {
	ctx := &Context{Seed: mustURL(t, "https://example.com/f")}
	s := &page.Snapshot{
		FinalURL:    "https://example.com/f",
		StatusCode:  200,
		ContentType: "application/pdf",
		ParseError:  "non-HTML response",
	}
	out := RunAll(ctx, s)
	if len(out) < 1 {
		t.Fatal("expected at least NON_HTML")
	}
	if out[0].Code != "NON_HTML" {
		t.Fatalf("first code: %s", out[0].Code)
	}
}

func TestHeadingSkip(t *testing.T) {
	ctx := &Context{Seed: mustURL(t, "https://example.com/")}
	s := &page.Snapshot{
		FinalURL:   "https://example.com/",
		StatusCode: 200,
		Title:      "Titled page with enough chars",
		MetaDesc:   stringsOfLen(80),
		Headings: []page.Heading{
			{Level: 1, Text: "One"},
			{Level: 3, Text: "Three"},
		},
		Viewport:       "w",
		Lang:           "en",
		PlainTextWords: 200,
	}
	out := RunAll(ctx, s)
	var skip bool
	for _, f := range out {
		if f.Code == "HEADING_LEVEL_SKIP" {
			skip = true
		}
	}
	if !skip {
		t.Fatal("expected HEADING_LEVEL_SKIP")
	}
}

func stringsOfLen(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz "
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[i%len(alphabet)]
	}
	return string(b)
}
