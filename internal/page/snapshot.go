package page

import "net/url"

// Link is an anchor href resolved against the document URL.
type Link struct {
	URL *url.URL
	Rel string
}

// Image is an img element with resolved src.
type Image struct {
	Src    *url.URL
	Alt    string
	HasAlt bool
}

// Heading is a heading level and trimmed text.
type Heading struct {
	Level int
	Text  string
}

// Snapshot is the parsed view of one fetched HTML document for checks.
type Snapshot struct {
	FinalURL      string
	StatusCode    int
	ContentType   string
	ResponseBytes int64
	RedirectCount int
	XRobotsTag    string

	Title      string
	MetaDesc   string
	Canonical  string
	RobotsMeta string
	Viewport   string
	Lang       string

	Headings []Heading
	Links    []Link
	Images   []Image

	PlainTextWords int
	ParseError     string

	// Rendered is true when HTML was produced by headless JS rendering (Rod).
	Rendered bool
}
