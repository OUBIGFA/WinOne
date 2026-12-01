//go:build windows

package ai

import (
	"context"
	"path/filepath"
	"testing"
)

func TestSettingsPersistIncompleteConnectionsBeforeUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	c := s.Configuration()
	c.Providers = []Provider{{ID: "editing", AuthMode: "api-key", Protocol: "chat"}}
	for _, edit := range []struct{ name, address string }{{"", ""}, {"My service", ""}, {"My service", "https://"}, {"My service", "https://example.invalid/v1"}} {
		c.Providers[0].Name, c.Providers[0].BaseURL = edit.name, edit.address
		c, err = s.SaveConfiguration(c, nil)
		if err != nil {
			t.Fatalf("editing %q / %q cannot be saved: %v", edit.name, edit.address, err)
		}
		reopened, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		p := reopened.Configuration().Providers[0]
		if p.Name != edit.name || p.BaseURL != edit.address {
			t.Fatalf("input did not survive reopening: %+v", p)
		}
	}
}

func TestIncompleteSavedConnectionCannotExecute(t *testing.T) {
	for _, address := range []string{"", "https://", "ftp://example.invalid", "https://user@example.invalid", "https://example.invalid/?secret=x", "https://example.invalid/#x", "https://example.invalid/v1/chat/completions"} {
		t.Run(address, func(t *testing.T) {
			s, err := Open(filepath.Join(t.TempDir(), "ai.json"))
			if err != nil {
				t.Fatal(err)
			}
			c := s.Configuration()
			c.Providers = []Provider{{ID: "editing", Name: "Editing", AuthMode: "api-key", Protocol: "chat", BaseURL: address, Models: []string{"m"}}}
			c.Tasks["default"] = Selection{Provider: "editing", Model: "m"}
			if _, err := s.SaveConfiguration(c, nil); err != nil {
				t.Fatal(err)
			}
			if _, _, err := s.ForTaskKeys("chat", nil); err == nil {
				t.Fatal("unfinished connection reached task execution")
			}
			if _, _, err := s.ProviderKeysForModels("editing"); err == nil {
				t.Fatal("unfinished connection reached discovery")
			}
			if _, err := (ModelConnectionDraft{Protocol: "chat", BaseURL: address}).Provider("editing"); err == nil {
				t.Fatal("draft bypassed connection validation")
			}
			if _, err := (Translator{}).Models(context.Background(), c.Providers[0], ""); err == nil {
				t.Fatal("direct discovery bypassed connection validation")
			}
		})
	}
}
