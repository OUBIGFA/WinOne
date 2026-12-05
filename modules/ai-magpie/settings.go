package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/pluginrt"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// The public configuration and the upstream runtime share field names. Extra
// WinOne UI properties are intentionally not written into Magpie's profile.
// Accept only the settings that still have an owner in WinOne. Old profile
// switches cannot revive routes, extensions, collection or model downloads.
func applyRuntimeSettings(in request) error {
	catalog.WinOneLivePaths = nil
	provider.WinOneResetSearchModels()
	gateway.WinOneTransportOnly = os.Getenv("WINONE_AI_TRANSPORT_ONLY") == "1"
	var retained struct {
		ClaudePrintMode     bool     `json:"claudePrintMode"`
		ClaudeNoExtraUsage  bool     `json:"claudeNoExtraUsage"`
		CodexClient         string   `json:"codexClient"`
		CodexResetDaysLeast int      `json:"codexResetDaysLeast"`
		CodexResetDaysMost  int      `json:"codexResetDaysMost"`
		ClaudeWaysOut       []string `json:"claudeWaysOut"`
		ClaudeRegionHold    bool     `json:"claudeRegionHold"`
		CodexAutoReset      []string `json:"codexAutoReset"`
		TimeZone            string   `json:"timeZone"`
		HideRequestText     bool     `json:"hideRequestText"`
		BareModelIDs        bool     `json:"bareModelIDs"`
		BareModelIDsOnly    bool     `json:"bareModelIDsOnly"`
	}
	if len(in.MagpieSettings) > 0 && string(in.MagpieSettings) != "null" {
		if err := json.Unmarshal(in.MagpieSettings, &retained); err != nil {
			return errors.New("invalid AI settings")
		}
	}
	s := settings.Settings{NoStats: true, NoUsageStats: true, NoWSLAgents: true, RedactModelOff: true, ClaudePrintMode: retained.ClaudePrintMode, SessionReads: &settings.SessionReads{Asked: true}}
	s.ClaudeNoExtraUsage = retained.ClaudeNoExtraUsage
	if !slices.Contains(settings.CodexClients, retained.CodexClient) {
		return errors.New("invalid Codex client")
	}
	s.CodexClient = retained.CodexClient
	s.CodexResetDaysLeast, s.CodexResetDaysMost = retained.CodexResetDaysLeast, retained.CodexResetDaysMost
	s.ClaudeWaysOut = slices.Clone(retained.ClaudeWaysOut)
	s.ClaudeRegionHold = retained.ClaudeRegionHold
	s.CodexAutoReset = slices.Clone(retained.CodexAutoReset)
	// WinOne's account workers are request-owned. Only the gateway's exhausted
	// week path runs here; no autonomous expiry poller or external Codex client.
	if len(s.CodexAutoReset) > 0 {
		s.CodexAutoResetOnly = map[string]string{}
		for _, user := range s.CodexAutoReset {
			s.CodexAutoResetOnly[strings.ToLower(user)] = provider.ResetCaseWeek
		}
	}
	for _, w := range s.ClaudeWaysOut {
		if !settings.WayOut(w) {
			return errors.New("invalid Claude egress")
		}
	}
	if retained.TimeZone != "" && !settings.ValidTimeZone(retained.TimeZone) {
		return errors.New("invalid AI time zone")
	}
	s.TimeZone, s.HideRequestText = retained.TimeZone, retained.HideRequestText
	s.BareModelIDs, s.BareModelIDsOnly = retained.BareModelIDs, retained.BareModelIDs && retained.BareModelIDsOnly
	if !gateway.WinOneTransportOnly {
		s.GatewayConversations = settings.WinOneGatewayRecording()
	}
	settings.WinOneUse(s)
	// Upstream caches model resolution briefly between requests. Host-owned
	// snapshots have no provider-file write to invalidate that cache.
	provider.Changed()
	// No runtime plugin registry is loaded. Key budgets use the fixed core
	// limiter; the account adapters are individually verified on demand.
	pluginrt.WinOneUse(pluginrt.File{Preset: pluginrt.PresetEssentials})
	return nil
}

// The worker must outlive both the drawing and the optional returned image
// download. Magpie still bounds each phase by the user's ImageWait setting.
func workerRequestWait(in request) time.Duration {
	if in.Operation == "" || in.Operation == "generate" {
		// Model turns use the gateway's original header and stall guards.
		// Their Host-owned Job Object handles caller cancellation and exit.
		return 0
	}
	if in.Operation == "gateway" {
		if in.GatewayPath == "/v1/images/generations" || in.GatewayPath == "/v1/images/edits" {
			return 2*settings.Load().ImageWait() + time.Minute
		}
		return 10 * time.Minute
	}
	if in.Operation == "accounts.signin" || in.Operation == "plans.signin" {
		return 10 * time.Minute
	}
	if in.Operation == "accounts.warm-all" {
		return 0
	}
	if in.Operation == "accounts.import" || in.Operation == "accounts.warm-now" || in.Operation == "accounts.move-agy" {
		return 3 * time.Minute
	}
	return 90 * time.Second
}

func workerRequestContext(parent context.Context, in request) (context.Context, context.CancelFunc) {
	if in.Operation == "plugins.install" {
		return context.WithTimeout(parent, 5*time.Minute)
	}
	if wait := workerRequestWait(in); wait > 0 {
		return context.WithTimeout(parent, wait)
	}
	return context.WithCancel(parent)
}

// installModelPreferences feeds the exact upstream preference maps before its
// gateway takes a settings snapshot. SameAs groups pricing/metadata; Wires is
// separately the name sent to the vendor and never rewrites the picker ID.
func installModelPreferences(pid, model string, m modelMetadata) error {
	if _, initialized := settings.WinOneLoad(); !initialized {
		settings.WinOneUse(settings.Load())
	}
	return settings.WinOneEdit(func(s *settings.Settings) error {
		id := pid + "/" + model
		// Upstream maps the listed ID to the vendor ID, not the reverse. Remove
		// the previous alias too so a catalog refresh can clear or rename it.
		for listed, own := range s.ModelIDs {
			if strings.HasPrefix(listed, pid+"/") && own == model {
				clearModelPreferences(s, listed)
				provider.WinOneSetSearchModel(listed, false)
			}
		}
		if m.Alias != "" {
			id = pid + "/" + m.Alias
		}
		// Replace this model's complete override, including cleared fields during
		// catalog hot updates; unrelated models retain their settings.
		clearModelPreferences(s, id)
		if m.Alias != "" {
			if s.ModelIDs == nil {
				s.ModelIDs = map[string]string{}
			}
			s.ModelIDs[id] = model
		}
		// Keep the upstream merge/signing semantics: these apply only to this model,
		// never to a model-list request or to another provider's auxiliary call.
		if len(m.Headers) > 0 {
			if s.ModelHeaders == nil {
				s.ModelHeaders = map[string]map[string]string{}
			}
			s.ModelHeaders[id] = m.Headers
		}
		provider.WinOneSetSearchModel(id, m.Searches)
		if m.Same != "" {
			if s.ModelSameAs == nil {
				s.ModelSameAs = map[string]string{}
			}
			s.ModelSameAs[id] = m.Same
		}
		if m.UpstreamName != "" {
			if s.ModelWires == nil {
				s.ModelWires = map[string]string{}
			}
			s.ModelWires[id] = m.UpstreamName
		}
		if m.API != "" {
			if s.ModelAPIs == nil {
				s.ModelAPIs = map[string]string{}
			}
			s.ModelAPIs[id] = m.API
		}
		if prompt := strings.TrimSpace(m.SystemPrompt); prompt != "" {
			// These are the original modelsystem.go document bounds. Runtime
			// composition is still provider.ModelSystemPrompt in the gateway.
			if len(prompt) > 64<<10 || strings.ContainsRune(prompt, 0) {
				return errors.New("invalid model system prompt")
			}
			if s.ModelSystemPrompts == nil {
				s.ModelSystemPrompts = map[string]string{}
			}
			s.ModelSystemPrompts[id] = prompt
		}
		if m.Kind != "" {
			p, err := provider.Find(pid)
			if err != nil {
				return err
			}
			if !p.MarksKinds() || m.Kind != provider.KindImage && m.Kind != provider.KindVideo {
				return errors.New("this provider cannot use the selected model kind")
			}
			if s.ModelKinds == nil {
				s.ModelKinds = map[string]string{}
			}
			s.ModelKinds[id] = m.Kind
		}
		if m.Efforts != nil {
			all := m.Levels
			if p, err := provider.Find(pid); err == nil && len(all) == 0 {
				all = p.Known(model)
			}
			if kept := provider.WinOneEffortsKept(all, m.Efforts); len(kept) > 0 && !slices.Equal(kept, all) {
				if s.ModelEfforts == nil {
					s.ModelEfforts = map[string][]string{}
				}
				s.ModelEfforts[id] = kept
			} else {
				delete(s.ModelEfforts, id)
			}
		}
		// "No reasoning" is upstream's reasonless model (SetModelReasonless):
		// it offers no levels and the gateway sends no reasoning field.
		if m.Reasoning != nil && !*m.Reasoning {
			if s.ModelReasonless == nil {
				s.ModelReasonless = map[string]bool{}
			}
			s.ModelReasonless[id] = true
			delete(s.ModelEfforts, id)
		} else {
			delete(s.ModelReasonless, id)
		}
		if m.Vision != nil {
			if s.ModelImages == nil {
				s.ModelImages = map[string]bool{}
			}
			s.ModelImages[id] = *m.Vision
		}
		if m.MaxTokens > 0 {
			if s.ModelOutputs == nil {
				s.ModelOutputs = map[string]int{}
			}
			s.ModelOutputs[id] = m.MaxTokens
		}
		if m.Tier == "priority" || m.Tier == "ultrafast" {
			if s.ModelTiers == nil {
				s.ModelTiers = map[string]string{}
			}
			s.ModelTiers[id] = m.Tier
		}
		// Only legacy percentage settings need a conversion. Read the model's
		// real upstream window when its discovered default is no longer an
		// override; new edits store Magpie's token threshold directly.
		window := cmp.Or(m.ContextWindow, m.ListedContextWindow)
		if m.CompactionPercent > 0 && window == 0 {
			if p, err := provider.Find(pid); err == nil {
				for _, listed := range p.Available() {
					if listed.ID == model {
						window = p.WindowOf(listed)
						break
					}
				}
			}
		}
		limits := modelLimitSnapshot(provider.Provider{ID: pid}, strings.TrimPrefix(id, pid+"/"), m, window)
		if threshold := limits.ModelCompacts[id]; threshold > 0 {
			if s.ModelCompacts == nil {
				s.ModelCompacts = map[string]int{}
			}
			s.ModelCompacts[id] = threshold
		}
		if m.Price != nil {
			price := settings.StatedPrice(*m.Price)
			if err := settings.CheckModelPrice(id, price); err != nil {
				return err
			}
			if s.ModelPrices == nil {
				s.ModelPrices = map[string]settings.ModelPrice{}
			}
			s.ModelPrices[id] = price
		}
		return nil
	})
}

// Renaming or clearing an alias retires all of its overrides. Otherwise a
// later model using that name inherits the previous model's request headers.
func clearModelPreferences(s *settings.Settings, id string) {
	delete(s.ModelNames, id)
	delete(s.ModelHeaders, id)
	delete(s.ModelSameAs, id)
	delete(s.ModelWires, id)
	delete(s.ModelAPIs, id)
	delete(s.ModelSystemPrompts, id)
	delete(s.ModelKinds, id)
	delete(s.ModelOutputs, id)
	delete(s.ModelTiers, id)
	delete(s.ModelCompacts, id)
	delete(s.ModelPrices, id)
	delete(s.ModelIDs, id)
	delete(s.ModelEfforts, id)
	delete(s.ModelImages, id)
	delete(s.ModelReasonless, id)
}

func testModels(ctx context.Context, in request, output io.Writer) error {
	var p provider.Provider
	if in.Agent != "" {
		a, err := findAccount(ctx, in.Agent)
		if err != nil {
			return err
		}
		p = *a
		p.LimitRestOff = in.LimitRestOff
		if err := applyProviderPreferences(&p, in); err != nil {
			return err
		}
	} else {
		var err error
		p, err = configuredProvider(in)
		if err != nil {
			return err
		}
		provider.WinOneProviders = []provider.Provider{p}
	}
	if !slices.Contains([]string{"", "codex", "claude-code"}, in.TestClient) {
		return errors.New("unsupported test client")
	}
	for id, m := range in.ModelPreferences {
		if err := installModelPreferences(p.ID, id, m); err != nil {
			return err
		}
	}
	ctx = provider.TestAs(ctx, in.TestClient)
	var results []provider.Result
	if len(in.TestModels) > 0 {
		results = p.TestModels(ctx, in.TestModels)
	} else {
		results = p.Test(ctx)
	}
	// The vendor error body can echo a secret. Keep the status, model and
	// timing; return a bounded generic failure instead of upstream text.
	for i := range results {
		if results[i].Error != "" {
			results[i].Error = "Model connectivity test failed"
		}
	}
	return json.NewEncoder(output).Encode(map[string]any{"results": results, "clients": p.TestClients()})
}

// Same-provider models can be described to the upstream bridge without ever
// letting an unknown JSON setting become a provider's endpoint or credential.
type auxiliaryProvider struct {
	provider.Provider
	CatalogPath    string                   `json:"catalogPath,omitempty"`
	KeyIDs         map[string]string        `json:"keyIDs,omitempty"`
	AccountKind    string                   `json:"accountKind,omitempty"`
	Metadata       map[string]modelMetadata `json:"metadata,omitempty"`
	ModelNames     map[string]string        `json:"modelNames,omitempty"`
	DecisionSource *request                 `json:"decisionSource,omitempty"`
	NativeSource   *request                 `json:"nativeSource,omitempty"`
	NativeKeys     []provider.KeyAccount    `json:"nativeKeys,omitempty"`
}

func installAuxiliaryProviders(in request) error {
	for _, p := range in.AuxiliaryProviders {
		if p.CatalogPath != "" {
			if catalog.WinOneLivePaths == nil {
				catalog.WinOneLivePaths = map[string]string{}
			}
			catalog.WinOneLivePaths[p.ID] = p.CatalogPath
		}
		for key, id := range p.KeyIDs {
			provider.WinOneKeyIdentity(key, id)
		}
		if strings.ContainsAny(p.ID, "/\\\x00") || p.ID == "" {
			return errors.New("invalid auxiliary provider")
		}
		if slices.ContainsFunc(provider.WinOneProviders, func(x provider.Provider) bool { return x.ID == p.ID }) {
			continue
		}
		// Context windows live on Magpie's provider, not its global model
		// settings map. Carry them into the outer router too, so discovery,
		// Ollama show and automatic group selection use the same saved limit.
		for id, metadata := range p.Metadata {
			if metadata.ContextWindow > 0 {
				if p.Contexts == nil {
					p.Contexts = map[string]int{}
				}
				p.Contexts[id] = metadata.ContextWindow
			}
			if metadata.Alias != "" && p.Contexts[id] > 0 {
				p.Contexts[metadata.Alias] = p.Contexts[id]
			}
		}
		if p.NativeSource != nil {
			rememberGatewayKeySlots(p.ID, *p.NativeSource)
			actual, err := configuredProvider(*p.NativeSource)
			if err != nil {
				return err
			}
			actual.Name, actual.Icon, actual.Models, actual.Contexts = p.Name, p.Icon, p.Models, p.Contexts
			if len(p.NativeSource.Keys) == 0 {
				actual.Keys = p.NativeKeys
				actual.KeySpendCaps, actual.KeyOwnBalances = p.KeySpendCaps, p.KeyOwnBalances
				actual.KeyPriceRates, actual.KeyRateFactors = p.KeyPriceRates, p.KeyRateFactors
			}
			// Custom providers are real upstream providers in this process.
			// Only independently authenticated account profiles need a bridge.
			p.Provider = actual
			if gateway.WinOneNativeProviders == nil {
				gateway.WinOneNativeProviders = map[string]provider.Provider{}
			}
			gateway.WinOneNativeProviders[p.ID] = actual
		}
		provider.WinOneProviders = append(provider.WinOneProviders, p.Provider)
		if p.DecisionSource != nil {
			source := *p.DecisionSource
			source.Key = "winone-capability-check"
			actual, err := configuredProvider(source)
			if err != nil {
				return err
			}
			if gateway.WinOneDecisionProviders == nil {
				gateway.WinOneDecisionProviders = map[string]bool{}
			}
			gateway.WinOneDecisionProviders[p.ID] = gateway.WinOneCanDecide(actual)
		}
		// A bridge remains an HTTP provider: attaching an Account would bypass
		// its private transport. Only the onProvider context needs its kind.
		if p.AccountKind != "" {
			provider.WinOneAccountKind(p.ID, p.AccountKind)
			if gateway.WinOneMiddlewareAccounts == nil {
				gateway.WinOneMiddlewareAccounts = map[string]string{}
			}
			gateway.WinOneMiddlewareAccounts[p.ID] = p.AccountKind
		}
		for id, m := range p.Metadata {
			if err := installModelPreferences(p.ID, id, m); err != nil {
				return err
			}
		}
		if err := installModelNames(p.ID, p.ModelNames, p.Metadata); err != nil {
			return err
		}
	}
	return nil
}

// Names are display preferences, separate from both public IDs and vendor IDs.
// Replace the provider's names so clearing a name also updates a live catalog.
func installModelNames(pid string, names map[string]string, metadata map[string]modelMetadata) error {
	return settings.WinOneEdit(func(s *settings.Settings) error {
		for id := range s.ModelNames {
			if strings.HasPrefix(id, pid+"/") {
				delete(s.ModelNames, id)
			}
		}
		if s.ModelNames == nil {
			s.ModelNames = map[string]string{}
		}
		for model, name := range names {
			if alias := metadata[model].Alias; alias != "" {
				model = alias
			}
			if name != "" {
				s.ModelNames[pid+"/"+model] = name
			}
		}
		return nil
	})
}
