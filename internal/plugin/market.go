package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// DefaultMarketIndexURL points at the official LanMountainDesktop MyGo plugin marketplace index.
const DefaultMarketIndexURL = "https://raw.githubusercontent.com/wwiinnddyy/LanAirApp/mygo/market/index.json"

const (
	maxMarketIndexBytes   = 2 << 20  // 2 MiB JSON cap
	maxMarketPackageBytes = 64 << 20 // 64 MiB .lmdpkg download cap
)

// MarketIndex mirrors market/index.json published by LanAirApp (mygo branch).
type MarketIndex struct {
	SchemaVersion string        `json:"schemaVersion"`
	SourceID      string        `json:"sourceId"`
	SourceName    string        `json:"sourceName"`
	GeneratedAt   string        `json:"generatedAt"`
	Plugins       []MarketEntry `json:"plugins"`
}

// MarketEntry describes one installable JS or Wasm plugin package in the marketplace.
type MarketEntry struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Description     string         `json:"description,omitempty"`
	Author          string         `json:"author,omitempty"`
	Version         string         `json:"version"`
	ManifestVersion int            `json:"manifestVersion"`
	Runtime         string         `json:"runtime"` // "js" or "wasm"
	Entry           string         `json:"entry"`
	Permissions     []string       `json:"permissions,omitempty"`
	Tags            []string       `json:"tags,omitempty"`
	DownloadURL     string         `json:"downloadUrl"`
	SHA256          string         `json:"sha256"`
	SizeBytes       int64          `json:"sizeBytes"`
	RepositoryURL   string         `json:"repositoryUrl,omitempty"`
	ReadmeURL       string         `json:"readmeUrl,omitempty"`
	ReleaseNotes    string         `json:"releaseNotes,omitempty"`
	PublishedAt     string         `json:"publishedAt,omitempty"`
	Widgets         []MarketWidget `json:"widgets"`
}

// MarketWidget summarizes one widget provided by a marketplace plugin.
type MarketWidget struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
	Summary  string `json:"summary,omitempty"`
}

func validateMarketURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme == "https" {
		return nil
	}
	// Permit plain HTTP only on loopback addresses for local integration tests.
	host := u.Hostname()
	if u.Scheme == "http" && (host == "127.0.0.1" || host == "localhost") {
		return nil
	}
	return fmt.Errorf("market url must use https:// (got %q)", u.Scheme)
}

// FetchMarketIndex downloads and validates the marketplace index JSON.
func FetchMarketIndex(ctx context.Context, indexURL string) (*MarketIndex, error) {
	if strings.TrimSpace(indexURL) == "" {
		indexURL = DefaultMarketIndexURL
	}
	if err := validateMarketURL(indexURL); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, indexURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch market index: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("market index returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxMarketIndexBytes))
	if err != nil {
		return nil, err
	}
	var idx MarketIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		return nil, fmt.Errorf("parse market index: %w", err)
	}
	if idx.SchemaVersion != "1.0.0" {
		return nil, fmt.Errorf("unsupported market schemaVersion %q", idx.SchemaVersion)
	}
	return &idx, nil
}

// DownloadAndInstallMarketPlugin downloads entry.DownloadURL, strictly verifies
// its SHA-256 digest against entry.SHA256, and installs it via mgr.InstallFromZip.
func DownloadAndInstallMarketPlugin(ctx context.Context, mgr *Manager, entry MarketEntry) (Manifest, error) {
	if mgr == nil {
		return Manifest{}, errors.New("plugin manager not initialized")
	}
	if err := validateMarketURL(entry.DownloadURL); err != nil {
		return Manifest{}, err
	}
	expected := strings.ToLower(strings.TrimSpace(entry.SHA256))
	if len(expected) != 64 {
		return Manifest{}, errors.New("market entry missing valid SHA-256 digest")
	}

	reqCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, entry.DownloadURL, nil)
	if err != nil {
		return Manifest{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Manifest{}, fmt.Errorf("download plugin: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Manifest{}, fmt.Errorf("download plugin returned HTTP %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp("", "lmd-market-*.lmdpkg")
	if err != nil {
		return Manifest{}, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(resp.Body, maxMarketPackageBytes+1))
	_ = tmp.Close()
	if err != nil {
		return Manifest{}, err
	}
	if written > maxMarketPackageBytes {
		return Manifest{}, errors.New("plugin package exceeds 64 MiB limit")
	}

	actual := hex.EncodeToString(hasher.Sum(nil))
	if actual != expected {
		return Manifest{}, fmt.Errorf("SHA-256 mismatch (expected %s, got %s)", expected[:12], actual[:12])
	}
	return mgr.InstallFromZip(tmpPath)
}
