package report

import (
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// Category groups findings for search engines vs AI crawlers.
type Category string

const (
	CategorySearch Category = "search"
	CategoryAI     Category = "ai"
)

// Severity indicates how strongly a finding should be surfaced.
type Severity string

const (
	SeverityInfo Severity = "info"
	SeverityWarn Severity = "warn"
	SeverityFail Severity = "fail"
)

// Finding is one actionable SEO signal for a page or site.
type Finding struct {
	PageURL  string            `json:"page_url"`
	Category Category          `json:"category"`
	Severity Severity          `json:"severity"`
	Code     string            `json:"code"`
	Message  string            `json:"message"`
	Details  map[string]string `json:"details,omitempty"`
}

// NewFinding builds a finding.
func NewFinding(pageURL string, cat Category, sev Severity, code, message string, details map[string]string) Finding {
	return Finding{
		PageURL:  pageURL,
		Category: cat,
		Severity: sev,
		Code:     code,
		Message:  message,
		Details:  details,
	}
}

// Report is the top-level CLI output payload.
type Report struct {
	SeedURL       string    `json:"seed_url"`
	GeneratedAt   time.Time `json:"generated_at"`
	PagesAnalyzed int       `json:"pages_analyzed"`
	FetchFatal    string    `json:"fetch_fatal,omitempty"`
	Findings      []Finding `json:"findings"`
}

// WriteJSON writes the report as JSON to w.
func WriteJSON(w io.Writer, rep Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

// WriteText writes a human-readable report.
func WriteText(w io.Writer, rep Report) error {
	if rep.FetchFatal != "" {
		_, err := fmt.Fprintf(w, "error: %s\n", rep.FetchFatal)
		return err
	}
	_, err := fmt.Fprintf(w, "seed: %s\npages analyzed: %d\ngenerated: %s\n\n",
		rep.SeedURL, rep.PagesAnalyzed, rep.GeneratedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	byPage := make(map[string][]Finding)
	noPage := make([]Finding, 0)
	for _, f := range rep.Findings {
		if f.PageURL == "" {
			noPage = append(noPage, f)
			continue
		}
		byPage[f.PageURL] = append(byPage[f.PageURL], f)
	}
	for _, f := range noPage {
		if err := writeFindingLine(w, f); err != nil {
			return err
		}
	}
	if len(noPage) > 0 && len(byPage) > 0 {
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	urls := make([]string, 0, len(byPage))
	for u := range byPage {
		urls = append(urls, u)
	}
	for i := 0; i < len(urls); i++ {
		for j := i + 1; j < len(urls); j++ {
			if urls[j] < urls[i] {
				urls[i], urls[j] = urls[j], urls[i]
			}
		}
	}
	for _, u := range urls {
		if _, err := fmt.Fprintf(w, "## %s\n", u); err != nil {
			return err
		}
		for _, f := range byPage[u] {
			if err := writeFindingLine(w, f); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return nil
}

func writeFindingLine(w io.Writer, f Finding) error {
	_, err := fmt.Fprintf(w, "[%s/%s] %s: %s\n", f.Category, f.Severity, f.Code, f.Message)
	if err != nil || len(f.Details) == 0 {
		return err
	}
	for k, v := range f.Details {
		if _, err := fmt.Fprintf(w, "  %s: %s\n", k, v); err != nil {
			return err
		}
	}
	return nil
}
