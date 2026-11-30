//go:build windows

package transfer

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/net/http/httpproxy"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Read only: use the proxy the user already enabled in Windows. Never change
// TUN routing, system DNS, PAC or registry values on behalf of an upload.
// Windows applies an auto-config script before the static proxy, and falls
// back to the static proxy when the script cannot be evaluated.
func systemTransferProxy() func(*http.Request) (*url.URL, error) {
	direct := func(*http.Request) (*url.URL, error) { return nil, nil }
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return direct
	}
	defer key.Close()
	static := direct
	enabled, _, _ := key.GetIntegerValue("ProxyEnable")
	server, _, _ := key.GetStringValue("ProxyServer")
	if enabled != 0 && server != "" {
		override, _, _ := key.GetStringValue("ProxyOverride")
		static = staticTransferProxy(server, override)
	}
	script, _, _ := key.GetStringValue("AutoConfigURL")
	if script = strings.TrimSpace(script); script == "" {
		return static
	}
	pac := pacTransferProxy(script)
	return func(r *http.Request) (*url.URL, error) {
		if u, err := pac(r); err == nil {
			return u, nil
		}
		return static(r)
	}
}

func staticTransferProxy(server, override string) func(*http.Request) (*url.URL, error) {
	cfg := httpproxy.Config{NoProxy: strings.ReplaceAll(override, ";", ",")}
	if strings.Contains(server, "=") {
		for _, part := range strings.Split(server, ";") {
			kind, address, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(kind)) {
			case "http":
				cfg.HTTPProxy = strings.TrimSpace(address)
			case "https":
				cfg.HTTPSProxy = strings.TrimSpace(address)
			}
		}
	} else {
		cfg.HTTPProxy = server
		cfg.HTTPSProxy = server
	}
	choose := cfg.ProxyFunc()
	return func(r *http.Request) (*url.URL, error) {
		if strings.Contains(override, "<local>") && !strings.Contains(r.URL.Hostname(), ".") {
			return nil, nil
		}
		return choose(r.URL)
	}
}

var (
	winhttp                   = windows.NewLazySystemDLL("winhttp.dll")
	procWinHttpOpen           = winhttp.NewProc("WinHttpOpen")
	procWinHttpGetProxyForUrl = winhttp.NewProc("WinHttpGetProxyForUrl")
	// WinHTTP allocates the result strings with GlobalAlloc.
	procGlobalFree = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
	// One WinHTTP session per worker process lets WinHTTP cache the
	// downloaded script between requests.
	winhttpSession = sync.OnceValues(func() (uintptr, error) {
		const accessNoProxy = 1
		agent, _ := windows.UTF16PtrFromString("WinOne")
		handle, _, err := procWinHttpOpen.Call(uintptr(unsafe.Pointer(agent)), accessNoProxy, 0, 0, 0)
		if handle == 0 {
			return 0, fmt.Errorf("WinHttpOpen: %w", err)
		}
		return handle, nil
	})
)

type winhttpAutoProxyOptions struct {
	flags                 uint32
	autoDetectFlags       uint32
	autoConfigURL         *uint16
	reserved              uintptr
	reservedDword         uint32
	autoLogonIfChallenged int32
}

type winhttpProxyInfo struct {
	accessType uint32
	proxy      *uint16
	bypass     *uint16
}

// WinHTTP evaluates the script with the same engine Windows uses. It returns
// HTTP proxies only; SOCKS entries in a script are not supported by WinHTTP.
func pacTransferProxy(script string) func(*http.Request) (*url.URL, error) {
	return func(r *http.Request) (*url.URL, error) {
		session, err := winhttpSession()
		if err != nil {
			return nil, err
		}
		target, err := windows.UTF16PtrFromString(r.URL.String())
		if err != nil {
			return nil, err
		}
		config, err := windows.UTF16PtrFromString(script)
		if err != nil {
			return nil, err
		}
		const configURL, accessNamedProxy = 2, 3
		options := winhttpAutoProxyOptions{flags: configURL, autoConfigURL: config, autoLogonIfChallenged: 1}
		var info winhttpProxyInfo
		// Keep the blocking auto-proxy call on one OS thread, as Tailscale's
		// WinHTTP resolver does.
		runtime.LockOSThread()
		ok, _, callErr := procWinHttpGetProxyForUrl.Call(session, uintptr(unsafe.Pointer(target)), uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&info)))
		runtime.UnlockOSThread()
		defer procGlobalFree.Call(uintptr(unsafe.Pointer(info.proxy)))
		defer procGlobalFree.Call(uintptr(unsafe.Pointer(info.bypass)))
		if ok == 0 {
			return nil, fmt.Errorf("auto-config script %s: %w", script, callErr)
		}
		if info.accessType != accessNamedProxy || info.proxy == nil {
			return nil, nil
		}
		// The result lists fallbacks separated by ';' or spaces; use the first.
		first := strings.FieldsFunc(windows.UTF16PtrToString(info.proxy), func(r rune) bool { return r == ';' || r == ' ' })
		if len(first) == 0 {
			return nil, nil
		}
		address := first[0]
		if !strings.Contains(address, "://") {
			address = "http://" + address
		}
		u, err := url.Parse(address)
		if err != nil || u.Host == "" {
			return nil, errors.New("auto-config script returned an invalid proxy")
		}
		return u, nil
	}
}
