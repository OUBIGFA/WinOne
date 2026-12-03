package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestReleaseIncludesOnlyVerifiedInstaller(t *testing.T) {
	sum := sha256.Sum256([]byte("MZinstaller"))
	asset := map[string]any{"name": "WinOne-setup.exe", "size": 11, "digest": "sha256:" + hex.EncodeToString(sum[:]), "browser_download_url": "https://github.com/example/WinOne/releases/download/v1.2.0/WinOne-setup.exe"}
	for _, invalid := range []string{"", "url", "digest", "size", "duplicate"} {
		t.Run(invalid, func(t *testing.T) {
			a := map[string]any{}
			for k, v := range asset {
				a[k] = v
			}
			switch invalid {
			case "url":
				a["browser_download_url"] = "https://evil.invalid/setup.exe"
			case "digest":
				a["digest"] = ""
			case "size":
				a["size"] = 0
			}
			assets := []any{a}
			if invalid == "duplicate" {
				assets = append(assets, a)
			}
			var releaseDoc map[string]any
			_ = json.Unmarshal([]byte(release), &releaseDoc)
			releaseDoc["assets"] = assets
			body, _ := json.Marshal(releaseDoc)
			result, err := checker(200, string(body)).Check(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			encoded, _ := json.Marshal(result)
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(encoded, &fields)
			usable := len(fields["installer"]) > 0 && string(fields["installer"]) != "null"
			if usable != (invalid == "") {
				t.Fatalf("installer availability for %q: %s", invalid, encoded)
			}
		})
	}
}

func TestDownloadChecksContentAndDoesNotReuseCorruption(t *testing.T) {
	payload := "MZinstaller"
	sum := sha256.Sum256([]byte(payload))
	asset := Installer{URL: "https://github.com/example/WinOne/releases/download/v1.2.0/WinOne-setup.exe", Size: int64(len(payload)), SHA256: hex.EncodeToString(sum[:])}
	calls := 0
	c := Checker{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload)), Header: make(http.Header), Request: r}, nil
	})}
	dir := t.TempDir()
	path, err := c.Download(context.Background(), asset, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = VerifyInstaller(path, asset); err != nil {
		t.Fatal(err)
	}
	_, err = c.Download(context.Background(), asset, dir, nil)
	if err != nil || calls != 1 {
		t.Fatalf("cache not reused: %d %v", calls, err)
	}
	if err = os.WriteFile(path, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = VerifyInstaller(path, asset); err == nil {
		t.Fatal("corrupt installer accepted")
	}
	payload = "MZbad bytes"
	if _, err = c.Download(context.Background(), asset, dir, nil); err == nil {
		t.Fatal("corrupt download accepted")
	}
}

func TestDownloadRejectsRedirectsAndIncompleteBodies(t *testing.T) {
	payload := "MZinstaller"
	sum := sha256.Sum256([]byte(payload))
	asset := Installer{URL: "https://github.com/example/WinOne/releases/download/v1.2.0/WinOne-setup.exe", Size: int64(len(payload)), SHA256: hex.EncodeToString(sum[:])}
	for _, kind := range []string{"untrusted_redirect", "http_redirect", "short", "long", "network", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "cancelled" {
				cancel()
			}
			c := Checker{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "github.com" {
					t.Fatal("followed untrusted redirect")
				}
				response := &http.Response{StatusCode: 200, Header: make(http.Header), Request: r}
				body := payload
				switch kind {
				case "untrusted_redirect":
					response.StatusCode = 302
					response.Header.Set("Location", "https://evil.invalid/a.exe")
				case "http_redirect":
					response.StatusCode = 302
					response.Header.Set("Location", "http://github.com/a.exe")
				case "short":
					body = body[:5]
				case "long":
					body += strings.Repeat("x", 100)
				case "network":
					return nil, io.ErrUnexpectedEOF
				case "cancelled":
					return nil, r.Context().Err()
				}
				response.Body = io.NopCloser(strings.NewReader(body))
				return response, nil
			})}
			dir := t.TempDir()
			if path, err := c.Download(ctx, asset, dir, nil); err == nil || path != "" {
				t.Fatalf("accepted %s: %s %v", kind, path, err)
			}
			entries, _ := os.ReadDir(dir + "/" + asset.SHA256)
			if len(entries) != 0 {
				t.Fatal("failed download left executable or partial files", entries)
			}
		})
	}
}
