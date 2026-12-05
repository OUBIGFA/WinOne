//go:build windows

package ai

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Migration deliberately loads both bundled adapters. The source account's
// explicit package pin must not exclude the destination adapter in the worker.
func TestAccountMigrationDoesNotPinWorkerToOldPlugin(t *testing.T) {
	if os.Getenv("WINONE_AI_MIGRATION_PROCESS_TEST") != "1" {
		t.Skip("explicit ordinary-user AI worker protocol check")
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
