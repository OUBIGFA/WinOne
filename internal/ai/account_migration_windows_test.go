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
	t.Setenv("WINONE_MIGRATION_TEST_PEER", "1")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runtime := Translator{Executable: executable, DataDirectory: filepath.Join(t.TempDir(), "profile"), AccountBackend: "plugin", AccountPlugin: "@magpie-community/opencode-antigravity-auth"}
	raw, err := runtime.MoveAntigravityAccounts(t.Context(), Provider{Agent: "antigravity", AgentBackend: "plugin", AgentPlugin: runtime.AccountPlugin})
	if err != nil {
		t.Fatal(err)
	}
	var reply struct{ Results []struct{ Plugin string } }
	if err := json.Unmarshal(raw, &reply); err != nil || len(reply.Results) != 1 || reply.Results[0].Plugin != "" {
		t.Fatalf("migration excluded its destination adapter: %s (%v)", raw, err)
	}
	if runtime.AccountPlugin != "@magpie-community/opencode-antigravity-auth" {
		t.Fatal("migration changed the ordinary account worker selection")
	}
}
