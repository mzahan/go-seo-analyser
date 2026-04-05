package app

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mzahan/go-seo-analyser/internal/checks"
	"github.com/mzahan/go-seo-analyser/internal/crawl"
	"github.com/mzahan/go-seo-analyser/internal/fetch"
	"github.com/mzahan/go-seo-analyser/internal/page"
	"github.com/mzahan/go-seo-analyser/internal/parse"
	"github.com/mzahan/go-seo-analyser/internal/render"
	"github.com/mzahan/go-seo-analyser/internal/report"
	robloader "github.com/mzahan/go-seo-analyser/internal/robots"
)

// Config drives one analyzer run.
type Config struct {
	SeedURL       string
	Crawl         bool
	MaxPages      int
	MaxDepth      int
	Timeout       int
	UserAgent     string
	JSON          bool
	RespectRobots bool

	// RenderJS enables phase-2 Rod rendering for URLs (all discovered in crawl, or seed only).
	RenderJS      bool
	RenderWorkers int
	RenderTimeout int // seconds per page render
	RenderWaitMs  int // milliseconds after window.onload
}

var defaultBotAgents = []string{"*", "GPTBot", "ClaudeBot", "Google-Extended"}

// Run executes the analyzer and returns a report. Usage errors return err;
// recoverable failures are expressed as findings or FetchFatal.
func Run(cfg Config) (rep report.Report, err error) {
	rep.GeneratedAt = time.Now().UTC()
	rep.SeedURL = strings.TrimSpace(cfg.SeedURL)
	if rep.SeedURL == "" {
		return rep, fmt.Errorf("usage: pass a URL as the first argument")
	}
	seed, perr := url.Parse(rep.SeedURL)
	if perr != nil || seed.Scheme == "" || seed.Host == "" {
		return rep, fmt.Errorf("invalid URL: %q", rep.SeedURL)
	}
	if seed.Scheme != "http" && seed.Scheme != "https" {
		return rep, fmt.Errorf("only http/https URLs are supported")
	}

	timeout := time.Duration(cfg.Timeout) * time.Second
	if cfg.Timeout <= 0 {
		timeout = 30 * time.Second
	}
	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = "go-seo-analyser/0.1 (+https://github.com/mzahan/go-seo-analyser)"
	}

	client := &http.Client{Timeout: timeout}
	rob := robloader.DefaultLoader(ua, minDuration(timeout, 10*time.Second))
	rob.Scheme = seed.Scheme
	rob.MaxBody = 512 * 1024

	fetchOpts := fetch.Options{
		Timeout:      cfg.Timeout,
		UserAgent:    ua,
		MaxBodyBytes: 2 * 1024 * 1024,
		MaxRedirects: 10,
	}

	chkCtx := &checks.Context{Seed: seed}
	findings := append([]report.Finding(nil), siteRobotsFindings(seed, rob)...)
	findings = append(findings, siteLLMsFindings(client, seed, ua)...)

	if cfg.RespectRobots {
		p := pathForRobots(seed)
		ok, _, e := rob.Allowed(seed.Hostname(), p, "*")
		if e == nil && !ok {
			rep.PagesAnalyzed = 0
			findings = append(findings, report.NewFinding(
				seed.String(), report.CategoryAI, report.SeverityWarn, "CRAWL_DISALLOWED_ROBOTS",
				"URL is disallowed for User-agent: * in robots.txt (fetch skipped)", map[string]string{
					"path": p,
				}))
			rep.Findings = sortFindingsCopy(findings)
			return rep, nil
		}
	}

	if cfg.RenderJS {
		return runRenderJS(cfg, &rep, seed, client, rob, fetchOpts, chkCtx, findings)
	}

	return runStaticOnly(cfg, &rep, seed, client, rob, fetchOpts, chkCtx, findings)
}

func runStaticOnly(cfg Config, rep *report.Report, seed *url.URL, client *http.Client, rob *robloader.Loader, fetchOpts fetch.Options, chkCtx *checks.Context, findings []report.Finding) (report.Report, error) {
	var pages []crawl.Page
	if cfg.Crawl {
		pages = crawl.BFS(client, seed, crawl.Config{
			MaxPages:      cfg.MaxPages,
			MaxDepth:      cfg.MaxDepth,
			RespectRobots: cfg.RespectRobots,
			UserAgent:     strings.TrimSpace(cfg.UserAgent),
			FetchOpts:     fetchOpts,
			Robots:        rob,
		})
	} else {
		p, fatal := fetchSingle(client, seed.String(), fetchOpts)
		if fatal != "" {
			rep.FetchFatal = fatal
			rep.Findings = sortFindingsCopy(findings)
			return *rep, nil
		}
		pages = []crawl.Page{p}
	}

	rep.PagesAnalyzed = len(pages)
	titleURLs := make(map[string][]string)

	for _, p := range pages {
		if p.Skipped {
			findings = append(findings, report.NewFinding(
				p.URL, report.CategoryAI, report.SeverityInfo, "CRAWL_SKIPPED",
				p.SkipReason, nil))
			continue
		}
		if p.FetchErr != nil {
			findings = append(findings, report.NewFinding(
				p.URL, report.CategorySearch, report.SeverityFail, "FETCH_FAILED",
				p.FetchErr.Error(), nil))
			continue
		}
		if p.Snapshot == nil {
			continue
		}
		if t := strings.TrimSpace(p.Snapshot.Title); t != "" {
			titleURLs[t] = append(titleURLs[t], p.Snapshot.FinalURL)
		}
		findings = append(findings, checks.RunAll(chkCtx, p.Snapshot)...)
	}

	if cfg.Crawl && len(pages) > 1 {
		for title, urls := range titleURLs {
			if len(urls) < 2 {
				continue
			}
			findings = append(findings, report.NewFinding(
				"", report.CategorySearch, report.SeverityWarn, "TITLE_DUPLICATE",
				"Same title on multiple crawled pages", map[string]string{
					"title": title,
					"urls":  strings.Join(urls, " | "),
				}))
		}
	}

	rep.Findings = sortFindingsCopy(findings)
	return *rep, nil
}

func runRenderJS(cfg Config, rep *report.Report, seed *url.URL, client *http.Client, rob *robloader.Loader, fetchOpts fetch.Options, chkCtx *checks.Context, findings []report.Finding) (report.Report, error) {
	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = "go-seo-analyser/0.1 (+https://github.com/mzahan/go-seo-analyser)"
	}

	rdr, err := render.NewRod()
	if err != nil {
		rep.FetchFatal = fmt.Sprintf("launch headless browser: %v", err)
		rep.Findings = sortFindingsCopy(findings)
		return *rep, nil
	}
	defer func() { _ = rdr.Close() }()

	findings = append(findings, report.NewFinding("", report.CategoryAI, report.SeverityInfo, "RENDER_JS_USED",
		"JavaScript rendering via Rod is enabled; on-page checks use the rendered DOM", nil))

	var urls []string
	var staticAnalyzed int

	if cfg.Crawl {
		pages := crawl.BFS(client, seed, crawl.Config{
			MaxPages:      cfg.MaxPages,
			MaxDepth:      cfg.MaxDepth,
			RespectRobots: cfg.RespectRobots,
			UserAgent:     ua,
			FetchOpts:     fetchOpts,
			Robots:        rob,
		})
		var extra []report.Finding
		urls, extra, staticAnalyzed = collectStaticPhaseFindingsAndJobs(pages, chkCtx)
		findings = append(findings, extra...)
	} else {
		urls = []string{seed.String()}
	}

	ro := render.Options{
		Timeout:       time.Duration(cfg.RenderTimeout) * time.Second,
		WaitAfterLoad: time.Duration(cfg.RenderWaitMs) * time.Millisecond,
		MaxHTMLBytes:  render.DefaultMaxHTML,
		UserAgent:     ua,
	}
	if ro.Timeout <= 0 {
		ro.Timeout = 30 * time.Second
	}
	if ro.WaitAfterLoad <= 0 {
		ro.WaitAfterLoad = 500 * time.Millisecond
	}

	workers := cfg.RenderWorkers
	if workers < 1 {
		workers = 3
	}

	titleURLs := make(map[string][]string)
	var mu sync.Mutex
	var analyzed int = staticAnalyzed
	var wg sync.WaitGroup

	jobCh := make(chan string, max(len(urls), 1))
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for jobURL := range jobCh {
				ctx, cancel := context.WithTimeout(context.Background(), ro.Timeout)
				body, finalURL, rerr := rdr.RenderHTML(ctx, jobURL, ro)
				cancel()
				if rerr != nil {
					mu.Lock()
					findings = append(findings, report.NewFinding(
						jobURL, report.CategorySearch, report.SeverityFail, "RENDER_FAILED",
						rerr.Error(), nil))
					mu.Unlock()
					continue
				}
				snap, perr := parse.HTML(body, finalURL, http.StatusOK, "text/html; charset=utf-8", int64(len(body)), 0, "")
				if snap != nil {
					snap.Rendered = true
				}
				if perr != nil && snap != nil && snap.ParseError == "" {
					snap.ParseError = perr.Error()
				}
				fs := checks.RunAll(chkCtx, snap)
				mu.Lock()
				analyzed++
				findings = append(findings, fs...)
				if snap != nil {
					if t := strings.TrimSpace(snap.Title); t != "" {
						titleURLs[t] = append(titleURLs[t], snap.FinalURL)
					}
				}
				mu.Unlock()
			}
		}()
	}

	for _, u := range urls {
		jobCh <- u
	}
	close(jobCh)
	wg.Wait()

	if cfg.Crawl && len(urls) > 1 {
		for title, uu := range titleURLs {
			if len(uu) < 2 {
				continue
			}
			findings = append(findings, report.NewFinding(
				"", report.CategorySearch, report.SeverityWarn, "TITLE_DUPLICATE",
				"Same title on multiple crawled pages", map[string]string{
					"title": title,
					"urls":  strings.Join(uu, " | "),
				}))
		}
	}

	rep.PagesAnalyzed = analyzed
	rep.Findings = sortFindingsCopy(findings)
	return *rep, nil
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func collectStaticPhaseFindingsAndJobs(pages []crawl.Page, chkCtx *checks.Context) (urls []string, findings []report.Finding, staticAnalyzed int) {
	for _, p := range pages {
		if p.Skipped {
			findings = append(findings, report.NewFinding(
				p.URL, report.CategoryAI, report.SeverityInfo, "CRAWL_SKIPPED",
				p.SkipReason, nil))
			continue
		}
		if p.FetchErr != nil {
			findings = append(findings, report.NewFinding(
				p.URL, report.CategorySearch, report.SeverityFail, "FETCH_FAILED",
				p.FetchErr.Error(), nil))
			continue
		}
		if p.Snapshot == nil {
			continue
		}
		if p.Snapshot.ParseError == "non-HTML response" {
			findings = append(findings, checks.RunAll(chkCtx, p.Snapshot)...)
			staticAnalyzed++
			continue
		}
		urls = append(urls, p.Snapshot.FinalURL)
	}
	return urls, findings, staticAnalyzed
}

func sortFindingsCopy(fs []report.Finding) []report.Finding {
	out := append([]report.Finding(nil), fs...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].PageURL, out[j].PageURL
		if a != b {
			return a < b
		}
		return out[i].Code < out[j].Code
	})
	return out
}

func fetchSingle(client *http.Client, raw string, fo fetch.Options) (crawl.Page, string) {
	res := fetch.Get(client, raw, fo)
	if res.Err != nil {
		return crawl.Page{URL: raw, FetchErr: res.Err}, res.Err.Error()
	}
	if res.FinalURL == nil {
		return crawl.Page{URL: raw}, "no final URL after fetch"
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
		return crawl.Page{URL: raw, Snapshot: snap}, ""
	}
	snap, err := parse.HTML(res.Body, res.FinalURL, res.StatusCode, res.ContentType, int64(len(res.Body)), res.RedirectCount, res.XRobotsTag)
	if err != nil && snap != nil && snap.ParseError == "" {
		snap.ParseError = err.Error()
	}
	return crawl.Page{URL: raw, Snapshot: snap}, ""
}

func pathForRobots(u *url.URL) string {
	if u == nil {
		return "/"
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		return path + "?" + u.RawQuery
	}
	return path
}

func siteRobotsFindings(seed *url.URL, rob *robloader.Loader) []report.Finding {
	host := seed.Hostname()
	data, status, err := rob.Data(host)
	if err != nil {
		return []report.Finding{
			report.NewFinding("", report.CategoryAI, report.SeverityInfo, "ROBOTS_TXT_ERROR",
				"Could not load or parse robots.txt", map[string]string{"error": err.Error()}),
		}
	}
	var out []report.Finding
	switch {
	case status == http.StatusNotFound:
		out = append(out, report.NewFinding("", report.CategoryAI, report.SeverityInfo, "ROBOTS_TXT_MISSING",
			"robots.txt returned 404", nil))
		return out
	case status != http.StatusOK:
		out = append(out, report.NewFinding("", report.CategoryAI, report.SeverityInfo, "ROBOTS_TXT_STATUS",
			"robots.txt returned a non-200 status", map[string]string{"status": fmt.Sprintf("%d", status)}))
		if data == nil {
			return out
		}
	default:
		out = append(out, report.NewFinding("", report.CategoryAI, report.SeverityInfo, "ROBOTS_TXT_OK",
			"robots.txt fetched successfully", map[string]string{"status": fmt.Sprintf("%d", status)}))
	}
	if data == nil {
		return out
	}
	paths := []string{"/"}
	p := pathForRobots(seed)
	if p != "/" {
		paths = append(paths, p)
	}
	for _, agent := range defaultBotAgents {
		for _, path := range paths {
			if !data.TestAgent(path, agent) {
				out = append(out, report.NewFinding("", report.CategoryAI, report.SeverityWarn, "ROBOTS_DISALLOW_PATH",
					"robots.txt disallows this path for an agent", map[string]string{
						"agent": agent,
						"path":  path,
					}))
			}
		}
	}
	return out
}

func siteLLMsFindings(client *http.Client, seed *url.URL, ua string) []report.Finding {
	r := robloader.ProbeLLMs(client, seed, ua)
	var out []report.Finding
	if r.RootStatus == http.StatusOK || r.WellKnownStatus == http.StatusOK {
		msg := "llms.txt is reachable"
		var detail string
		if r.RootStatus == http.StatusOK {
			detail = r.RootURL
		} else {
			detail = r.WellKnownURL
		}
		out = append(out, report.NewFinding("", report.CategoryAI, report.SeverityInfo, "LLMS_TXT_PRESENT",
			msg, map[string]string{"url": detail}))
		return out
	}
	if r.ErrRoot != nil && r.ErrWellKnown != nil {
		details := map[string]string{"root_error": r.ErrRoot.Error()}
		if r.ErrWellKnown != nil {
			details["well_known_error"] = r.ErrWellKnown.Error()
		}
		return append(out, report.NewFinding("", report.CategoryAI, report.SeverityWarn, "LLMS_TXT_PROBE_ERROR",
			"Failed to probe llms.txt locations", details))
	}
	out = append(out, report.NewFinding("", report.CategoryAI, report.SeverityInfo, "LLMS_TXT_ABSENT",
		"No llms.txt at /llms.txt or /.well-known/llms.txt (non-200)", map[string]string{
			"root_status":       fmt.Sprintf("%d", r.RootStatus),
			"well_known_status": fmt.Sprintf("%d", r.WellKnownStatus),
		}))
	return out
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
