package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		cur, latest string
		newer, ok   bool
	}{
		{"1.0.0", "1.0.1", true, true},
		{"1.0.0", "v1.1", true, true},
		{"1.2.0", "1.2.0", false, true},
		{"1.10.0", "1.9.9", false, true},
		{"1.0.0-rc.1", "1.0.0", true, true},
		{"1.0.0", "1.0.0-rc.2", false, true},
		{"0.1.0-dev", "1.0.0", false, false},
		{"1.0.0-3-gabc1234", "1.0.1", false, false},
		{"1.0.0-dirty", "1.0.1", false, false},
		{"c3dc2e3-dirty", "1.0.0", false, false},
		{"1.0.0", "garbage", false, false},
	}
	for _, c := range cases {
		n, ok := Newer(c.cur, c.latest)
		if n != c.newer || ok != c.ok {
			t.Errorf("Newer(%q, %q) = %v, %v; want %v, %v", c.cur, c.latest, n, ok, c.newer, c.ok)
		}
	}
}

func TestCheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" {
			t.Errorf("path %s", r.URL.Path)
		}
		w.WriteHeader(status)
		w.Write([]byte(`{"tag_name":"v1.3.0","name":"PI Launcher 1.3.0","html_url":"https://example.test/r",
			"assets":[{"name":"pi-launcher-1.3.0-windows-amd64.zip","browser_download_url":"https://example.test/z","size":42}]}`))
	}))
	defer srv.Close()
	apiBase, Repo = srv.URL, "o/r"

	r, err := Check(context.Background(), "1.2.0")
	if err != nil || r == nil || r.Version != "1.3.0" || r.AssetURL != "https://example.test/z" || r.AssetSize != 42 {
		t.Fatalf("Check = %+v, %v", r, err)
	}
	if r, err := Check(context.Background(), "1.3.0"); r != nil || err != nil {
		t.Fatalf("same version: %+v, %v", r, err)
	}
	if _, err := Check(context.Background(), "0.1.0-dev"); err == nil {
		t.Fatal("dev build: want an error")
	}
	status = http.StatusNotFound
	if _, err := Check(context.Background(), "1.0.0"); err != ErrNoReleases {
		t.Fatalf("404: %v", err)
	}
}
