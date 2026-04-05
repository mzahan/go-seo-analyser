package parse

import (
	"bytes"
	"net/url"
	"strings"
	"unicode"

	"github.com/mzahan/go-seo-analyser/internal/page"

	"golang.org/x/net/html"
)

// HTML builds a page snapshot from raw HTML and fetch metadata.
func HTML(
	body []byte,
	final *url.URL,
	status int,
	contentType string,
	responseBytes int64,
	redirectCount int,
	xRobots string,
) (*page.Snapshot, error) {
	s := &page.Snapshot{
		FinalURL:      final.String(),
		StatusCode:    status,
		ContentType:   contentType,
		ResponseBytes: responseBytes,
		RedirectCount: redirectCount,
		XRobotsTag:    xRobots,
	}

	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		s.ParseError = err.Error()
		return s, err
	}

	base := final
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			switch tag {
			case "html":
				if s.Lang == "" {
					s.Lang = strings.TrimSpace(attr(n, "lang"))
				}
			case "title":
				if s.Title == "" && n.FirstChild != nil {
					s.Title = strings.TrimSpace(strings.ReplaceAll(textContent(n), "\n", " "))
				}
			case "meta":
				name := strings.ToLower(attr(n, "name"))
				prop := strings.ToLower(attr(n, "property"))
				httpEquiv := strings.ToLower(attr(n, "http-equiv"))
				content := attr(n, "content")
				switch {
				case name == "description" && s.MetaDesc == "":
					s.MetaDesc = strings.TrimSpace(content)
				case name == "robots" && s.RobotsMeta == "":
					s.RobotsMeta = strings.TrimSpace(strings.ToLower(content))
				case name == "viewport" && s.Viewport == "":
					s.Viewport = strings.TrimSpace(content)
				case httpEquiv == "x-robots-tag" && s.RobotsMeta == "":
					s.RobotsMeta = strings.TrimSpace(strings.ToLower(content))
				case prop == "og:title" && s.Title == "":
					s.Title = strings.TrimSpace(content)
				case prop == "og:description" && s.MetaDesc == "":
					s.MetaDesc = strings.TrimSpace(content)
				}
			case "link":
				rel := strings.ToLower(strings.TrimSpace(attr(n, "rel")))
				if strings.Contains(rel, "canonical") {
					href := attr(n, "href")
					if href != "" && s.Canonical == "" {
						u, err := final.Parse(href)
						if err == nil {
							s.Canonical = u.String()
						}
					}
				}
			case "base":
				href := attr(n, "href")
				if href != "" {
					if u, err := base.Parse(href); err == nil {
						base = u
					}
				}
			case "h1", "h2", "h3", "h4", "h5", "h6":
				l := headingLevel(tag)
				txt := strings.TrimSpace(strings.ReplaceAll(textContent(n), "\n", " "))
				if txt != "" {
					s.Headings = append(s.Headings, page.Heading{Level: l, Text: txt})
				}
			case "a":
				href := attr(n, "href")
				if href == "" || strings.HasPrefix(strings.TrimSpace(href), "#") {
					break
				}
				u, err := base.Parse(href)
				if err == nil && u.Scheme != "" {
					s.Links = append(s.Links, page.Link{
						URL: u,
						Rel: strings.ToLower(strings.TrimSpace(attr(n, "rel"))),
					})
				}
			case "img":
				src := attr(n, "src")
				if src == "" {
					break
				}
				u, err := base.Parse(src)
				if err != nil {
					break
				}
				alt := attr(n, "alt")
				s.Images = append(s.Images, page.Image{
					Src:    u,
					Alt:    alt,
					HasAlt: attrPresent(n, "alt"),
				})
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	s.PlainTextWords = countWords(stripTagsText(doc))
	return s, nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func attrPresent(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return true
		}
	}
	return false
}

func headingLevel(tag string) int {
	switch tag {
	case "h1":
		return 1
	case "h2":
		return 2
	case "h3":
		return 3
	case "h4":
		return 4
	case "h5":
		return 5
	case "h6":
		return 6
	default:
		return 0
	}
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c)
	}
	return b.String()
}

func stripTagsText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteRune(' ')
		}
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "noscript":
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func countWords(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	inWord := false
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			if !inWord {
				inWord = true
				n++
			}
		} else {
			inWord = false
		}
	}
	return n
}
