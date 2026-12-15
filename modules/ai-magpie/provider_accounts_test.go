// Copied into the pinned provider package only for its integration tests.
package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/plugin"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Use the upstream migration fixture to verify the retained auth/import
// flow; WinOne's bundle selection must replace every installation attempt.
func TestWinOneOAuthAgyMoveKeepsOldAccountsWithoutInstalling(t *testing.T) {
	signIn(t)
	writePluginAuth(t, map[string]any{"antigravity": map[string]any{"type": "oauth", "refresh": "1//private-fixture|project", "access": "ya29.fixture", "accountId": "a@x.com"}})
	standInAgy(t, true)
	installPlugin = func(context.Context, string, string) error {
		return errors.New("external package installation was attempted")
	}
	plugin.WinOneUseMigrationBundles(nil)
	t.Cleanup(func() { plugin.WinOneUseMigrationBundles(nil) })
	if _, err := WinOneMoveToAgy(t.Context(), agyCLIMin); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("migration accepted a profile plugin outside the bundle: %v", err)
	}
	var entries []plugin.Entry
	for _, name := range []string{"@magpie-community/opencode-antigravity-auth", agyCLIPackage} {
		directory := t.TempDir()
		manifest, err := json.Marshal(map[string]string{"name": name})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "package.json"), manifest, 0600); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, plugin.Entry{Spec: directory})
	}
	plugin.WinOneUseMigrationBundles(entries)
	results, err := WinOneMoveToAgy(t.Context(), agyCLIMin)
	if err != nil || len(results) != 1 || results[0].Status != "added" || plugin.Auths("antigravity")["antigravity"] == nil {
		t.Fatalf("private upstream migration failed or removed old auth: %+v %v", results, err)
	}
	agyCLIMissing = func(string) string { return "Antigravity CLI" }
	installed := false
	installAgy = func(context.Context, string) error { installed = true; return nil }
	if _, err = WinOneMoveToAgy(t.Context(), agyCLIMin); err == nil || !strings.Contains(err.Error(), "install the official client first") || installed {
		t.Fatalf("missing agy was installed or hidden: installed=%v err=%v", installed, err)
	}
}

// Upstream's installer tests intentionally expect automatic CLI installation.
// WinOne reports the missing dependency instead, for both built-in/plugin flows.
func TestWinOneOAuthMissingClientNeverRunsAnInstaller(t *testing.T) {
	oldExe, oldInstaller := DevinExecutable, runInstaller
	DevinExecutable = func() string { return "" }
	called := false
	runInstaller = func(context.Context, agentCLI) ([]byte, error) { called = true; return nil, nil }
	t.Cleanup(func() { DevinExecutable, runInstaller = oldExe, oldInstaller })
	_, err := StartPluginSignIn("devin", 0, nil)
	if err == nil || !strings.Contains(err.Error(), "install the official client first") || called {
		t.Fatalf("missing CLI was not safely reported: called=%v err=%v", called, err)
	}
}

// Reauth must use the selected account's proxy for both backend paths.
func TestWinOneOAuthReauthenticationUsesAccountProxy(t *testing.T) {
	if os.Getenv("WINONE_NETWORK_TESTS") != "1" {
		t.Skip("network tests are excluded from automatic verification; set WINONE_NETWORK_TESTS=1 to run explicitly")
	}
	claudeHome(t)
	const user = "selected@example.invalid"
	setProxies(t, "codex", "http://127.0.0.1:9", map[string]string{user: "direct"})
	setProxies(t, "fakeco", "http://127.0.0.1:9", map[string]string{user: "direct"})
	previous := codexCallbackAddr
	codexCallbackAddr = "127.0.0.1:0"
	t.Cleanup(func() { codexCallbackAddr = previous })
	for _, backend := range []string{"builtin", "plugin"} {
		var state SignInState
		var err error
		if backend == "builtin" {
			state, err = StartSignInWith("codex", SignInOptions{User: user})
		} else {
			state, err = WinOneStartPluginSignIn(t.Context(), "fakeco", 0, nil, SignInOptions{User: user})
		}
		if err != nil {
			t.Fatal(err)
		}
		CancelSignIn(state.ID)
		if state.Proxy != "direct" {
			t.Fatalf("%s reauthentication used provider proxy %q", backend, state.Proxy)
		}
	}
}

func TestWinOneOAuthKeepsAccountInPrivateProfile(t *testing.T) {
	if os.Getenv("WINONE_NETWORK_TESTS") != "1" {
		t.Skip("network tests are excluded from automatic verification; set WINONE_NETWORK_TESTS=1 to run explicitly")
	}
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData/Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData/Local"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	token := func(claims map[string]any) string {
		value, _ := json.Marshal(claims)
		return "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString(value) + ".test-only"
	}
	idToken := token(map[string]any{"email": "winone-test@example.invalid", "exp": time.Now().Add(time.Hour).Unix(), "https://api.openai.com/auth": map[string]any{"chatgpt_account_id": "fixture-account", "chatgpt_plan_type": "plus"}})
	access := token(map[string]any{"exp": time.Now().Add(time.Hour).Unix()})
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("code") != "winone-test-code" || r.Form.Get("code_verifier") == "" {
			t.Error("OAuth did not carry its code and PKCE verifier")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": idToken, "access_token": access, "refresh_token": "test-only-refresh"})
	}))
	defer endpoint.Close()
	previousToken, previousCallback := codexTokenURL, codexCallbackAddr
	codexTokenURL = endpoint.URL
	codexCallbackAddr = "127.0.0.1:0"
	t.Cleanup(func() { codexTokenURL = previousToken; codexCallbackAddr = previousCallback })
	state, err := StartSignIn("codex")
	if err != nil {
		t.Fatal(err)
	}
	defer CancelSignIn(state.ID)
	location, err := url.Parse(state.URL)
	if err != nil {
		t.Fatal(err)
	}
	if location.Query().Get("code_challenge_method") != "S256" || location.Query().Get("state") == "" {
		t.Fatal("OAuth request lost its security parameters")
	}
	callback := location.Query().Get("redirect_uri") + "?code=winone-test-code&state=" + url.QueryEscape(location.Query().Get("state"))
	if err = SubmitSignInCallback(state.ID, callback); err != nil {
		t.Fatal(err)
	}
	completed, ok := SignInStatus(state.ID)
	if !ok || completed.State != "done" || completed.User != "winone-test@example.invalid" {
		t.Fatalf("sign in failed: %+v", completed)
	}
	if _, err = os.Stat(filepath.Join(home, ".codex", "auth.json")); err != nil {
		t.Fatal("account was not stored in the private agent home", err)
	}
	if accounts := Logins("codex"); len(accounts) != 1 || accounts[0].User != "winone-test@example.invalid" {
		t.Fatalf("account list mismatch: %+v", accounts)
	}
}
