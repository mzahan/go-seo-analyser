package fetch

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGet_followsRedirect(t *testing.T) {
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><head><title>x</title></head><body></body></html>"))
	}))
	defer final.Close()

	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL, http.StatusFound)
	}))
	defer first.Close()

	client := first.Client()
	res := Get(client, first.URL, Options{UserAgent: "t", MaxBodyBytes: 64 << 10})
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if res.RedirectCount < 1 {
		t.Fatalf("redirects: %d", res.RedirectCount)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status: %d", res.StatusCode)
	}
}
