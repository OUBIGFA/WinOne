//go:build !windows

package transfer

import (
	"errors"
	"net/http"
	"net/url"
)

// On other systems the existing environment-proxy path is authoritative.
func systemTransferProxy() func(*http.Request) (*url.URL, error) {
	return func(*http.Request) (*url.URL, error) { return nil, nil }
}

func pacTransferProxy(string) func(*http.Request) (*url.URL, error) {
	return func(*http.Request) (*url.URL, error) {
		return nil, errors.New("auto-config scripts are supported on Windows only")
	}
}
