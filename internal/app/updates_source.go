package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	s3PublicBaseURL     = "https://lmdesktop-2.cn-nb2.rains3.com/updates"
	githubFeedBase      = "https://github.com/wwiinnddyy/LanMountainDesktop/releases"
	githubReleasesAPI   = "https://api.github.com/repos/wwiinnddyy/LanMountainDesktop/releases?per_page=30"
	updateUserAgent     = "LanMountainDesktop"
	maxGitHubAPIPayload = 2 << 20 // 2 MiB safety cap
)

// s3UpdateSource serves mygo signed update manifests and archives from Rainyun S3
// (fast domestic mirror) with automatic fallback to GitHub Releases for both
// stable and prerelease (RC / Beta) channels.
//
// Security invariant: mygo.Updater still strictly verifies size and Ed25519
// signatures against updates.publicKey regardless of which mirror responded.
type s3UpdateSource struct {
	baseURL       string
	githubFeed    string
	githubAPIURL  string
	httpClient    *http.Client
	goos          string
	goarch        string
}

func newS3UpdateSource() *s3UpdateSource {
	return &s3UpdateSource{
		baseURL:      s3PublicBaseURL,
		githubFeed:   githubFeedBase,
		githubAPIURL: githubReleasesAPI,
		httpClient: &http.Client{
			Timeout: 0, // per-request context controls deadline for large downloads
		},
		goos:   runtime.GOOS,
		goarch: runtime.GOARCH,
	}
}

func (s *s3UpdateSource) channelDir(prereleases bool) string {
	if prereleases {
		return "rc"
	}
	return "stable"
}

func (s *s3UpdateSource) manifestNames() []string {
	if s.goos == "darwin" {
		// CI builds darwin/universal; fall back to arch-specific if present.
		return []string{
			"update-darwin-universal.json",
			fmt.Sprintf("update-darwin-%s.json", s.goarch),
		}
	}
	return []string{fmt.Sprintf("update-%s-%s.json", s.goos, s.goarch)}
}

func (s *s3UpdateSource) openURL(ctx context.Context, rawURL string, timeout time.Duration) (io.ReadCloser, error) {
	reqCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, timeout)
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		if cancel != nil {
			cancel()
		}
		return nil, err
	}
	req.Header.Set("User-Agent", updateUserAgent)
	if strings.Contains(rawURL, "api.github.com") {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		if cancel != nil {
			cancel()
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		if cancel != nil {
			cancel()
		}
		return nil, fmt.Errorf("HTTP %d for %s", resp.StatusCode, rawURL)
	}
	if cancel != nil {
		return &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}, nil
	}
	return resp.Body, nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}

type ghReleaseInfo struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func (s *s3UpdateSource) resolveGitHubPrereleaseManifestURL(ctx context.Context, names []string) (string, error) {
	apiURL := strings.TrimSpace(s.githubAPIURL)
	if apiURL == "" {
		apiURL = githubReleasesAPI
	}
	rc, err := s.openURL(ctx, apiURL, 15*time.Second)
	if err != nil {
		return "", err
	}
	defer rc.Close()

	var releases []ghReleaseInfo
	if err := json.NewDecoder(io.LimitReader(rc, maxGitHubAPIPayload)).Decode(&releases); err != nil {
		return "", fmt.Errorf("decode GitHub releases: %w", err)
	}

	bestTag := ""
	bestURL := ""
	for _, rel := range releases {
		if rel.Draft {
			continue
		}
		// Match preferred manifest name order (e.g. darwin-universal before darwin-<arch>).
		assetURL := ""
		for _, want := range names {
			for _, a := range rel.Assets {
				if a.Name == want && a.BrowserDownloadURL != "" {
					assetURL = a.BrowserDownloadURL
					break
				}
			}
			if assetURL != "" {
				break
			}
		}
		if assetURL == "" {
			continue
		}
		if bestTag == "" || compareReleaseVersions(rel.TagName, bestTag) > 0 {
			bestTag = rel.TagName
			bestURL = assetURL
		}
	}
	if bestURL == "" {
		return "", fmt.Errorf("no matching prerelease manifest found on GitHub")
	}
	return bestURL, nil
}

// compareReleaseVersions compares semver-like release tags (e.g. v1.0.0 > v1.0.0-rc.10 > v1.0.0-rc.3).
func compareReleaseVersions(a, b string) int {
	pa, preA := parseSemverTag(a)
	pb, preB := parseSemverTag(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	if preA == preB {
		return 0
	}
	// Stable release ranks higher than any prerelease of the same core version.
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	partsA := strings.Split(preA, ".")
	partsB := strings.Split(preB, ".")
	n := len(partsA)
	if len(partsB) < n {
		n = len(partsB)
	}
	for i := 0; i < n; i++ {
		na, ea := strconv.Atoi(partsA[i])
		nb, eb := strconv.Atoi(partsB[i])
		switch {
		case ea == nil && eb == nil:
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
		case ea == nil && eb != nil:
			return -1
		case ea != nil && eb == nil:
			return 1
		default:
			if partsA[i] != partsB[i] {
				if partsA[i] < partsB[i] {
					return -1
				}
				return 1
			}
		}
	}
	if len(partsA) < len(partsB) {
		return -1
	}
	if len(partsA) > len(partsB) {
		return 1
	}
	return 0
}

func parseSemverTag(tag string) ([3]int, string) {
	s := strings.TrimSpace(tag)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	pre := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	var core [3]int
	parts := strings.SplitN(s, ".", 4)
	for i := 0; i < 3 && i < len(parts); i++ {
		if v, err := strconv.Atoi(parts[i]); err == nil {
			core[i] = v
		}
	}
	return core, pre
}

func (s *s3UpdateSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	base := strings.TrimRight(s.baseURL, "/")
	names := s.manifestNames()

	// 1. Try Rainyun S3 fast mirror first (for the active channel).
	ch := s.channelDir(prereleases)
	var s3Err error
	for _, name := range names {
		rc, err := s.openURL(ctx, fmt.Sprintf("%s/%s/%s", base, ch, name), 10*time.Second)
		if err == nil {
			return rc, nil
		}
		s3Err = err
	}

	// 2. Seamless fallback to GitHub Releases on ANY S3 error (403/404/5xx/timeout)
	// for BOTH stable and prerelease (RC / Beta) channels.
	var ghErr error
	if prereleases {
		ghURL, err := s.resolveGitHubPrereleaseManifestURL(ctx, names)
		if err == nil {
			rc, oErr := s.openURL(ctx, ghURL, 15*time.Second)
			if oErr == nil {
				return rc, nil
			}
			ghErr = oErr
		} else {
			ghErr = err
		}
	} else {
		feed := strings.TrimRight(s.githubFeed, "/")
		if feed == "" {
			feed = githubFeedBase
		}
		for _, name := range names {
			ghURL := fmt.Sprintf("%s/latest/download/%s", feed, name)
			rc, err := s.openURL(ctx, ghURL, 15*time.Second)
			if err == nil {
				return rc, nil
			}
			ghErr = err
		}
	}

	if s3Err != nil && ghErr != nil {
		return nil, fmt.Errorf("S3 (%v); GitHub fallback (%v)", s3Err, ghErr)
	}
	if ghErr != nil {
		return nil, ghErr
	}
	if s3Err != nil {
		return nil, s3Err
	}
	return nil, fmt.Errorf("no update manifest found")
}

func (s *s3UpdateSource) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	base := strings.TrimRight(s.baseURL, "/")
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err == nil && u.Path != "" {
		file := path.Base(u.Path)
		if file != "" && file != "." && file != "/" {
			// Infer channel from GitHub tag when possible (e.g. v1.0.0-rc.1 -> rc),
			// and try both rc/ and stable/ before falling back to the original URL.
			channels := []string{"stable", "rc"}
			if strings.Contains(rawURL, "-rc") || strings.Contains(rawURL, "-beta") || strings.Contains(rawURL, "-alpha") {
				channels = []string{"rc", "stable"}
			}
			for _, ch := range channels {
				mirrorURL := fmt.Sprintf("%s/%s/%s", base, ch, file)
				rc, mErr := s.openURL(ctx, mirrorURL, 0)
				if mErr == nil {
					return rc, nil
				}
			}
		}
	}
	// Seamless fallback to the original URL declared in the manifest (GitHub Releases).
	return s.openURL(ctx, rawURL, 0)
}
