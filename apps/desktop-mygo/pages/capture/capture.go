// Package capture is the Capture page: what happens after a capture, how
// its files are named, scrolling capture, text recognition and
// translation, and the capture shortcuts.
//
// React source: features/capture.tsx, capture-filename.tsx,
// capture-ai-settings.tsx and ai-model-select.tsx; main.tsx mounts the
// page with the module's state. Feature parity: docs/mygo-parity/capture.md.
// Changes from that layout: groups are panels of rows, success shows as a
// toast, the scroll interval steps with buttons beside the field, and
// loading shows placeholder rows.
package capture

import (
	"encoding/json"
	"maps"
	"reflect"
	"strconv"

	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/shell"
	"winone/desktopmygo/widgets"
)

func init() {
	shell.Register("capture", core.Settings, func(env *core.Env) core.Page { return newPage(env) })
}

// The page's tabs, in their order.
const (
	tabGeneral = iota
	tabFileName
	tabScroll
	tabRecording
	tabAI
	tabShortcuts
)

// settings are the capture preferences this page edits. The Host's
// document has more (schema, revision, theme, toolbar), kept as they were
// by core.Preserved.
type settings struct {
	OutputDirectory      string            `json:"outputDirectory"`
	CopyToClipboard      bool              `json:"copyToClipboard"`
	AskWhereToSave       bool              `json:"askWhereToSave"`
	OpenEditor           bool              `json:"openEditor"`
	PinAfterCapture      bool              `json:"pinAfterCapture"`
	PinTranslation       bool              `json:"pinTranslation"`
	MultiRegionSelection bool              `json:"multiRegionSelection"`
	HistoryDepth         int               `json:"historyDepth"`
	HistoryIndex         bool              `json:"historyIndex"`
	SilentFeedback       bool              `json:"silentFeedback"`
	ShutterSound         bool              `json:"shutterSound"`
	ScrollDelay          int               `json:"scrollDelay"`
	ScrollFromTop        bool              `json:"scrollFromTop"`
	FileNameTemplate     string            `json:"fileNameTemplate"`
	VideoAskWhereToSave  bool              `json:"videoAskWhereToSave"`
	GifAskWhereToSave    bool              `json:"gifAskWhereToSave"`
	VideoOutputDirectory string            `json:"videoOutputDirectory"`
	GifOutputDirectory   string            `json:"gifOutputDirectory"`
	CanvasShortcuts      map[string]string `json:"canvasShortcuts,omitempty"`
}

type document = core.Preserved[settings]

// Missing recording preferences must not silently opt an existing profile out
// of confirming the destination.
func (s *settings) UnmarshalJSON(data []byte) error {
	type plain settings
	value := plain{VideoAskWhereToSave: true, GifAskWhereToSave: true}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*s = settings(value)
	return nil
}

type page struct {
	env *core.Env
	tab int

	// saved is the Host's document as last read or saved; draft is the
	// page's edit of it. scrollText is the scroll interval as typed, kept
	// when it is not a valid interval so the user can correct it.
	saved, draft *document
	scrollText   string
	// disabled is the module's state the settings were read for.
	disabled  bool
	loading   bool
	read      int // discards a read that a newer one replaced
	saving    bool
	choosing  bool
	err       string
	canvasErr string

	scrollField     ui.Handle
	name            fileName
	ai              *aiSection
	shortcuts       *widgets.Shortcuts
	canvasRecorders map[string]*widgets.ShortcutRecorder
	canvasOpen      []bool
}

func newPage(env *core.Env) *page {
	p := &page{env: env, canvasOpen: []bool{true, false, false, false}}
	p.name.page = p
	p.disabled = p.moduleDisabled()
	p.reload()
	return p
}

// moduleDisabled reports whether the Host's snapshot shows the capture
// module turned off; its settings are then read without starting it.
func (p *page) moduleDisabled() bool {
	for _, module := range p.env.Snapshot().Modules {
		if module.ID == "capture" {
			return module.State == "disabled"
		}
	}
	return false
}

func (p *page) busy() bool { return p.saving || p.choosing }

// reload reads the settings again, dropping the draft.
func (p *page) reload() {
	p.read++
	owner, disabled := p.read, p.disabled
	p.loading, p.err = true, ""
	core.Go(p.env, func() (document, error) {
		if disabled {
			var value document
			err := p.env.Host.CallCompletingInto("capture.settings.get", nil, &value)
			return value, err
		}
		var snapshot struct {
			Settings document `json:"settings"`
		}
		err := p.env.Host.CallCompletingInto("capture.snapshot", nil, &snapshot)
		return snapshot.Settings, err
	}, func(value document, err error) {
		if owner != p.read {
			return
		}
		p.loading = false
		if err != nil {
			p.err = err.Error()
			return
		}
		p.accept(value)
	})
}

// accept makes value the saved baseline and the draft.
func (p *page) accept(value document) {
	if len(value.Value.CanvasShortcuts) > 0 {
		value.Value.CanvasShortcuts = maps.Clone(value.Value.CanvasShortcuts)
	} else {
		value.Value.CanvasShortcuts = nil
	}
	saved, draft := value, value
	if value.Value.CanvasShortcuts != nil {
		draft.Value.CanvasShortcuts = maps.Clone(value.Value.CanvasShortcuts)
	}
	p.saved, p.draft = &saved, &draft
	p.canvasErr = ""
	p.scrollText = strconv.Itoa(value.Value.ScrollDelay)
}

// discard reverts the draft to the saved settings in place, without the
// Host, and clears the page's error.
func (p *page) discard() {
	if p.saved == nil {
		return
	}
	draft := *p.saved
	if len(p.saved.Value.CanvasShortcuts) > 0 {
		draft.Value.CanvasShortcuts = maps.Clone(p.saved.Value.CanvasShortcuts)
	} else {
		draft.Value.CanvasShortcuts = nil
	}
	p.draft, p.err, p.canvasErr = &draft, "", ""
	p.scrollText = strconv.Itoa(draft.Value.ScrollDelay)
}

// validScroll reports whether the typed scroll interval is a whole number
// of milliseconds from 100 to 2000, the only intervals that can be saved.
func (p *page) validScroll() bool {
	_, ok := scrollDelay(p.scrollText)
	return ok
}

func (p *page) dirty() bool {
	return p.draft != nil && p.saved != nil && (!reflect.DeepEqual(p.draft.Value, p.saved.Value) || !p.validScroll())
}

func (p *page) save() {
	if p.draft == nil || p.busy() || !p.validScroll() {
		return
	}
	p.saving, p.err = true, ""
	draft := core.CopyEdit(*p.draft)
	core.Go(p.env, func() (document, error) {
		var saved document
		err := p.env.Host.CallCompletingInto("capture.settings.save", draft, &saved)
		return saved, err
	}, func(saved document, err error) {
		p.saving = false
		if err != nil {
			p.err = err.Error()
			return
		}
		// Keep later input and the server's new revision independently.
		next := core.SavedEdit(draft, *p.draft, saved)
		p.saved, p.draft = &saved, &next
		p.env.Toast(i18n.T("common.saved"))
	})
}

// browse chooses the save folder in Windows' folder picker. The page is
// busy until the picker closes, so leaving it waits for the answer.
func (p *page) browse() {
	if p.choosing || p.draft == nil {
		return
	}
	p.choosing, p.err = true, ""
	core.Go(p.env, func() (string, error) {
		return p.env.Dialogs.PickFolder(i18n.T("capture.pickFolderTitle"))
	}, func(path string, err error) {
		p.choosing = false
		switch {
		case err != nil:
			p.err = err.Error()
		case path != "" && p.draft != nil:
			p.draft.Value.OutputDirectory = path
		}
	})
}

func (p *page) View(c *ui.Context) {
	if p.tab != tabShortcuts {
		for _, recorder := range p.canvasRecorders {
			if recorder.Recording() {
				recorder.Stop()
			}
		}
	}
	if disabled := p.moduleDisabled(); disabled != p.disabled {
		// The module was turned on or off: its settings come from
		// another source now, as React reloaded on the disabled prop.
		p.disabled = disabled
		p.reload()
	}
	p.env.Activity.Report("capture", p.dirty(), p.busy() || p.canvasRecording(), p.discard)
	if p.ai != nil {
		p.ai.report()
	}
	if p.shortcuts != nil && p.tab != tabShortcuts {
		// Its draft lives on while another tab shows.
		p.shortcuts.Report()
	}
	kit.Page(c, func() {
		kit.Tabs(c, &p.tab, []kit.Tab{
			{Label: i18n.T("capture.after"), Icon: icons.ScanLine},
			{Label: i18n.T("settingsDesign.captureNaming"), Icon: icons.FileType},
			{Label: i18n.T("settingsDesign.captureScrolling"), Icon: icons.ScrollText},
			{Label: captureText("录制", "Recording"), Icon: icons.Monitor},
			{Label: i18n.T("settingsDesign.captureAI"), Icon: icons.Languages},
			{Label: i18n.T("shortcuts.title"), Icon: icons.SendHorizontal},
		}, p.env.RequestChange)
		if p.err != "" && p.draft != nil {
			kit.Notice(c, kit.Failure, "", p.err, func() {
				if kit.Button(c, i18n.T("capture.discard"), icons.RefreshCw, false).Disabled(p.busy()).Clicked() {
					p.reload()
				}
			})
		}
		switch p.tab {
		case tabAI:
			// Made when the tab first shows, then kept with its draft.
			if p.ai == nil {
				p.ai = newAISection(p.env)
			}
			p.ai.view(c)
		case tabShortcuts:
			if p.shortcuts == nil {
				p.shortcuts = widgets.NewShortcuts(p.env, "capture")
				p.shortcuts.OwnTab = true
			}
			p.shortcuts.Title = captureText("全局快捷键", "Global shortcuts")
			p.shortcuts.View(c)
			p.canvasShortcuts(c)
			p.shortcutsRail(c)
		default:
			p.settingsTab(c)
		}
	})
	if p.tab != tabFileName {
		p.name.leave()
	}
}

// settingsTab shows one of the three tabs that edit the capture settings,
// and their Save and Undo.
func (p *page) settingsTab(c *ui.Context) {
	if p.draft == nil {
		p.unavailable(c)
		return
	}
	p.env.Persistence.Bind(
		core.Action{Label: i18n.T("capture.save"), ID: "capture", State: func() core.SaveState {
			return core.SaveState{Key: core.EditKey(p.draft, p.scrollText), Dirty: p.dirty(), Saving: p.saving, Blocked: p.choosing || !p.validScroll(), Error: p.err}
		}, Run: p.save},
		core.Action{Disabled: p.busy() || !p.dirty(), Run: p.discard},
	)
	ui.Column(c).FillWidth().Gap(kit.GroupGap).Disabled(p.choosing).Children(func() {
		switch p.tab {
		case tabGeneral:
			p.general(c)
		case tabFileName:
			p.name.view(c)
		case tabScroll:
			p.scrolling(c)
		case tabRecording:
			p.recordingSettings(c)
		}
	})
	if !p.validScroll() && p.tab != tabScroll {
		kit.Notice(c, kit.Failure, "", i18n.T("capture.invalidScrollDelay"), func() {
			if kit.Button(c, i18n.T("capture.checkScrollDelay"), nil, false).Clicked() {
				// The draft stays; only the view changes, so no guard.
				p.tab = tabScroll
				p.scrollField.Focus(c)
			}
		})
	}
}

// unavailable stands for the settings until they are read.
func (p *page) unavailable(c *ui.Context) {
	if p.err != "" {
		kit.Notice(c, kit.Failure, "", p.err, func() {
			if kit.Button(c, i18n.T("common.retry"), icons.RefreshCw, p.loading).Disabled(p.busy()).Clicked() {
				p.reload()
			}
		})
		return
	}
	ui.Column(c).FillWidth().Gap(16).Children(func() {
		kit.Status(c, i18n.T("capture.loading"))
		kit.Skeleton(c, 5)
	})
}

func (p *page) general(c *ui.Context) {
	d := &p.draft.Value
	kit.Section(c, icons.Workflow, i18n.T("settingsDesign.captureWorkflow"), "", func() {
		chosen := 1
		if d.OpenEditor {
			chosen = 0
		}
		if kit.Choices(c, &chosen, []kit.Option{
			{Label: i18n.T("capture.editFirst"), Help: i18n.T("settingsDesign.captureEditHint")},
			{Label: i18n.T("capture.quickSave"), Help: i18n.T("settingsDesign.captureSaveHint")},
		}) {
			d.OpenEditor = chosen == 0
			if !d.OpenEditor {
				// Saving at once has no editor to ask where to save.
				d.AskWhereToSave = false
			}
		}
	})
	kit.Group(c, icons.ListChecks, i18n.T("capture.outputOptions"), "", func() {
		checkRow(c, &d.CopyToClipboard, i18n.T("capture.clipboard"))
		checkRow(c, &d.PinAfterCapture, i18n.T("capture.pin"))
	})
	p.captureDestinations(c)
	kit.Group(c, icons.ListChecks, captureText("快速保存反馈", "Quick-save feedback"), "", func() {
		kit.Toggle(c, &d.SilentFeedback, captureText("快速保存后显示提示", "Show a quick-save notification"), "")
		kit.Toggle(c, &d.ShutterSound, captureText("快速保存后播放提示音", "Play a quick-save sound"), "")
	})
	kit.Group(c, icons.Image, captureText("截图回溯", "Capture history"), "", func() {
		depths := []int{0, 5, 10, 30}
		choice := 0
		for index, depth := range depths {
			if depth == d.HistoryDepth {
				choice = index
			}
		}
		if kit.Choices(c, &choice, []kit.Option{
			{Label: captureText("关闭", "Off")}, {Label: captureText("5 张", "5 images")},
			{Label: captureText("10 张", "10 images")}, {Label: captureText("30 张", "30 images")},
		}) {
			d.HistoryDepth = depths[choice]
		}
		kit.Toggle(c, &d.HistoryIndex, captureText("本地识别历史截图文字", "Index history text locally"),
			captureText("回溯在内存中保留遮盖前的选区原图，退出程序后清除", "History keeps unredacted selections in memory until exit"))
	})
}

func (p *page) captureDestinations(c *ui.Context) {
	d := &p.draft.Value
	kit.Group(c, icons.Image, i18n.T("capture.pinnedImages"), "", func() {
		kit.Toggle(c, &d.PinTranslation, i18n.T("capture.pinTranslation"), i18n.T("capture.pinTranslationHint"))
	})
	kit.Group(c, icons.Image, i18n.T("capture.collection"), "", func() {
		kit.Toggle(c, &d.MultiRegionSelection, i18n.T("capture.multiRegionSelection"), i18n.T("capture.multiRegionSelectionHint"))
	})
	kit.Group(c, icons.FolderOpen, i18n.T("capture.saveLocation"), "", func() {
		if d.OpenEditor {
			kit.Toggle(c, &d.AskWhereToSave, i18n.T("capture.chooseEveryTime"), "")
		}
		var choose ui.Element
		zone := kit.Stack(c, i18n.T("capture.directory"), "", func() {
			choose = kit.PathField(c, d.OutputDirectory, "", i18n.T("capture.chooseDirectory"), p.choosing)
		})
		if choose.Clicked() {
			p.browse()
		}
		widgets.DropArea(c, p.env, zone, widgets.DropFolders, false, p.choosing || p.draft == nil, func(paths []string, err error) {
			switch {
			case err != nil:
				p.err = err.Error()
			case p.draft != nil:
				p.err = ""
				p.draft.Value.OutputDirectory = paths[0]
			}
		})
	})
}

// checkRow is a setting row holding a check box with its label.
func checkRow(c *ui.Context, value *bool, label string) {
	ui.Row(c).FillWidth().MinHeight(kit.RowMinHeight).Padding(kit.RowPadY, kit.RowPadX).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c, value, label)
	})
}

func (p *page) scrolling(c *ui.Context) {
	d := &p.draft.Value
	// The tab is named 滚动截图 already; its only group needs no heading.
	kit.Group(c, icons.ScrollText, "", "", func() {
		kit.Toggle(c, &d.ScrollFromTop, i18n.T("capture.fromTop"), "")
		p.scrollDelayRow(c)
	})
}

// Close implements core.Closer: leaving the page ends a shortcut
// recording and drops answers still on their way.
func (p *page) Close() {
	for _, recorder := range p.canvasRecorders {
		recorder.Stop()
	}
	p.read++
	p.name.leave()
	if p.shortcuts != nil {
		p.shortcuts.Close()
	}
	if p.ai != nil {
		p.ai.read++
	}
}
