// Generated from yetone/magpie f7f7387efef31755507354011a6c0d541d3f25a4; MIT.
// Host uses inline proxies; named references are checked against an empty upstream list.
// See third_party/magpie-proxy-source.json.
package ai

import (
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

type magpieNamedProxy struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// URL is http://, https://, socks5:// or ssh:// (host:port means
	// http), with no user and password in it.
	URL     string `json:"url"`
	User    string `json:"user,omitempty"`
	Pass    string `json:"pass,omitempty"`
	Key     string `json:"key,omitempty"`
	HostKey string `json:"hostKey,omitempty"`
	// Members makes it a failover group (Antony Starr on Discord): the
	// ids of the saved proxies a request through it may take, in the
	// user's order, none of them a group. Mode is how one is chosen:
	// "" (ProxyInOrder) the first in the list that works, "latency"
	// (ProxyLowestLatency) the one that connects fastest; either moves on
	// to the next when one can't be reached (netproxy's group). A group
	// carries its first member's address and login in URL, User, Pass,
	// Key and HostKey too (checkProxies keeps them so), so a magpie from
	// before groups reads it as that one proxy.
	Members []string `json:"members,omitempty"`
	Mode    string   `json:"mode,omitempty"`
}

const magpieProxyRefPrefix = "@"

func isMagpieProxyRef(choice string) bool {
	return strings.HasPrefix(strings.TrimSpace(choice), magpieProxyRefPrefix)
}

func magpieProxyID(choice string) string {
	choice = strings.TrimSpace(choice)
	if !strings.HasPrefix(choice, magpieProxyRefPrefix) {
		return ""
	}
	return strings.TrimPrefix(choice, magpieProxyRefPrefix)
}

func IsSSHAddress(raw string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw)), "ssh://")
}

func validateMagpieProxyIn(p string, ps []magpieNamedProxy) error {
	p = strings.TrimSpace(p)
	if isMagpieProxyRef(p) {
		id := magpieProxyID(p)
		if !slices.ContainsFunc(ps, func(n magpieNamedProxy) bool { return n.ID == id }) {
			return fmt.Errorf("the saved proxy %q isn't there", id)
		}
		return nil
	}
	return validateMagpieProxy(p)
}

func validateMagpieProxy(p string) error {
	p = strings.TrimSpace(p)
	if p == "" || p == "direct" {
		return nil
	}
	if isMagpieProxyRef(p) {
		// a saved proxy: one that is there now
		return validateMagpieProxyIn(p, nil)
	}
	raw := p
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	if IsSSHAddress(raw) {
		// a login goes with it, which an address alone can't hold
		return fmt.Errorf("an SSH server is added as a saved proxy: Settings › Network and sharing › Add proxy › SSH")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !slices.Contains([]string{"http", "https", "socks5", "socks5h"}, u.Scheme) {
		return fmt.Errorf("proxy must look like http://127.0.0.1:7890 or socks5://127.0.0.1:1080")
	}
	return nil
}

func MagpieWayOut(w string) bool {
	if len(w) == 2 && w[0] >= 'A' && w[0] <= 'Z' && w[1] >= 'A' && w[1] <= 'Z' {
		return true
	}
	if _, err := netip.ParseAddr(w); err == nil {
		return true
	}
	_, err := netip.ParsePrefix(w)
	return err == nil
}
