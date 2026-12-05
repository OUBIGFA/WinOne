//go:build windows

package ai

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run the explicitly supplied, reviewed example through its real auth and
// translation code. Only its vendor fetch is replaced with an in-memory reply;
// this test cannot contact Tencent or store real anonymous credentials.
func TestRequestedTranslationPluginOffline(t *testing.T) {
	executable, source := os.Getenv("WINONE_AI_PLUGIN_TEST_EXE"), os.Getenv("WINONE_AI_EXAMPLE_PLUGIN")
	if executable == "" || source == "" {
		t.Skip("explicit isolated bundle and reviewed example source")
	}
	root := t.TempDir()
	entry := filepath.Join(root, "example.mjs")
	sourceURL := (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(source)}).String()
	encoded, _ := json.Marshal(sourceURL)
	code := `globalThis.fetch=async(input,init)=>{const u=String(input);if(u.endsWith("/api/login/anon"))return Response.json({userId:"fixture-user",token:"fixture-token",maxAge:3600});if(u.endsWith("/api/v1/translate")){const p=JSON.parse(init.body);if(p.target_language!=="zh")throw new Error("target language lost");return Response.json({translated_text:"你好",detected_language:"en"})}throw new Error("Unexpected network request: "+u)};
const original=await import(` + string(encoded) + `);export const TranslationPlugin=original.TxhyTranslateAuthPlugin;`
	if err := os.WriteFile(entry, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	runtime := Translator{Executable: executable, DataDirectory: filepath.Join(root, "data"), AccountBackend: "plugin"}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	if _, err := runtime.Plugins(ctx, "plugins.install", "", entry); err != nil {
		t.Fatal(err)
	}
	private := runtime.ForProvider("hy")
	controls := make(chan string, 4)
	prompts, done := 0, false
	err := private.SignInMethod(ctx, "txhy-translate", nil, controls, func(raw json.RawMessage) {
		var value struct {
			SignIn struct {
				State  string
				Prompt struct{ Type string }
			}
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		if value.SignIn.State == "input" {
			prompts++
			if value.SignIn.Prompt.Type != "text" {
				t.Error("anonymous plugin requested a separate API key")
				cancel()
				return
			}
			controls <- ""
		}
		done = done || value.SignIn.State == "done"
	})
	if err != nil || !done || prompts != 1 {
		t.Fatalf("anonymous sign-in: %v done=%t prompts=%d", err, done, prompts)
	}
	models, err := runtime.Models(ctx, Provider{ID: "hy", AuthMode: "account", Agent: "txhy-translate", AgentBackend: "plugin", Protocol: "chat"}, "")
	// The plugin registers hy; its README's scene suffixes are optional manual
	// model references, not four independently advertised model definitions.
	if err != nil || len(models) != 1 || models[0].ID != "hy" {
		t.Fatalf("translation models: %+v %v", models, err)
	}
	text, err := private.Generate(ctx, Preferences{Protocol: "chat", AuthMode: "account", Agent: "txhy-translate", AgentBackend: "plugin", Model: "hy"}, "", Generation{Text: "Hello", System: "Translate to Simplified Chinese"})
	if err != nil || strings.TrimSpace(text) != "你好" {
		t.Fatalf("translation %q: %v", text, err)
	}
}
