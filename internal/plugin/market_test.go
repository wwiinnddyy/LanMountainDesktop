package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestMarketFetchVerifyAndInstall(t *testing.T) {
	// Build a valid .lmdpkg zip in memory/temp file.
	pkgPath := filepath.Join(t.TempDir(), "hello.lmdpkg")
	m := validJSManifest()
	rawM, _ := json.Marshal(m)
	makeZip(t, pkgPath, map[string]string{
		"manifest.json": string(rawM),
		"main.js":       "function render() { return { type: 'text', text: 'from market' }; }",
	})
	pkgBytes, err := os.ReadFile(pkgPath)
	if err != nil {
		t.Fatal(err)
	}
	sumArr := sha256.Sum256(pkgBytes)
	sumHex := hex.EncodeToString(sumArr[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			idx := MarketIndex{
				SchemaVersion: "1.0.0",
				SourceID:      "test.market",
				SourceName:    "测试市场",
				GeneratedAt:   "2026-12-22T00:00:00Z",
				Plugins: []MarketEntry{
					{
						ID:              m.ID,
						Name:            m.Name,
						Version:         m.Version,
						ManifestVersion: 1,
						Runtime:         RuntimeJS,
						Entry:           m.Entry,
						DownloadURL:     srv.URL + "/pkg.lmdpkg",
						SHA256:          sumHex,
						SizeBytes:       int64(len(pkgBytes)),
						Widgets:         []MarketWidget{{ID: "hello", Name: "问候卡"}},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(idx)
		case "/pkg.lmdpkg":
			_, _ = w.Write(pkgBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// 1. Fetch valid market index.
	idx, err := FetchMarketIndex(context.Background(), srv.URL+"/index.json")
	if err != nil {
		t.Fatalf("FetchMarketIndex failed: %v", err)
	}
	if len(idx.Plugins) != 1 || idx.Plugins[0].ID != m.ID {
		t.Fatalf("unexpected market index: %+v", idx)
	}

	// 2. Reject tampered SHA-256.
	mgr := NewManager(filepath.Join(t.TempDir(), "plugins"), nil)
	badEntry := idx.Plugins[0]
	badEntry.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := DownloadAndInstallMarketPlugin(context.Background(), mgr, badEntry); err == nil {
		t.Fatal("expected SHA-256 mismatch rejected")
	}

	// 3. Valid download installs cleanly & flags restart required.
	got, err := DownloadAndInstallMarketPlugin(context.Background(), mgr, idx.Plugins[0])
	if err != nil {
		t.Fatalf("DownloadAndInstallMarketPlugin failed: %v", err)
	}
	if got.ID != m.ID || !mgr.PendingRestart() {
		t.Fatalf("unexpected install result: %+v pending=%v", got, mgr.PendingRestart())
	}
}
