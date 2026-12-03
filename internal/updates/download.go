package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxInstallerBytes int64 = 512 << 20

// Installer is selected by the checker, never supplied by an RPC client.
// SHA256 authenticates bytes against GitHub's HTTPS metadata, not a code signature.
type Installer struct {
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type releaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

func selectInstaller(repository, tag string, assets []releaseAsset) *Installer {
	var selected *Installer
	count := 0
	for _, asset := range assets {
		if asset.Name != "WinOne-setup.exe" {
			continue
		}
		count++
		expected := "https://github.com/" + repository + "/releases/download/" + url.PathEscape(tag) + "/WinOne-setup.exe"
		digest := strings.TrimPrefix(asset.Digest, "sha256:")
		decoded, err := hex.DecodeString(digest)
		if asset.URL != expected || !strings.HasPrefix(asset.Digest, "sha256:") || err != nil || len(decoded) != sha256.Size || asset.Size < 2 || asset.Size > maxInstallerBytes {
			continue
		}
		selected = &Installer{URL: expected, Size: asset.Size, SHA256: strings.ToLower(digest)}
	}
	if count != 1 {
		return nil
	}
	return selected
}

func downloadHost(address *url.URL) bool {
	if address.Scheme != "https" || address.User != nil || address.Port() != "" {
		return false
	}
	switch address.Hostname() {
	case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	}
	return false
}

// VerifyInstaller is repeated immediately before launch: a cached file can change.
func VerifyInstaller(path string, asset Installer) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != asset.Size {
		return errors.New("installer size or type mismatch")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	var magic [2]byte
	if _, err = io.ReadFull(file, magic[:]); err != nil || string(magic[:]) != "MZ" {
		return errors.New("invalid Windows installer")
	}
	hash := sha256.New()
	_, _ = hash.Write(magic[:])
	if _, err = io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != asset.SHA256 {
		return errors.New("installer checksum mismatch")
	}
	return nil
}

type downloadProgress struct {
	written int64
	total   int64
	report  func(int64, int64)
}

func (p *downloadProgress) Write(data []byte) (int, error) {
	p.written += int64(len(data))
	if p.report != nil {
		p.report(p.written, p.total)
	}
	return len(data), nil
}

// Download caches only a complete verified executable. Partial downloads are
// never offered for installation; a retry reuses a previously verified cache.
func (c Checker) Download(ctx context.Context, asset Installer, directory string, progress func(int64, int64)) (string, error) {
	address, err := url.Parse(asset.URL)
	digest, digestErr := hex.DecodeString(asset.SHA256)
	if err != nil || !downloadHost(address) || address.Hostname() != "github.com" || digestErr != nil || len(digest) != sha256.Size || asset.Size < 2 || asset.Size > maxInstallerBytes {
		return "", &CheckError{Code: "invalid_response"}
	}
	directory = filepath.Join(directory, asset.SHA256)
	if err = os.MkdirAll(directory, 0700); err != nil {
		return "", &CheckError{Code: "download_failed", cause: err}
	}
	target := filepath.Join(directory, "WinOne-setup.exe")
	if VerifyInstaller(target, asset) == nil {
		if progress != nil {
			progress(asset.Size, asset.Size)
		}
		return target, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	transport := c.Transport
	if transport == nil {
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			return "", &CheckError{Code: "unavailable"}
		}
		owned := base.Clone()
		defer owned.CloseIdleConnections()
		transport = owned
	}
	client := http.Client{Transport: transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !downloadHost(r.URL) {
			return errors.New("untrusted update redirect")
		}
		return nil
	}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", "WinOne/"+c.CurrentVersion)
	response, err := client.Do(request)
	if err != nil {
		_, failure := requestFailure(err)
		return "", failure
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", &CheckError{Code: "download_failed", cause: fmt.Errorf("HTTP %d", response.StatusCode)}
	}
	if response.ContentLength > 0 && response.ContentLength != asset.Size {
		return "", &CheckError{Code: "integrity_failed"}
	}
	file, err := os.CreateTemp(directory, "download-*.partial")
	if err != nil {
		return "", &CheckError{Code: "download_failed", cause: err}
	}
	partial := file.Name()
	defer os.Remove(partial)
	_, copyErr := io.Copy(io.MultiWriter(file, &downloadProgress{total: asset.Size, report: progress}), io.LimitReader(response.Body, asset.Size+1))
	closeErr := file.Close()
	if err = errors.Join(copyErr, closeErr); err != nil {
		if ctx.Err() != nil {
			_, failure := requestFailure(ctx.Err())
			return "", failure
		}
		return "", &CheckError{Code: "download_failed", cause: err}
	}
	if err = VerifyInstaller(partial, asset); err != nil {
		return "", &CheckError{Code: "integrity_failed", cause: err}
	}
	// Only replace this updater's cache file, never an unexpected directory/link.
	if info, e := os.Lstat(target); e == nil {
		if !info.Mode().IsRegular() {
			return "", &CheckError{Code: "download_failed"}
		}
		if e = os.Remove(target); e != nil {
			return "", &CheckError{Code: "download_failed", cause: e}
		}
	} else if !os.IsNotExist(e) {
		return "", &CheckError{Code: "download_failed", cause: e}
	}
	if err = os.Rename(partial, target); err != nil {
		return "", &CheckError{Code: "download_failed", cause: err}
	}
	return target, nil
}
