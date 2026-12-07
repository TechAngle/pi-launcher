// Package netx contains HTTP helpers shared by every part of the launcher:
// JSON requests, verified file downloads and a parallel download queue.
package netx

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const UserAgent = "PILauncher/0.1 (offline minecraft launcher)"

var Client = &http.Client{Timeout: 0, Transport: logTransport{&http.Transport{
	Proxy:               http.ProxyFromEnvironment,
	MaxIdleConnsPerHost: 16,
	IdleConnTimeout:     60 * time.Second,
}}}

var blockedLogged atomic.Bool

// logTransport writes requests to the launcher log: failures and HTTP
// errors as warnings, everything else at Debug level (PI_LOG_LEVEL=debug).
// Headers are never logged (the CurseForge API key is sent in one).
type logTransport struct{ next http.RoundTripper }

func (t logTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.next.RoundTrip(req)
	took := time.Since(start).Round(time.Millisecond)
	switch {
	case err != nil && blocked(err):
		if !blockedLogged.Swap(true) {
			slog.Warn("the system blocks the launcher's internet access (firewall, antivirus or sandbox); requests fail until it is allowed", "err", err)
		}
		slog.Warn("http request blocked", "method", req.Method, "url", req.URL.Redacted(), "took", took)
		err = &BlockedError{err}
	case err != nil:
		if !errors.Is(err, context.Canceled) {
			slog.Warn("http request failed", "method", req.Method, "url", req.URL.Redacted(), "err", err, "took", took)
		}
	case resp.StatusCode >= 400:
		slog.Warn("http error", "method", req.Method, "url", req.URL.Redacted(), "status", resp.StatusCode, "took", took)
	default:
		slog.Debug("http", "method", req.Method, "url", req.URL.Redacted(), "status", resp.StatusCode, "took", took)
	}
	return resp, err
}

// Request performs an HTTP request and returns the body when the status is 2xx.
func Request(ctx context.Context, method, url string, headers map[string]string, body any) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		return nil, fmt.Errorf("%s %s: HTTP %d %s", method, url, resp.StatusCode, msg)
	}
	return data, nil
}

// GetJSON fetches url and decodes the JSON response into out.
func GetJSON(ctx context.Context, url string, headers map[string]string, out any) error {
	data, err := Request(ctx, http.MethodGet, url, headers, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// PostJSON posts body as JSON and decodes the response into out.
func PostJSON(ctx context.Context, url string, headers map[string]string, body, out any) error {
	data, err := Request(ctx, http.MethodPost, url, headers, body)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// FileSHA1 returns the hex sha1 of a file.
func FileSHA1(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Valid reports whether path exists and (when known) matches the given sha1/size.
func Valid(path, sha string, size int64) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if size > 0 && st.Size() != size {
		return false
	}
	if sha == "" {
		return st.Size() > 0 || size == 0
	}
	got, err := FileSHA1(path)
	return err == nil && strings.EqualFold(got, sha)
}

// Job describes a single file download.
type Job struct {
	URL  string
	Path string
	SHA1 string
	Size int64
	// Headers are extra HTTP headers (e.g. API keys).
	Headers map[string]string
}

// Download fetches a single file, verifying sha1 if provided. Existing valid files are skipped.
func Download(ctx context.Context, j Job) error {
	if Valid(j.Path, j.SHA1, j.Size) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(j.Path), 0o755); err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		lastErr = downloadOnce(ctx, j)
		if lastErr == nil || errors.Is(lastErr, context.Canceled) {
			return lastErr
		}
	}
	return lastErr
}

func downloadOnce(ctx context.Context, j Job) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	for k, v := range j.Headers {
		req.Header.Set(k, v)
	}
	resp, err := Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", j.URL, resp.StatusCode)
	}
	tmp := j.Path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha1.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if j.SHA1 != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), j.SHA1) {
		os.Remove(tmp)
		return fmt.Errorf("download %s: sha1 mismatch", j.URL)
	}
	os.Remove(j.Path)
	return os.Rename(tmp, j.Path)
}

// Progress is called with the number of finished jobs and the total.
type Progress func(done, total int)

// DownloadAll downloads all jobs with the given parallelism.
func DownloadAll(ctx context.Context, jobs []Job, workers int, progress Progress) error {
	if workers <= 0 {
		workers = 8
	}
	// de-duplicate by destination
	seen := map[string]bool{}
	uniq := jobs[:0:0]
	for _, j := range jobs {
		if j.URL == "" || seen[j.Path] {
			continue
		}
		seen[j.Path] = true
		uniq = append(uniq, j)
	}
	total := len(uniq)
	if progress != nil {
		progress(0, total)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan Job)
	var done int32
	var once sync.Once
	var firstErr error
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				if err := Download(ctx, j); err != nil {
					once.Do(func() { firstErr = err; cancel() })
					continue
				}
				n := atomic.AddInt32(&done, 1)
				if progress != nil {
					progress(int(n), total)
				}
			}
		}()
	}
loop:
	for _, j := range uniq {
		select {
		case ch <- j:
		case <-ctx.Done():
			break loop
		}
	}
	close(ch)
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}
