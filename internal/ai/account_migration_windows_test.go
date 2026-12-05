//go:build windows

package ai

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Migration deliberately loads both bundled adapters. The source account's
// explicit package pin must not exclude the destination adapter in the worker.
func TestAccountMigrationDoesNotPinWorkerToOldPlugin(t *testing.T) {
	// Hosted Windows runners can have an elevated desktop too. Run this
	// protocol fixture with a restricted token instead of bypassing the
	// production refusal to launch an elevated AI/browser runtime.
	if windows.GetCurrentProcessToken().IsElevated() {
		if os.Getenv("WINONE_MIGRATION_LIMITED_CHILD") == "1" {
			t.Fatal("migration fixture is still elevated")
		}
		var source, limited windows.Token
		if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &source); err != nil {
			t.Fatal(err)
		}
		defer source.Close()
		// LUA_TOKEN is documented by CreateRestrictedToken; it removes the
		// administrator authority only from this newly owned test process.
		ok, _, err := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken").Call(uintptr(source), 4, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&limited)))
		if ok == 0 {
			t.Fatal(err)
		}
		defer limited.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAccountMigrationDoesNotPinWorkerToOldPlugin$", "-test.v")
		command.Env = append(os.Environ(), "WINONE_MIGRATION_LIMITED_CHILD=1")
		command.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(limited), CreationFlags: windows.CREATE_NO_WINDOW}
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("ordinary-user migration fixture: %v\n%s", err, output)
		}
		return
	}
	t.Setenv("WINONE_MIGRATION_TEST_PEER", "1")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runtime := Translator{Executable: executable, DataDirectory: filepath.Join(t.TempDir(), "profile"), AccountBackend: "plugin", AccountPlugin: "@magpie-community/opencode-antigravity-auth"}
	raw, err := runtime.MoveAntigravityAccounts(t.Context(), Provider{Agent: "antigravity", AgentBackend: "plugin", AgentPlugin: runtime.AccountPlugin})
	if err != nil {
		// Preserve the underlying process failure when a host cannot run this
		// fixture; the public migration response intentionally hides details.
		probe, cause := runtime.invoke(t.Context(), map[string]string{"operation": "accounts.move-agy"})
		t.Fatalf("%v; worker cause: %v; response: %s", err, cause, probe)
	}
	var reply struct{ Results []struct{ Plugin string } }
	if err := json.Unmarshal(raw, &reply); err != nil || len(reply.Results) != 1 || reply.Results[0].Plugin != "" {
		t.Fatalf("migration excluded its destination adapter: %s (%v)", raw, err)
	}
	if runtime.AccountPlugin != "@magpie-community/opencode-antigravity-auth" {
		t.Fatal("migration changed the ordinary account worker selection")
	}
}
