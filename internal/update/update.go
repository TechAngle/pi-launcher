// Package update checks GitHub Releases for a newer PI Launcher.
package update

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"pi/internal/netx"
)

// Repo is the GitHub "owner/name" whose releases are checked. Release builds
// set it from the CI repository (-ldflags "-X pi/internal/update.Repo=...").
var Repo = "TechAngle/pi-launcher"

// apiBase is replaceable in tests.
var apiBase = "https://api.github.com"

// ErrNoReleases means the repository has no published release yet.
var ErrNoReleases = errors.New("no releases published yet")

// Release is the part of a GitHub release the launcher uses.
type Release struct {
	Tag       string    // e.g. v1.2.0
	Version   string    // Tag without the leading "v"
	Name      string    // release title
	Notes     string    // release notes (Markdown)
	URL       string    // release page
	Published time.Time // publish date
	AssetURL  string    // download link of the Windows zip ("" if none)
	AssetSize int64
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

// Latest returns the newest published (non-draft, non-prerelease) release.
func Latest(ctx context.Context) (*Release, error) {
	if Repo == "" {
		return nil, errors.New("no update repository set in this build")
	}
	var gr ghRelease
	err := netx.GetJSON(ctx, apiBase+"/repos/"+Repo+"/releases/latest",
		map[string]string{"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}, &gr)
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return nil, ErrNoReleases
		}
		return nil, err
	}
	r := &Release{
		Tag: gr.TagName, Version: strings.TrimPrefix(gr.TagName, "v"), Name: gr.Name, Notes: gr.Body,
		URL: gr.HTMLURL, Published: gr.PublishedAt,
	}
	for _, as := range gr.Assets {
		n := strings.ToLower(as.Name)
		if strings.HasSuffix(n, ".zip") && strings.Contains(n, "windows") {
			r.AssetURL, r.AssetSize = as.URL, as.Size
			break
		}
	}
	slog.Info("update check", "repo", Repo, "latest", r.Tag)
	return r, nil
}

// Newer reports whether release version latest is newer than current.
// ok is false when current is not a release version (a development build
// such as "0.1.0-dev" or a commit id), so it can't be compared.
func Newer(current, latest string) (newer, ok bool) {
	c, okC := parse(current)
	l, okL := parse(latest)
	if !okC || !okL || c.dev {
		return false, false
	}
	return compare(l, c) > 0, true
}

type version struct {
	nums [3]int
	pre  string // "-rc.1" style suffix, "" for a final release
	dev  bool   // a build from a commit after the tag (git describe "-N-gHASH") or "-dev"
}

// parse reads "v1.2.3", "1.2", "1.2.3-rc.1" and git describe output
// ("1.2.3-4-gabcdef0", "1.2.3-dirty").
func parse(s string) (version, bool) {
	var v version
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	core, rest, _ := strings.Cut(s, "-")
	if core == "" {
		return v, false
	}
	parts := strings.Split(core, ".")
	if len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.nums[i] = n
	}
	if rest != "" {
		fs := strings.Split(rest, "-")
		switch {
		case fs[len(fs)-1] == "dirty", fs[len(fs)-1] == "dev",
			len(fs) >= 2 && strings.HasPrefix(fs[len(fs)-1], "g"):
			v.dev = true
		default:
			v.pre = rest
		}
	}
	return v, true
}

func compare(a, b version) int {
	for i := range a.nums {
		if a.nums[i] != b.nums[i] {
			return a.nums[i] - b.nums[i]
		}
	}
	switch {
	case a.pre == b.pre:
		return 0
	case a.pre == "": // 1.0.0 > 1.0.0-rc.1
		return 1
	case b.pre == "":
		return -1
	}
	return strings.Compare(a.pre, b.pre)
}

// Check fetches the latest release and compares it with current.
// The result is nil (with a nil error) when there is nothing newer.
func Check(ctx context.Context, current string) (*Release, error) {
	r, err := Latest(ctx)
	if err != nil {
		return nil, err
	}
	newer, ok := Newer(current, r.Version)
	if !ok {
		return nil, fmt.Errorf("this is a development build (%s); the latest release is %s", current, r.Version)
	}
	if !newer {
		return nil, nil
	}
	return r, nil
}
