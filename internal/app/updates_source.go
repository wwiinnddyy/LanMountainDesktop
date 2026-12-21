package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"runtime"
	"strings"
	"time"
)

const (
	s3PublicBaseURL = "https://lmdesktop-2.cn-nb2.rains3.com/updates"
	githubFeedBase  = "https://github.com/wwiinnddyy/LanMountainDesktop/releases"
)

// s3UpdateSource serves mygo signed update manifests and archives from Rainyun S3
// (fast domestic mirror) with automatic fallback to GitHub Releases.
//
// Security invariant: mygo.Updater still strictly verifies size and Ed25519
// signatures against updates.publicKey regardless of which mirror responded.
type s3UpdateSource struct {
	baseURL    string
	httpClient *http.Client
	goos       string
	goarch     string
}

func newS3UpdateSource() *s3UpdateSource {
	return &s3UpdateSource{
		baseURL: s3PublicBaseURL,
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

func (s *s3UpdateSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	base := strings.TrimRight(s.baseURL, "/")
	names := s.manifestNames()

	// 1. Try Rainyun S3 fast mirror first (for the active channel).
	ch := s.channelDir(prereleases)
	var lastErr error
	for _, name := range names {
		rc, err := s.openURL(ctx, fmt.Sprintf("%s/%s/%s", base, ch, name), 10*time.Second)
		if err == nil {
			return rc, nil
		}
		lastErr = err
	}

	// 2. Fallback to GitHub Releases latest manifest (only when on stable channel;
	// prerelease channel stays scoped to S3 rc/ unless callers opt otherwise).
	if !prereleases {
		for _, name := range names {
			ghURL := fmt.Sprintf("%s/latest/download/%s", githubFeedBase, name)
			rc, err := s.openURL(ctx, ghURL, 15*time.Second)
			if err == nil {
				return rc, nil
			}
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no update manifest found")
	}
	return nil, lastErr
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
