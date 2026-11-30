package transfer

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/http/httpproxy"
)

// Go's default transport does not read Windows' system proxy. The user picks
// one mode for both cloud services and croc relays: manual (explicit SOCKS5,
// then explicit HTTP, else direct), system (environment, then the Windows
// auto-config script or static proxy) or an explicit auto-config script. Keep
// standard CONNECT/TLS/DNS behavior: a proxy's rule-mode routing is its user's
// policy, not something an upload should silently override (or retry POSTs to
// evade). TUN alone needs no special socket or certificate treatment.
func newTransferHTTP(spec specification) (*http.Client, error) {
	proxyFor, err := transferProxy(spec)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = proxyFor
	transport.ResponseHeaderTimeout = 45 * time.Second
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("cloud transfer: unexpected redirect")
	}}, nil
}

// Proxy modes offered by the transfer UI. An empty mode is a request saved
// before the selector existed: explicit addresses meant "manual", blank meant
// the system default.
const (
	proxyManual = "manual"
	proxySystem = "system"
	proxyPAC    = "pac"
)

func transferProxy(spec specification) (func(*http.Request) (*url.URL, error), error) {
	mode := spec.ProxyMode
	if mode == "" {
		mode = proxySystem
		if spec.Socks5 != "" || spec.HTTPProxy != "" {
			mode = proxyManual
		}
	}
	switch mode {
	case proxyManual:
		return manualTransferProxy(spec)
	case proxyPAC:
		u, err := url.Parse(strings.TrimSpace(spec.PACURL))
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, errors.New("cloud transfer: the auto-config script address must be an http(s) URL")
		}
		return pacTransferProxy(u.String()), nil
	case proxySystem:
		environment := httpproxy.FromEnvironment()
		envProxy := environment.ProxyFunc()
		system := systemTransferProxy()
		return func(r *http.Request) (*url.URL, error) {
			// A configured environment proxy returning nil means NO_PROXY,
			// not permission to fall through to another proxy.
			if r.URL.Scheme == "https" && environment.HTTPSProxy != "" || r.URL.Scheme == "http" && environment.HTTPProxy != "" {
				return envProxy(r.URL)
			}
			return system(r)
		}, nil
	}
	return nil, errors.New("cloud transfer: unknown proxy mode")
}

// Manual mode with both fields blank is a deliberate direct connection: it
// ignores environment and system proxies.
func manualTransferProxy(spec specification) (func(*http.Request) (*url.URL, error), error) {
	address, scheme := spec.Socks5, "socks5"
	if address == "" {
		address, scheme = spec.HTTPProxy, "http"
	}
	if address == "" {
		return func(*http.Request) (*url.URL, error) { return nil, nil }, nil
	}
	if !strings.Contains(address, "://") {
		address = scheme + "://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h") {
		return nil, errors.New("cloud transfer: invalid proxy address")
	}
	return http.ProxyURL(u), nil
}
