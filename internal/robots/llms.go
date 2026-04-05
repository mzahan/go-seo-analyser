package robots

import (
	"io"
	"net/http"
	"net/url"
)

// LLMSResult is the outcome of probing llms.txt locations.
type LLMSResult struct {
	RootURL         string
	RootStatus      int
	WellKnownURL    string
	WellKnownStatus int
	ErrRoot         error
	ErrWellKnown    error
}

// ProbeLLMs performs light GETs for /llms.txt and /.well-known/llms.txt.
func ProbeLLMs(client *http.Client, origin *url.URL, ua string) LLMSResult {
	var out LLMSResult
	base := &url.URL{Scheme: origin.Scheme, Host: origin.Host}

	try := func(path string) (string, int, error) {
		u := base.ResolveReference(&url.URL{Path: path})
		req, err := http.NewRequest(http.MethodGet, u.String(), nil)
		if err != nil {
			return u.String(), 0, err
		}
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		resp, err := client.Do(req)
		if err != nil {
			return u.String(), 0, err
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))
		return u.String(), resp.StatusCode, nil
	}

	s, code, err := try("/llms.txt")
	out.RootURL = s
	out.RootStatus = code
	out.ErrRoot = err

	s2, code2, err2 := try("/.well-known/llms.txt")
	out.WellKnownURL = s2
	out.WellKnownStatus = code2
	out.ErrWellKnown = err2

	return out
}
