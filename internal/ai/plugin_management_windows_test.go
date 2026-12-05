//go:build windows

package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInstalledPluginBindingSurvivesSaveReopenAndTaskSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config := store.Configuration()
	config.Engine = "llm"
	config.Providers = []Provider{{ID: "hy", Name: "Hy", AuthMode: "account", Protocol: "chat", Agent: "txhy-translate", AgentBackend: "plugin", AgentPlugin: "opencode-txhy-translate-auth", Models: []string{"hy"}}}
	config.Tasks["default"] = Selection{Provider: "hy", Model: "hy"}
	if _, err = store.SaveConfiguration(config, nil); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	preferences, _, err := store.ForTask("translate", nil)
	if err != nil || preferences.AgentPlugin != "opencode-txhy-translate-auth" {
		t.Fatalf("plugin binding lost: %+v %v", preferences, err)
	}
}

// The fixture uses the real Bun/OpenCode plugin API. Its fetch returns a local
// response so installation, auth and inference need no listener or vendor key.
func TestInstalledPluginSignsInAndGeneratesInPrivateProvider(t *testing.T) {
	executable := os.Getenv("WINONE_AI_PLUGIN_TEST_EXE")
	if executable == "" {
		t.Skip("explicit isolated AI bundle")
	}
	root := t.TempDir()
	fixture := filepath.Join(root, "fixture.mjs")
	source := `export default async()=>({
 config(c){c.provider??={};c.provider.winonefixture={name:"Fixture translation",npm:"@ai-sdk/openai-compatible",api:"https://fixture.invalid/v1",models:{m1:{name:"Fixture model",limit:{context:8192,output:1024}}}}},
 auth:{provider:"winonefixture",methods:[{type:"api",keyless:true,label:"Use fixture",authorize:async()=>({type:"success",key:"private-fixture-key"})}],loader:async(getAuth)=>{const auth=await getAuth();return {baseURL:"https://fixture.invalid/v1",apiKey:"fixture",fetch:async(input,init)=>{if(auth?.key!=="private-fixture-key")throw new Error("private auth missing");const body=JSON.parse(init?.body||"{}");if(body.stream)return new Response('data: '+JSON.stringify({id:"fixture",choices:[{index:0,delta:{role:"assistant",content:"fixture translation"},finish_reason:null}]})+'\n\ndata: '+JSON.stringify({id:"fixture",choices:[{index:0,delta:{},finish_reason:"stop"}]})+'\n\ndata: [DONE]\n\n',{status:200,headers:{"content-type":"text/event-stream"}});return new Response(JSON.stringify({id:"fixture",object:"chat.completion",choices:[{index:0,finish_reason:"stop",message:{role:"assistant",content:"fixture translation"}}]}),{status:200,headers:{"content-type":"application/json"}})}}}}
})`
	if err := os.WriteFile(fixture, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	runtime := Translator{Executable: executable, DataDirectory: filepath.Join(root, "data"), AccountBackend: "plugin"}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	installed, err := runtime.Plugins(ctx, "plugins.install", "", fixture)
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !strings.Contains(string(installed), `"id":"winonefixture"`) {
		t.Fatalf("provider missing: %s", installed)
	}
	catalog, err := runtime.Accounts(ctx, "accounts.catalog", "")
	if err != nil || !strings.Contains(string(catalog), `"id":"winonefixture"`) {
		t.Fatalf("catalog: %s %v", catalog, err)
	}
	private := runtime.ForProvider("fixture-one")
	done := false
	err = private.SignInMethod(ctx, "winonefixture", nil, make(chan string), func(raw json.RawMessage) {
		var event struct{ SignIn struct{ State string } }
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		if event.SignIn.State == "input" {
			t.Error("keyless login requested a key")
			cancel()
		}
		done = done || event.SignIn.State == "done"
	})
	if err != nil || !done {
		t.Fatalf("sign-in: done=%t %v", done, err)
	}
	account := Provider{ID: "fixture-one", Name: "Fixture", AuthMode: "account", Agent: "winonefixture", AgentBackend: "plugin", Protocol: "chat", Models: []string{"m1"}}
	models, err := runtime.Models(ctx, account, "")
	if err != nil || len(models) == 0 {
		t.Fatalf("models: %+v %v", models, err)
	}
	text, err := private.Generate(ctx, Preferences{Protocol: "chat", AuthMode: "account", Agent: "winonefixture", AgentBackend: "plugin", Model: "m1"}, "", Generation{Text: "hello"})
	if err != nil || text != "fixture translation" {
		raw, cause := private.invoke(ctx, map[string]any{"agent": "winonefixture", "agentBackend": "plugin", "protocol": "chat", "model": "m1", "text": "hello"})
		t.Logf("worker result: %s %v", raw, cause)
		t.Fatalf("generation %q: %v", text, err)
	}
	for _, dir := range []string{filepath.Join(runtime.DataDirectory, "plugin-manager"), runtime.ForProvider("fixture-two").DataDirectory} {
		if _, err := os.Stat(filepath.Join(dir, "config", "magpie", "plugin-auth.json")); !os.IsNotExist(err) {
			t.Fatal("authentication escaped its provider profile", err)
		}
	}
}
