package checks

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/mzahan/go-seo-analyser/internal/page"
	"github.com/mzahan/go-seo-analyser/internal/report"
)

// Context is shared read-only input for checks (per run).
type Context struct {
	Seed *url.URL
}

// Check runs against one page snapshot.
type Check func(ctx *Context, s *page.Snapshot) []report.Finding

// All registered on-page checks.
var All = []Check{
	checkTitle,
	checkMetaDescription,
	checkH1AndHeadingLevels,
	checkCanonical,
	checkRobotsNoIndex,
	checkViewport,
	checkHTMLLang,
	checkImageAlt,
	checkReadability,
	checkHTTPStatus,
}

// RunAll executes every check on s.
func RunAll(ctx *Context, s *page.Snapshot) []report.Finding {
	if s == nil {
		return nil
	}
	if s.ParseError == "non-HTML response" {
		out := checkNonHTMLStatus(ctx, s)
		out = append(out, checkHTTPStatus(ctx, s)...)
		return out
	}
	var out []report.Finding
	for _, c := range All {
		out = append(out, c(ctx, s)...)
	}
	return out
}

func pageURL(s *page.Snapshot) string {
	return s.FinalURL
}

func hostName(u *url.URL) string {
	if u == nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func checkNonHTMLStatus(ctx *Context, s *page.Snapshot) []report.Finding {
	return []report.Finding{
		report.NewFinding(pageURL(s), report.CategorySearch, report.SeverityInfo, "NON_HTML",
			"Response is not HTML; limited on-page checks apply", map[string]string{
				"content_type": s.ContentType,
			}),
	}
}

func checkHTTPStatus(ctx *Context, s *page.Snapshot) []report.Finding {
	if s.StatusCode >= 200 && s.StatusCode < 300 {
		return nil
	}
	sev := report.SeverityWarn
	if s.StatusCode >= 400 {
		sev = report.SeverityFail
	}
	return []report.Finding{
		report.NewFinding(pageURL(s), report.CategorySearch, sev, "HTTP_STATUS",
			"Non-success HTTP status for this URL", map[string]string{
				"status": strconv.Itoa(s.StatusCode),
			}),
	}
}

func checkTitle(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	t := strings.TrimSpace(s.Title)
	if t == "" {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityFail, "TITLE_MISSING", "Document has no title", nil),
		}
	}
	var fs []report.Finding
	if len(t) < 15 {
		fs = append(fs, report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "TITLE_SHORT",
			"Title is very short", map[string]string{"length": strconv.Itoa(len(t))}))
	}
	if len(t) > 70 {
		fs = append(fs, report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "TITLE_LONG",
			"Title may be truncated in search results", map[string]string{"length": strconv.Itoa(len(t))}))
	}
	return fs
}

func checkMetaDescription(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	d := strings.TrimSpace(s.MetaDesc)
	if d == "" {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "META_DESCRIPTION_MISSING",
				"Meta description is missing", nil),
		}
	}
	l := len(d)
	if l < 50 {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "META_DESCRIPTION_SHORT",
				"Meta description is shorter than common recommendations", map[string]string{"length": strconv.Itoa(l)}),
		}
	}
	if l > 160 {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "META_DESCRIPTION_LONG",
				"Meta description may be truncated in snippets", map[string]string{"length": strconv.Itoa(l)}),
		}
	}
	return nil
}

func checkH1AndHeadingLevels(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	var h1s []string
	for _, h := range s.Headings {
		if h.Level == 1 {
			h1s = append(h1s, h.Text)
		}
	}
	var out []report.Finding
	switch len(h1s) {
	case 0:
		out = append(out, report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "H1_MISSING",
			"No H1 heading found", nil))
	case 1:
	default:
		out = append(out, report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "H1_MULTIPLE",
			"Multiple H1 elements found", map[string]string{"count": strconv.Itoa(len(h1s))}))
	}
	// Skip levels: track previous level in sequence
	prev := 0
	for _, h := range s.Headings {
		if prev != 0 && h.Level > prev+1 {
			out = append(out, report.NewFinding(u, report.CategorySearch, report.SeverityInfo, "HEADING_LEVEL_SKIP",
				"Heading level skips (e.g. after H1 an H3 appears)", map[string]string{
					"from": strconv.Itoa(prev),
					"to":   strconv.Itoa(h.Level),
				}))
			break
		}
		if h.Level > 0 {
			prev = h.Level
		}
	}
	return out
}

func checkCanonical(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	if strings.TrimSpace(s.Canonical) == "" {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityInfo, "CANONICAL_MISSING",
				"No canonical link rel found", nil),
		}
	}
	cu, err := url.Parse(s.Canonical)
	if err != nil || ctx.Seed == nil {
		return nil
	}
	if hostName(cu) != "" && hostName(cu) != hostName(ctx.Seed) {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "CANONICAL_OFF_HOST",
				"Canonical URL points to a different host than the crawled URL", map[string]string{
					"canonical": s.Canonical,
				}),
		}
	}
	return nil
}

func combinedRobots(s *page.Snapshot) string {
	return strings.ToLower(s.RobotsMeta + " " + s.XRobotsTag)
}

func checkRobotsNoIndex(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	r := combinedRobots(s)
	if strings.Contains(r, "noindex") {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "NOINDEX_DIRECTIVE",
				"noindex is present; page may be excluded from search indexes", map[string]string{
					"directives": strings.TrimSpace(s.RobotsMeta + " | " + s.XRobotsTag),
				}),
		}
	}
	if strings.Contains(r, "nofollow") {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityInfo, "NOFOLLOW_DIRECTIVE",
				"nofollow directive present on meta or X-Robots-Tag", nil),
		}
	}
	return nil
}

func checkViewport(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	if strings.TrimSpace(s.Viewport) == "" {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "VIEWPORT_MISSING",
				"Viewport meta tag is missing (important for mobile indexing)", nil),
		}
	}
	return nil
}

func checkHTMLLang(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	if strings.TrimSpace(s.Lang) == "" {
		return []report.Finding{
			report.NewFinding(u, report.CategorySearch, report.SeverityInfo, "HTML_LANG_MISSING",
				"html lang attribute is missing", nil),
		}
	}
	return nil
}

func checkImageAlt(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	var missing int
	var examples []string
	for _, im := range s.Images {
		if im.HasAlt {
			continue
		}
		missing++
		if len(examples) < 5 && im.Src != nil {
			examples = append(examples, im.Src.String())
		}
	}
	if missing == 0 {
		return nil
	}
	details := map[string]string{"count": strconv.Itoa(missing)}
	if len(examples) > 0 {
		details["examples"] = strings.Join(examples, ", ")
	}
	return []report.Finding{
		report.NewFinding(u, report.CategorySearch, report.SeverityWarn, "IMG_ALT_MISSING",
			"One or more images lack alt text", details),
	}
}

func checkReadability(ctx *Context, s *page.Snapshot) []report.Finding {
	u := pageURL(s)
	if s.PlainTextWords > 0 && s.PlainTextWords < 120 {
		return []report.Finding{
			report.NewFinding(u, report.CategoryAI, report.SeverityWarn, "CONTENT_THIN",
				"Very little readable text; AI summarizers may have little to work with", map[string]string{
					"word_count": strconv.Itoa(s.PlainTextWords),
				}),
		}
	}
	return nil
}
