//go:build windows

package ai

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSaveRejectsInvalidProviderOptionsWithoutChangingSettings(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ai.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := s.Configuration()
	c.Providers = []Provider{{ID: "one", Name: "One", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://one.invalid/v1", Models: []string{"model"}, KeyPolicy: &KeyPolicy{MaxAttempts: 2}}}
	saved, err := s.SaveConfiguration(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Returned data is owned by its reader, including compatibility records.
	saved.Providers[0].KeyPolicy.MaxAttempts = 99
	if s.Configuration().Providers[0].KeyPolicy.MaxAttempts != 2 {
		t.Fatal("save result changed stored key policy")
	}
	draft := s.Configuration()
	draft.Providers[0].PriceRate = math.NaN()
	if _, err = s.SaveConfiguration(draft, nil); err == nil {
		t.Fatal("invalid provider settings were silently accepted")
	}
	if current := s.Configuration(); current.Revision != saved.Revision || current.Providers[0].PriceRate != 0 {
		t.Fatal("failed save changed configuration")
	}
}

// Independent WinOne IDs must not hide Devin's upstream retired-model
// migration. Other providers' models and account allowlists stay intact.
func TestDevinRetiredRouterPicksAreNotServed(t *testing.T) {
	c := Configuration{Engine: "llm", OCREngine: "local", Target: "auto", Providers: []Provider{
		{ID: "private-devin", Name: "Devin", AuthMode: "account", Agent: "devin", Models: []string{"Adaptive", "swe-2", "fusion"}, AvailableModels: []string{"Adaptive", "swe-2", "fusion"}, Delisted: []string{"FUSION"}, ModelMetadata: map[string]ModelMetadata{"Adaptive": {ContextWindow: 128000}}, ModelNames: map[string]string{"Adaptive": "Old router"}, ProviderPreferences: ProviderPreferences{AccountModels: map[string][]string{"user": {"adaptive"}}}},
		{ID: "relay", Name: "Relay", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://example.invalid/v1", Models: []string{"adaptive"}},
	}, Tasks: map[string]Selection{"default": {Provider: "private-devin", Model: "Adaptive"}}}
	got := cloneConfiguration(c)
	if !slices.Equal(got.Providers[0].Models, []string{"swe-2"}) || !slices.Equal(got.Providers[0].AvailableModels, []string{"swe-2"}) || len(got.Providers[0].Delisted) != 0 {
		t.Fatalf("retired Devin picks remain selectable: %+v", got.Providers[0])
	}
	if got.Tasks["default"] != (Selection{}) {
		t.Fatal("default task still selects a retired Devin router")
	}
	if !slices.Equal(got.Providers[0].AccountModels["user"], []string{"adaptive"}) || !slices.Equal(got.Providers[1].Models, []string{"adaptive"}) || len(c.Providers[0].Models) != 3 {
		t.Fatal("migration changed another provider, account scope or source snapshot")
	}
	if err := validateConfiguration(got); err != nil {
		t.Fatal("retired model's retained settings block ordinary saves", err)
	}
}

// Old provider and service fields must neither block startup nor reach a new
// worker. The same saved provider must still resolve its original credential.
func TestRetiredAISettingsDoNotReviveServicesOrLoseProviderKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	configuration := store.Configuration()
	configuration.Engine = "llm"
	configuration.Providers = []Provider{{ID: "saved", Name: "Saved", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://example.invalid/v1", Models: []string{"model"}}}
	configuration.Tasks["default"] = Selection{Provider: "saved", Model: "model"}
	key := "isolated-fixture-key"
	if _, err := store.SaveConfiguration(configuration, map[string]*string{"saved": &key}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var old map[string]any
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	prior := old["configuration"].(map[string]any)
	prior["magpieSettings"] = map[string]any{"redact": true, "builtinPreset": "all", "builtinPlugins": map[string]any{"routing": map[string]any{"enabled": true}}, "requestArchiveLocal": true, "noStats": false}
	provider := prior["providers"].([]any)[0].(map[string]any)
	provider["unredacted"], provider["autoGroupSkip"] = true, []any{"all"}
	data, err = json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal("legacy configuration blocked startup", err)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || string(unchanged) != string(data) {
		t.Fatal("opening legacy settings rewrote user data", err)
	}
	preferences, savedKey, err := reopened.ForTask("chat", nil)
	if err != nil || savedKey != key || preferences.ProviderID != "saved" || preferences.Model != "model" {
		t.Fatalf("retained provider no longer resolves: %+v, %v", preferences, err)
	}
	snapshot, err := json.Marshal(reopened.Configuration())
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"builtinPlugins", "builtinPreset", "requestArchiveLocal", "unredacted", "autoGroupSkip", "\"redact\""} {
		if strings.Contains(string(snapshot), removed) {
			t.Fatalf("retired setting remained in the executable configuration: %s", removed)
		}
	}
	if preferences.MagpieSettings == nil || !preferences.MagpieSettings.NoStats || !preferences.MagpieSettings.NoUsageStats {
		t.Fatal("retired collection switches reached the worker")
	}
}

func TestLargeModelCatalogPersistsAll2500ModelsAndMetadata(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ai.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := s.Configuration()
	p := Provider{ID: "large", Name: "Large catalog", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://example.invalid/v1", ModelNames: map[string]string{}, ModelFree: map[string]bool{}, ModelMetadata: map[string]ModelMetadata{}}
	for i := range 2500 {
		id := fmt.Sprintf("model-%04d", i)
		p.Models = append(p.Models, id)
		p.AvailableModels = append(p.AvailableModels, id)
		p.ModelNames[id] = id
		p.ModelFree[id] = i%2 == 0
		p.ModelMetadata[id] = ModelMetadata{ContextWindow: 32768}
	}
	c.Providers = []Provider{p}
	if _, err = s.SaveConfiguration(c, nil); err != nil {
		t.Fatal("2500 models must not be truncated or rejected", err)
	}
	reopened, err := Open(s.path)
	if err != nil {
		t.Fatal(err)
	}
	saved := reopened.Configuration().Providers[0]
	if len(saved.Models) != 2500 || len(saved.AvailableModels) != 2500 || len(saved.ModelNames) != 2500 || len(saved.ModelFree) != 2500 || len(saved.ModelMetadata) != 2500 {
		t.Fatal("large model metadata was lost")
	}
}

func TestEmptyAIOverrideDoesNotFallBackToGoogle(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "ai.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.ForTaskKeys("translate", &Selection{}); err == nil {
		t.Fatal("missing AI model unexpectedly used the built-in translator")
	}
	preferences, _, err := store.ForTaskKeys("translate", nil)
	if err != nil || preferences.Engine != "google" {
		t.Fatal("normal screenshot translation lost its built-in engine", err)
	}
}

func TestPluginAccountBackendSurvivesSaveAndTaskSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var provider Provider
	if err := json.Unmarshal([]byte(`{"id":"cline-service","name":"Cline","authMode":"account","agent":"cline","agentBackend":"plugin","models":["test-model"]}`), &provider); err != nil {
		t.Fatal(err)
	}
	configuration := store.Configuration()
	configuration.Engine = "llm"
	configuration.Providers = []Provider{provider}
	configuration.Tasks["default"] = Selection{Provider: "cline-service", Model: "test-model"}
	if _, err := store.SaveConfiguration(configuration, nil); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range []string{"translate", "ocr", "chat"} {
		selection := Selection{Provider: "cline-service", Model: "test-model"}
		preferences, key, err := store.ForTask(task, &selection)
		if err != nil || key != "" {
			t.Fatalf("account route: %v", err)
		}
		encoded, _ := json.Marshal(preferences)
		var fields map[string]any
		if json.Unmarshal(encoded, &fields) != nil || fields["agentBackend"] != "plugin" {
			t.Fatalf("%s lost its plugin connection: %s", task, encoded)
		}
	}
}

func TestTaskOnlyConfigurationRetainsAValidLegacyProjection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	s, _ := Open(path)
	c := s.Configuration()
	c.Engine = "llm"
	c.Providers = []Provider{{ID: "one", Name: "One", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://one.example/v1", Models: []string{"m"}}}
	c.Tasks["translate"] = Selection{Provider: "one", Model: "m"}
	key := "fixture-key"
	if _, err := s.SaveConfiguration(c, map[string]*string{"one": &key}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var legacy stored
	if err := json.Unmarshal(data, &legacy); err != nil {
		t.Fatal(err)
	}
	legacy.SchemaVersion = 0
	legacy.Configuration = nil
	legacy.ProtectedKeys = nil
	data, _ = json.Marshal(legacy)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal("legacy version cannot read projected settings", err)
	}
	p, secret, err := reopened.ForRequest()
	if err != nil || p.Model != "m" || secret != key {
		t.Fatal("legacy projection lost its model/credential", err)
	}
}

func TestOversizedConfigurationCannotCreateAnUnreadableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	s, _ := Open(path)
	c := s.Configuration()
	for provider := 0; provider < 32; provider++ {
		models := []string{}
		for model := 0; model < 128; model++ {
			models = append(models, fmt.Sprintf("%03d-", model)+strings.Repeat("x", 252))
		}
		c.Providers = append(c.Providers, Provider{ID: fmt.Sprintf("p%d", provider), Name: fmt.Sprintf("Provider %d", provider), AuthMode: "api-key", Protocol: "chat", BaseURL: "https://example.invalid/v1", Models: models})
	}
	if _, err := s.SaveConfiguration(c, nil); err == nil {
		t.Fatal("oversized configuration was saved")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("failed save changed the settings file")
	}
}

func TestConfigurationMigratesLegacyAndRoutesTasksWithoutSharingKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := s.Snapshot()
	legacy.Engine = "llm"
	legacy.Model = "old-model"
	legacy.BaseURL = "https://old.example/v1"
	key := "legacy-secret"
	if _, err = s.Save(legacy, &key); err != nil {
		t.Fatal(err)
	}
	config := s.Configuration()
	if len(config.Providers) != 1 || config.Providers[0].Models[0] != "old-model" || !config.Providers[0].HasKey {
		t.Fatal("legacy service was not migrated")
	}
	config.Providers = append(config.Providers, Provider{ID: "second", Name: "Second", AuthMode: "api-key", Protocol: "responses", BaseURL: "https://second.example/v1", Models: []string{"fast", "vision"}})
	config.OCREngine = "ai"
	config.Tasks["ocr"] = Selection{Provider: "second", Model: "vision"}
	config.Tasks["chat"] = Selection{Provider: "second", Model: "fast"}
	newer := "separate-secret"
	saved, err := s.SaveConfiguration(config, map[string]*string{"second": &newer})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveConfiguration(config, nil); err == nil {
		t.Fatal("stale configuration was accepted")
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ task, provider, model, key string }{{"translate", "legacy", "old-model", key}, {"ocr", "second", "vision", newer}, {"chat", "second", "fast", newer}} {
		got, secret, e := s.ForTask(entry.task, nil)
		if e != nil || got.ProviderID != entry.provider || got.Model != entry.model || secret != entry.key {
			t.Fatalf("wrong %s route: %+v %v", entry.task, got, e)
		}
	}
	selected, secret, err := s.ForTask("chat", &Selection{Provider: "legacy", Model: "old-model"})
	if err != nil || selected.Model != "old-model" || secret != key {
		t.Fatal("window override failed", err)
	}
	if s.Configuration().Tasks["chat"].Model != "fast" {
		t.Fatal("window override changed the global task")
	}
	saved.Providers[0].Models[0] = "modified outside store"
	if s.Configuration().Providers[0].Models[0] != "old-model" {
		t.Fatal("snapshot exposed shared storage")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), key) || strings.Contains(string(data), newer) {
		t.Fatal("configuration persisted plaintext credentials")
	}
}

func TestConfigurationFallsBackFromMissingModelAndPreservesCredentials(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "ai.json"))
	config := s.Configuration()
	config.Providers = []Provider{{ID: "one", Name: "One", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://one.example/v1", Models: []string{"m"}}}
	config.Tasks["default"] = Selection{Provider: "one", Model: "m"}
	key := "saved-secret"
	config, err := s.SaveConfiguration(config, map[string]*string{"one": &key})
	if err != nil {
		t.Fatal(err)
	}
	invalid := s.Configuration()
	invalid.Providers = nil
	if _, err = s.SaveConfiguration(invalid, nil); err == nil {
		t.Fatal("referenced provider deletion accepted")
	}
	if got, secret, e := s.ForTask("chat", &Selection{Provider: "one", Model: "unknown"}); e != nil || got.Model != "m" || secret != key {
		t.Fatal("unconfigured model did not fall back to the saved default", e)
	}
	config.Providers[0].Name = "Renamed"
	if _, err = s.SaveConfiguration(config, nil); err != nil {
		t.Fatal(err)
	}
	_, got, err := s.ForTask("chat", nil)
	if err != nil || got != key {
		t.Fatal("rename lost credentials")
	}
}

func TestInvalidFeatureProviderFallsBackWithoutChangingSavedSelection(t *testing.T) {
	for _, reason := range []string{"deleted", "disabled", "model-disabled", "incomplete-address"} {
		t.Run(reason, func(t *testing.T) {
			store, err := Open(filepath.Join(t.TempDir(), "ai.json"))
			if err != nil {
				t.Fatal(err)
			}
			config := store.Configuration()
			config.Providers = []Provider{
				{ID: "default", Name: "Default", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://default.invalid/v1", Models: []string{"default-model"}},
				{ID: "custom", Name: "Custom", AuthMode: "api-key", Protocol: "chat", BaseURL: "https://custom.invalid/v1", Models: []string{"custom-model"}},
			}
			config.Tasks["default"] = Selection{Provider: "default", Model: "default-model"}
			selection := Selection{Provider: "custom", Model: "custom-model"}
			switch reason {
			case "deleted":
				config.Providers = config.Providers[:1]
			case "disabled":
				config.Providers[1].Off = true
			case "model-disabled":
				config.Providers[1].Models = nil
			case "incomplete-address":
				config.Providers[1].BaseURL = ""
			}
			key := "default-fixture-secret"
			if _, err = store.SaveConfiguration(config, map[string]*string{"default": &key}); err != nil {
				t.Fatal(err)
			}
			before, _ := os.ReadFile(store.path)
			for _, task := range []string{"chat", "translate", "ocr"} {
				got, secret, err := store.ForTask(task, &selection)
				if err != nil || got.ProviderID != "default" || got.Model != "default-model" || secret != key || got.Engine != "llm" {
					t.Fatalf("%s did not select the global AI default: provider=%s model=%s err=%v", task, got.ProviderID, got.Model, err)
				}
			}
			after, _ := os.ReadFile(store.path)
			if string(before) != string(after) || selection.Provider != "custom" {
				t.Fatal("runtime fallback changed saved configuration or the caller's selection")
			}
			config = store.Configuration()
			config.Providers[0].Off = true
			if _, err = store.SaveConfiguration(config, nil); err != nil {
				t.Fatal(err)
			}
			if _, _, err = store.ForTask("chat", &selection); err == nil {
				t.Fatal("invalid default must report an error")
			}
		})
	}
}

func TestAccountProfilesHaveIndependentScopesAndNoAPIKey(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "ai.json"))
	config := s.Configuration()
	config.Providers = []Provider{{ID: "account-a", Name: "Personal", AuthMode: "account", Agent: "codex", Models: []string{"m"}}, {ID: "account-b", Name: "Work", AuthMode: "account", Agent: "codex", Models: []string{"m"}}}
	config.Tasks["default"] = Selection{Provider: "account-a", Model: "m"}
	config.Tasks["chat"] = Selection{Provider: "account-b", Model: "m"}
	if _, err := s.SaveConfiguration(config, nil); err != nil {
		t.Fatal(err)
	}
	a, key, err := s.ForTask("default", nil)
	if err != nil || key != "" {
		t.Fatal(err)
	}
	b, key, err := s.ForTask("chat", nil)
	if err != nil || key != "" {
		t.Fatal(err)
	}
	runtime := Translator{DataDirectory: t.TempDir()}
	if runtime.ForProvider(a.ProviderID).DataDirectory == runtime.ForProvider(b.ProviderID).DataDirectory {
		t.Fatal("account profiles share their login directory")
	}
}
