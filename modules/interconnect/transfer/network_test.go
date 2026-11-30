package transfer

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/comm"
)

func TestCloudProxyPrecedenceAndBypass(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://environment.invalid:8080")
	t.Setenv("NO_PROXY", "bypass.example")
	request := func(host string) *http.Request { return &http.Request{URL: &url.URL{Scheme: "https", Host: host}} }
	spec := defaults()
	spec.Socks5, spec.HTTPProxy = "127.0.0.1:1080", "127.0.0.1:8081"
	choose, err := transferProxy(spec)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := choose(request("api.gofile.io"))
	if got.String() != "socks5://127.0.0.1:1080" {
		t.Fatalf("SOCKS5 precedence: %v", got)
	}
	spec.Socks5 = ""
	choose, _ = transferProxy(spec)
	got, _ = choose(request("api.gofile.io"))
	if got.String() != "http://127.0.0.1:8081" {
		t.Fatalf("HTTP precedence: %v", got)
	}
	spec.HTTPProxy = ""
	choose, _ = transferProxy(spec)
	got, _ = choose(request("api.gofile.io"))
	if got.String() != "http://environment.invalid:8080" {
		t.Fatalf("environment precedence: %v", got)
	}
	if got, _ = choose(request("bypass.example")); got != nil {
		t.Fatalf("NO_PROXY fell through to system: %v", got)
	}
}

func TestCloudTransportUsesExplicitHTTPProxy(t *testing.T) {
	if os.Getenv("WINONE_NETWORK_TESTS") != "1" {
		t.Skip("network tests are excluded from automatic verification; set WINONE_NETWORK_TESTS=1 to run explicitly")
	}
	var destination string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destination = r.URL.String()
		io.WriteString(w, "proxy response")
	}))
	defer server.Close()
	spec := defaults()
	spec.HTTPProxy = server.URL
	client, err := newTransferHTTP(spec)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	response, err := client.Get("http://cloud.example/upload")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if destination != "http://cloud.example/upload" {
		t.Fatalf("proxy got %q", destination)
	}
}

func TestCloudTransportNeverDisablesCertificateValidation(t *testing.T) {
	if os.Getenv("WINONE_NETWORK_TESTS") != "1" {
		t.Skip("network tests are excluded from automatic verification; set WINONE_NETWORK_TESTS=1 to run explicitly")
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("untrusted TLS reached HTTP") }))
	defer server.Close()
	client, err := newTransferHTTP(specification{})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, "POST", server.URL, strings.NewReader("must not upload"))
	if _, err = client.Do(request); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
}

func TestCloudTransportDoesNotReplayPOSTAfterServerCloses(t *testing.T) {
	if os.Getenv("WINONE_NETWORK_TESTS") != "1" {
		t.Skip("network tests are excluded from automatic verification; set WINONE_NETWORK_TESTS=1 to run explicitly")
	}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		io.Copy(io.Discard, r.Body)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	defer server.Close()
	client, err := newTransferHTTP(specification{})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()
	_, err = client.Post(server.URL, "application/json", strings.NewReader("{\"create\":true}"))
	if err == nil || calls != 1 {
		t.Fatalf("POST err=%v calls=%d", err, calls)
	}
}

func TestProxyModes(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://environment.invalid:8080")
	request := &http.Request{URL: &url.URL{Scheme: "https", Host: "api.gofile.io"}}
	spec := defaults()
	spec.ProxyMode = proxyManual
	choose, err := transferProxy(spec)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := choose(request); got != nil {
		t.Fatalf("blank manual mode must connect directly, got %v", got)
	}
	spec.ProxyMode = proxySystem
	spec.Socks5 = "127.0.0.1:1080"
	choose, _ = transferProxy(spec)
	if got, _ := choose(request); got == nil || got.Host != "environment.invalid:8080" {
		t.Fatalf("system mode must ignore manual fields, got %v", got)
	}
	for _, bad := range []specification{{ProxyMode: proxyPAC}, {ProxyMode: proxyPAC, PACURL: "file:///C:/proxy.pac"}, {ProxyMode: "other"}} {
		if _, err := transferProxy(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

// Loopback only: WinHTTP downloads and evaluates a local script.
func TestPACModeEvaluatesScript(t *testing.T) {
	if os.Getenv("WINONE_NETWORK_TESTS") != "1" {
		t.Skip("network tests are excluded from automatic verification; set WINONE_NETWORK_TESTS=1 to run explicitly")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		io.WriteString(w, `function FindProxyForURL(url, host) { return dnsDomainIs(host, ".direct.example") ? "DIRECT" : "PROXY 127.0.0.1:7890; DIRECT"; }`)
	}))
	defer server.Close()
	choose, err := transferProxy(specification{ProxyMode: proxyPAC, PACURL: server.URL + "/proxy.pac"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := choose(&http.Request{URL: &url.URL{Scheme: "https", Host: "api.gofile.io"}})
	if err != nil || got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("proxied host: %v %v", got, err)
	}
	if got, err = choose(&http.Request{URL: &url.URL{Scheme: "https", Host: "a.direct.example"}}); err != nil || got != nil {
		t.Fatalf("direct host: %v %v", got, err)
	}
}

// Loopback only: a croc relay dial goes through the proxy chosen per address.
func TestCrocRelayDialUsesChosenProxy(t *testing.T) {
	if os.Getenv("WINONE_NETWORK_TESTS") != "1" {
		t.Skip("network tests are excluded from automatic verification; set WINONE_NETWORK_TESTS=1 to run explicitly")
	}
	connected := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connected <- r.Method + " " + r.Host
		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()
	spec := specification{ProxyMode: proxyManual, HTTPProxy: proxy.URL}
	choose, err := transferProxy(spec)
	if err != nil {
		t.Fatal(err)
	}
	comm.ProxyForAddress = func(address string) (*url.URL, error) {
		return choose(&http.Request{URL: &url.URL{Scheme: "https", Host: address}})
	}
	defer func() { comm.ProxyForAddress = nil }()
	connection, err := comm.NewConnectionContext(context.Background(), "relay.example:9009", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	connection.Close()
	if got := <-connected; got != "CONNECT relay.example:9009" {
		t.Fatalf("proxy saw %q", got)
	}
}
