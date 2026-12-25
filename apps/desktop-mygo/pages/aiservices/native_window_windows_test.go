//go:build windows

package aiservices

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/web"
)

func TestMain(m *testing.M) {
	if os.Getenv("WINONE_AI_NATIVE_WINDOW") != "1" {
		os.Exit(m.Run())
	}
	profile := os.Getenv("WINONE_AI_NATIVE_PROFILE")
	if !filepath.IsAbs(profile) || !strings.Contains(filepath.ToSlash(profile), "/_temp/") {
		fmt.Fprintln(os.Stderr, "原生 AI 窗口测试需要仓库内的隔离目录")
		os.Exit(1)
	}
	mygo.App.SetName("WinOne AI Native Checks")
	if err := web.Register(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	mygo.App.SetPath(mygo.PathUserData, filepath.Join(profile, "native-window"))
	mygo.App.OnWindowAllClosed(func() {})
	code := 1
	mygo.App.WhenReady(func() { go func() { code = m.Run(); mygo.App.Quit() }() })
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

func TestRealNativeAIWindowsNeedNoWebViewForBuiltInPages(t *testing.T) {
	if os.Getenv("WINONE_AI_NATIVE_WINDOW") != "1" {
		t.Skip("explicit repository-private desktop")
	}
	p, h, _, _ := nativeAIWithRuntime(t)
	var window *mygo.Window
	dark := false
	webviews, frames := 0, 0
	var section func()
	mygo.RunOnMain(func() {
		window = mygo.NewWindow(mygo.WindowOptions{Title: "WinOne AI native verification", Width: 1000, Height: 900, Hidden: true, Content: ui.View(bindui.View(func() {
			c := ui.Current()
			c.SetTheme(kit.Theme(c.Preferences(), dark))
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20)).Children(func() {
				if section != nil {
					section()
				} else {
					p.View()
				}
			})
			frames++
		}))})
		h.Env.Post = func(fn func()) {
			mygo.RunOnMain(func() {
				if !window.IsDestroyed() {
					window.Update(bindui.Action(fn))
				}
			})
		}
		h.Env.WebViews = func(options mygo.WebViewOptions) (*mygo.WebView, error) {
			webviews++
			return window.NewWebView(options)
		}
		window.Show()
	})
	defer mygo.RunOnMain(func() { p.Close(); window.Destroy() })
	await := func(check func() bool) {
		t.Helper()
		until := time.Now().Add(15 * time.Second)
		for time.Now().Before(until) {
			ready := false
			mygo.RunOnMain(func() { ready = check() })
			if ready {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("原生 AI 页面未在限定时间内完成绘制")
	}
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		for _, night := range []bool{false, true} {
			for _, width := range []int{1000, 560} {
				// Use actual Windows rendering for every rebuilt section, not
				// only each page's default tab. Policy APIs keep the private runtime.
				for scene := 0; scene < 14; scene++ {
					before := 0
					mygo.RunOnMain(func() {
						i18n.SetLocale(locale)
						dark = night
						window.SetContentSize(width, 900)
						section = nil
						if scene < 4 {
							p.switchTab([]int{tabHome, tabCustom, tabAccounts, tabGateway}[scene])
						}
						if scene >= 4 && scene < 10 {
							pr := &p.draft.Value.Providers[0].Value
							ed := newEditor(p, pr, pr.ID)
							ed.preferenceTab = scene - 4
							section = func() { ed.preferences(pr, false) }
						}
						if scene >= 10 {
							pr := &p.draft.Value.Providers[0].Value
							ed := newEditor(p, pr, pr.ID)
							ed.models.editing = pr.Models[0]
							ed.models.settingsTab = scene - 10
							section = func() { ed.models.settings(pr, false) }
						}
						before = frames

						window.Update(bindui.Refresh)
					})
					await(func() bool {
						return frames > before && !p.gateway.runtimeLoading && !p.gateway.loading && !p.gateway.access.api.busy && !p.gateway.history.api.busy
					})
					frame, err := window.CapturePage()
					if err != nil {
						t.Fatal(err)
					}
					if len(frame) < 10000 {
						t.Fatal("原生窗口截图为空")
					}
					path := filepath.Join(os.Getenv("WINONE_AI_NATIVE_PROFILE"), fmt.Sprintf("%s-%t-%d-%d.png", locale, night, width, scene))
					if err := os.WriteFile(path, frame, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	mygo.RunOnMain(func() {
		if webviews != 0 {
			t.Errorf("内置页面创建了 %d 个 WebView", webviews)
		}
	})
}

// Exercise the Windows renderer without a vendor connection or AI worker.
// The launcher owns a non-input desktop; production controls and fonts are
// unchanged, while the Host supplies only the existing sanitized fixture.
func TestRealNativeAIExperienceWindows(t *testing.T) {
	if os.Getenv("WINONE_AI_NATIVE_WINDOW") != "1" {
		t.Skip("explicit repository-private desktop")
	}
	_, h, p, _ := setup(t)
	var window *mygo.Window
	dark, frames := false, 0
	mygo.RunOnMain(func() {
		window = mygo.NewWindow(mygo.WindowOptions{Title: "WinOne AI experience checks", Width: 1000, Height: 900, Hidden: true, Content: ui.View(bindui.View(func() {
			c := ui.Current()
			c.SetTheme(kit.Theme(c.Preferences(), dark))
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20)).Children(func() { p.View() })
			frames++
		}))})
		h.Env.Post = func(fn func()) {
			mygo.RunOnMain(func() {
				if !window.IsDestroyed() {
					window.Update(bindui.Action(fn))
				}
			})
		}
		window.Show()
	})
	defer mygo.RunOnMain(func() { p.Close(); window.Destroy() })
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		for _, night := range []bool{false, true} {
			for _, width := range []int{1000, 560} {
				for scene := 0; scene < 9; scene++ {
					before := 0
					mygo.RunOnMain(func() {
						i18n.SetLocale(locale)
						dark = night
						window.SetContentSize(width, 900)
						p.switchTab(tabCustom)
						p.choosingPreset, p.bulkProvidersOpen = scene == 1, scene == 2
						p.editor.optionsOpen, p.editor.preferenceTab = scene == 3, 0
						p.editor.models.editing = ""
						if scene == 4 {
							p.editor.models.editing, p.editor.models.settingsTab = "gpt-a", 0
						}
						if scene == 5 {
							p.switchTab(tabHome)
						}
						if scene >= 6 {
							p.plugins.loaded, p.plugins.searched = true, true
							p.plugins.discoveryLoaded = true
							p.plugins.tab = scene - 6
							p.plugins.query = "opencode-fixture-auth"
							p.plugins.results = []pluginItem{{Spec: "opencode-fixture-auth", Package: "opencode-fixture-auth", Name: "Translation fixture", Version: "1.0.0", Description: "Isolated plugin verification"}}
							p.plugins.discovered = []pluginItem{{Spec: "opencode-fixture-auth", Package: "opencode-fixture-auth", Name: "Translation fixture", Version: "1.0.0", Description: "Isolated plugin verification"}, {Spec: "github:fixture/page", Package: "fixture-page", Name: "Page fixture", Kind: "page"}}
							p.plugins.installed = []pluginItem{{Spec: "opencode-fixture-auth", Package: "opencode-fixture-auth", Name: "Translation fixture", Version: "1.0.0", Installed: true, Providers: []agent{{ID: "fixture", Name: "Translation fixture", Backend: "plugin"}}}}
							p.switchTab(tabPlugins)
						}
						before = frames

						window.Update(bindui.Refresh)
					})
					ready := false
					until := time.Now().Add(10 * time.Second)
					for time.Now().Before(until) {
						mygo.RunOnMain(func() { ready = frames > before })
						if ready {
							break
						}
						time.Sleep(20 * time.Millisecond)
					}
					if !ready {
						t.Fatalf("native scene %d did not render (%s, dark=%v, width=%d)", scene, locale, night, width)
					}
					frame, err := window.CapturePage()
					if err != nil || len(frame) < 10000 {
						t.Fatalf("native experience capture failed: size=%d err=%v", len(frame), err)
					}
					path := filepath.Join(os.Getenv("WINONE_AI_NATIVE_PROFILE"), fmt.Sprintf("experience-%d-%s-%t-%d.png", scene, locale, night, width))
					if err := os.WriteFile(path, frame, 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
}
