package interconnect

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
)

// React source: features/interconnect-transfer.tsx.

// transferForm is the composer's draft, the shape the transfer services
// take.
type transferForm struct {
	DerpMapURL      string         `json:"derpMapURL"`
	AllowWrites     bool           `json:"allowWrites"`
	Listen          string         `json:"listen"`
	Paths           []string       `json:"paths"`
	Text            string         `json:"text"`
	Code            string         `json:"code"`
	OutputDir       string         `json:"outputDir"`
	Options         map[string]any `json:"options"`
	Socks5          string         `json:"socks5"`
	HTTPProxy       string         `json:"httpProxy"`
	ProxyMode       string         `json:"proxyMode"`
	PACURL          string         `json:"pacURL"`
	StoreOrigin     string         `json:"storeOrigin"`
	Downloads       float64        `json:"downloads"`
	ExpirationHours float64        `json:"expirationHours"`
}

func initialForm() transferForm {
	return transferForm{Listen: "127.0.0.1:0", Paths: []string{}, Options: map[string]any{}, ProxyMode: "system", StoreOrigin: "https://gofile.io", Downloads: 1, ExpirationHours: 24}
}

func (f transferForm) clone() transferForm {
	f.Paths = slices.Clone(f.Paths)
	f.Options = maps.Clone(f.Options)
	if f.Options == nil {
		f.Options = map[string]any{}
	}
	return f
}

const (
	gofileOrigin = "https://gofile.io"
	crocOrigin   = "https://getcroc.com"
)

func presetOrigin(origin string) bool { return origin == gofileOrigin || origin == crocOrigin }

// comparable is the form as unsent input: choosing a cloud service is a
// preference, so a preset origin does not count; a custom one does.
func (f transferForm) comparable() string {
	if presetOrigin(f.StoreOrigin) {
		f.StoreOrigin = ""
	}
	data, _ := json.Marshal(f)
	return string(data)
}

// transferPanel sends and receives: files or text by croc code, a lasting
// share (LAN pool, relay and code sender in one worker) or a cloud copy;
// below it, the tasks with their progress and results. File bytes stay in
// the worker processes; the window only names paths.
type transferPanel struct {
	env       *core.Env
	stored    bool
	form      transferForm
	saved     transferForm
	direction string
	payload   string
	// shareTarget is the live share new files join: "" the latest,
	// "new" a new share.
	shareTarget string
	croc        string
	items       []taskRecord
	busy        bool
	err         string
	message     string
	answers     map[string]*string
	reveal      string
	polling     bool
	polled      time.Time
	generation  int
	closed      bool
	optionTexts map[string]*string
	disclosures map[string]bool
	numbers     struct{ downloads, expiration float64 }
	tasks       map[string]*peerTask
	// forgetting is the live cloud share whose record removal waits for
	// the user to confirm it can no longer be revoked.
	forgetting string
}

func newTransferPanel(env *core.Env, stored bool) *transferPanel {
	p := &transferPanel{env: env, stored: stored, form: initialForm(), saved: initialForm(), direction: "send", payload: "files",
		croc: crocOrigin, answers: map[string]*string{}, optionTexts: map[string]*string{}, disclosures: map[string]bool{}, tasks: map[string]*peerTask{}}
	return p
}

func (p *transferPanel) gofile() bool { return p.stored && p.form.StoreOrigin == gofileOrigin }

func (p *transferPanel) source() string {
	if p.stored {
		return "interconnect-store"
	}
	return "interconnect-transfer"
}

// Report records unsent input; reverting keeps the chosen cloud service.
func (p *transferPanel) Report() {
	unsent := p.form.comparable() != p.saved.comparable()
	p.env.Activity.Report(p.source(), unsent, p.busy, func() {
		origin := p.form.StoreOrigin
		p.setForm(p.saved.clone())
		if presetOrigin(origin) {
			p.form.StoreOrigin = origin
		}
	})
}

// setForm replaces the draft; option fields show its values again.
func (p *transferPanel) setForm(form transferForm) {
	p.form = form.clone()
	p.optionTexts = map[string]*string{}
}

// Apply takes a prefill: files to send, or a code to receive.
func (p *transferPanel) Apply(intent core.Intent) {
	p.direction = "send"
	if intent.Receive {
		p.direction = "receive"
	}
	p.payload = "files"
	p.add(intent.Paths)
	if intent.Code != "" {
		p.form.Code = intent.Code
	}
}

// add selects paths once each, by their case-insensitive name.
func (p *transferPanel) add(paths []string) {
	seen := map[string]int{}
	var all []string
	for _, path := range append(slices.Clone(p.form.Paths), paths...) {
		key := strings.ToLower(path)
		if i, ok := seen[key]; ok {
			all[i] = path
			continue
		}
		seen[key] = len(all)
		all = append(all, path)
	}
	if all == nil {
		all = []string{}
	}
	p.form.Paths = all
}

func (p *transferPanel) refresh() {
	p.generation++
	version := p.generation
	p.polling = true
	core.Go(p.env, func() ([]taskRecord, error) {
		var items []taskRecord
		err := p.env.Host.CallCompletingInto("interconnect.transfer_list", nil, &items)
		return items, err
	}, func(items []taskRecord, err error) {
		p.polling, p.polled = false, time.Now()
		if p.closed || version != p.generation {
			return
		}
		if err != nil {
			p.err = err.Error()
			return
		}
		p.items = items
	})
}

// action runs one operation, then reads the tasks again.
func (p *transferPanel) action(work func() error, done func()) {
	p.busy, p.err, p.message = true, "", ""
	core.Do(p.env, work, func(err error) {
		p.busy = false
		if p.closed {
			return
		}
		if err != nil {
			p.err = err.Error()
		} else if done != nil {
			done()
		}
		p.refresh()
	})
}

func (p *transferPanel) copy(value string) {
	c := ui.Current()

	c.WriteClipboard(value)
	p.message = tr("copiedTransfer")
}

func (p *transferPanel) liveShares() []taskRecord {
	var shares []taskRecord
	for _, item := range p.items {
		if item.Spec.Mode == "share_server" && item.State.Status == "running" && item.State.Ready {
			shares = append(shares, item)
		}
	}
	return shares
}

// target is the share new files join, nil for a new one.
func (p *transferPanel) target() *taskRecord {
	shares := p.liveShares()
	switch {
	case p.shareTarget == "new" || len(shares) == 0:
		return nil
	case p.shareTarget == "":
		return &shares[0]
	}
	for i := range shares {
		if shares[i].ID == p.shareTarget {
			return &shares[i]
		}
	}
	return nil
}

// start sends or receives with the draft, as the chosen mode does.
func (p *transferPanel) start(mode string, override func(*transferForm)) {
	draft := p.form.clone()
	if override != nil {
		override(&draft)
	}
	payload, target := p.payload, p.target()
	gofile := p.gofile()
	stored := p.stored
	var started struct {
		ID string `json:"id"`
	}
	reset := true
	p.action(func() error {
		call := func(method string, params any, result any) error {
			return p.env.Host.CallCompletingInto("interconnect."+method, params, result)
		}
		if mode == "store_inspect" && gofile {
			reset = false
			return call("transfer_open_cloud", map[string]any{"url": strings.TrimSpace(draft.Code)}, nil)
		}
		sending := mode == "send" || mode == "store_send"
		paths, text := draft.Paths, ""
		if payload == "text" && sending {
			paths, text = []string{}, draft.Text
		}
		options := maps.Clone(draft.Options)
		if mode == "receive" {
			options["transport"] = "auto"
		}
		switch {
		case !stored && mode == "send" && target != nil:
			p.env.Post(func() { p.reveal = target.ID })
			if payload == "text" {
				return call("share_add_text", map[string]any{"id": target.ID, "text": text}, nil)
			}
			return call("share_add", map[string]any{"id": target.ID, "paths": paths}, nil)
		case !stored && mode == "send":
			// One worker owns the LAN pool, the lasting relay and the code
			// sender.
			err := call("transfer_start", map[string]any{"mode": "share_server", "paths": paths, "text": text, "derpMapURL": draft.DerpMapURL,
				"allowWrites": draft.AllowWrites, "transfer": map[string]any{"code": draft.Code, "options": draft.Options, "socks5": draft.Socks5, "httpProxy": draft.HTTPProxy, "proxyMode": draft.ProxyMode, "pacURL": draft.PACURL}}, &started)
			if err == nil {
				id := started.ID
				p.env.Post(func() { p.shareTarget, p.reveal = id, id })
			}
			return err
		case !stored && mode == "receive" && strings.HasPrefix(strings.TrimSpace(draft.Code), "tc"):
			return call("transfer_start", map[string]any{"mode": "share_client", "code": strings.TrimSpace(draft.Code), "listen": draft.Listen, "derpMapURL": draft.DerpMapURL}, nil)
		}
		spec := map[string]any{"mode": mode, "paths": paths, "text": text, "code": draft.Code, "outputDir": draft.OutputDir, "options": options,
			"socks5": draft.Socks5, "httpProxy": draft.HTTPProxy, "proxyMode": draft.ProxyMode, "pacURL": draft.PACURL, "storeOrigin": draft.StoreOrigin, "downloads": draft.Downloads, "expirationHours": draft.ExpirationHours}
		err := call("transfer_start", spec, &started)
		if err == nil && (mode == "store_send" || mode == "store_inspect") {
			id := started.ID
			p.env.Post(func() { p.reveal = id })
		}
		return err
	}, func() {
		if reset {
			next := p.form.clone()
			next.Paths, next.Text = []string{}, ""
			p.setForm(next)
			p.saved = next.clone()
		}
	})
}

func (p *transferPanel) Close() {
	p.closed = true
	for _, task := range p.tasks {
		task.Close()
	}
	p.env.Activity.Report(p.source(), false, false, nil)
}

// View shows the composer and the tasks; active polls the tasks.
func (p *transferPanel) View(active, settingsPending bool) {

	if active && !p.polling && time.Since(p.polled) >= 750*time.Millisecond {
		p.refresh()
	}
	if active {

		bindui.After(750 * time.Millisecond)
	}
	// A pasted share picks its service without another click.
	if p.stored {
		code := strings.TrimSpace(p.form.Code)
		switch {
		case strings.HasPrefix(code, "https://gofile.io/d/"):
			p.form.StoreOrigin = gofileOrigin
		case strings.HasPrefix(code, "croc-store-v1.") || strings.HasPrefix(code, "https://getcroc.com/s/"):
			p.form.StoreOrigin = p.croc
		}
	}
	// The task list is a headed group of its own, so it stands GroupGap
	// from the composer; notices stay close to the composer they report on.
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
			if p.err != "" {
				kit.Notice(kit.Failure, "", p.err, nil)
			}
			if p.message != "" {
				kit.Status(p.message)
			}
			p.composer(active, settingsPending)
		})
		p.tasksView()
	})
}

func (p *transferPanel) composer(active, settingsPending bool) {
	f := &p.form
	gofile := p.gofile()
	target := p.target()
	label := "sendOrReceive"
	if p.stored {
		label = "store"
	}
	kit.Panel(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(kit.RowPadY, kit.RowPadX), style.Gap(16)).Role(ui.RoleGroup).Label(tr(label)).Disabled(p.busy).Children(func() {

			if p.stored {
				service := "croc"
				if gofile {
					service = "gofile"
				}
				serviceRow(tr("cloudService"), func() {
					if kit.Segmented(&service, []kit.SelectOption{{Value: "gofile", Label: "GoFile"}, {Value: "croc", Label: tr("crocCloud")}}, tr("cloudService")) {
						if !gofile {
							p.croc = f.StoreOrigin
						}
						if service == "gofile" {
							f.StoreOrigin = gofileOrigin
						} else {
							f.StoreOrigin = p.croc
						}
					}
				})
			} else {
				// Mirrors the cloud service row, so the direction and
				// content choices sit at the same place in both tabs.
				serviceRow(tr("transferService"), func() {
					ui.Text(tr("transferServiceValue")).Style(style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				})
			}
			ui.Row().Style(style.Width(style.Fill), style.GapX(16), style.GapY(12), style.Wrap(true), style.Justify(style.Center)).Children(func() {
				kit.Segmented(&p.direction, []kit.SelectOption{{Value: "send", Label: tr("send")}, {Value: "receive", Label: tr("receive")}}, tr("direction"))
				if p.direction == "send" {
					kit.Segmented(&p.payload, []kit.SelectOption{{Value: "files", Label: tr("sendFiles")}, {Value: "text", Label: tr("sendText")}}, tr("sendContent"))
				}
			})
			if p.direction == "send" {
				p.sendInput(active, target)
			} else {
				p.receiveInput(gofile)
			}
			if settingsPending {
				kit.Help(tr("saveBeforeSending")).Style(style.AlignSelf(style.Center))
			}
			p.submit(gofile, target, settingsPending)
			if !(gofile && p.direction == "receive") {
				p.advanced(gofile, target)
			}
		})
	})
}

// serviceRow names the service a tab sends with, at the same height and
// inset in both tabs; the composer's padding already insets it.
func serviceRow(label string, control func()) {
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(kit.ControlHeight+6), style.GapX(16), style.GapY(8), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		kit.Label(label)
		ui.Row().Style(style.MinHeight(kit.ControlHeight+6), style.Gap(8), style.Align(style.Center)).Children(control)
	})
}

func (p *transferPanel) sendInput(active bool, target *taskRecord) {
	c := ui.Current()
	f := &p.form
	if shares := p.liveShares(); !p.stored && len(shares) > 0 {
		kit.Stack(tr("sendToShare"), "", func() {
			options := make([]kit.SelectOption, 0, len(shares)+1)
			title := func(item taskRecord) string {
				name := tr("publishShare")
				if item.State.Share != nil && len(item.State.Share.Items) > 0 {
					name = item.State.Share.Items[0].Title
				}
				return tr("continueShare") + " · " + name
			}
			for _, item := range shares {
				options = append(options, kit.SelectOption{Value: item.ID, Label: title(item)})
			}
			options = append(options, kit.SelectOption{Value: "new", Label: tr("newShare")})
			value := "new"
			if target != nil {
				value = target.ID
			}
			if changed, trigger := kit.Select(&value, options); changed {
				p.shareTarget = value
			} else {
				trigger.Label(tr("sendToShare")).Style(style.Width(style.Fill))
			}
		})
	}

	if p.payload == "text" {

		bindui.Area(&f.Text).Placeholder(tr("textPlaceholder")).Style(style.Width(style.Fill), style.MinHeight(144)).Label(tr("sendText"))
		return
	}
	pal := kit.Colors()
	// The empty invitation gives its space to the files once there is content.
	// Keep the same drop target so more files can still be dropped anywhere.
	hasFiles := len(f.Paths) > 0
	pickFiles := func() {
		var paths []string
		p.action(func() (err error) { paths, err = p.env.Dialogs.PickFiles(tr("chooseFiles"), core.Filter{}); return err }, func() { p.add(paths) })
	}
	pickFolder := func() {
		folder := ""
		p.action(func() (err error) { folder, err = p.env.Dialogs.PickFolder(tr("chooseFolder")); return err }, func() {
			if folder != "" {
				p.add([]string{folder})
			}
		})
	}
	paste := func() {

		files, err := c.Clipboard().Data(transfer.FileList).Files()
		if err != nil || len(files) == 0 {
			p.err = i18n.T("fileDrop.localOnly")
		} else {
			p.add(files)
		}
	}
	zone := ui.Column().Style(style.Width(style.Fill), style.Gap(12))
	if !hasFiles {

		zone.Style(style.Padding(20)).Style(style.Align(style.Center)).Style(style.Radius(kit.ControlRadius), style.Background(style.Palette.Surface))
	}
	zone.Children(func() {

		if !hasFiles {
			ui.Icon(icons.Upload).Style(style.FontSize(24), style.TextColor(style.Palette.TextMuted))
			kit.Help(tr("drop"))
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {

			if hasFiles {
				kit.Heading(tr("selectedFiles", "count", len(f.Paths))).Style(style.Grow(1), style.NoShrink(true))
			} else {
				ui.Spacer().Style(style.Grow(1))
			}
			kit.Button(tr("chooseFiles"), icons.FilePlus, false).OnClick(bindui.Action(func() {
				pickFiles()
			}))

			if hasFiles {
				kit.IconButton(icons.Ellipsis, tr("fileActions")).Menu(func(m *ui.Menu) {
					m.Item(tr("chooseFolder")).OnClick(bindui.Action(func() {
						pickFolder()
					}))
					m.Item(tr("paste")).OnClick(bindui.Action(func() {
						paste()
					}))
					m.Separator()

					m.Item(tr("clear")).OnClick(bindui.Action(func() {
						f.Paths = []string{}
					}))
				})
			} else {
				kit.Button(tr("chooseFolder"), icons.FolderPlus, false).OnClick(bindui.Action(func() {
					pickFolder()
				}))
				kit.Button(tr("paste"), icons.ClipboardPaste, false).OnClick(bindui.Action(func() {
					paste()
				}))
				ui.Spacer().Style(style.Grow(1))
			}
		})

		if hasFiles {
			// Keep sending within reach when selecting a folder-sized batch.
			ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(320)).Children(func() {
				for _, path := range slices.Clone(f.Paths) {

					ui.Row().Key(path).Style(style.Width(style.Fill), style.Gap(16), style.Padding(16, 4), style.Align(style.Center), style.BorderColor(pal.Hairline), style.BorderWidth(0, 0, 1, 0)).Children(func() {
						ui.Icon(icons.File).Style(style.FontSize(28), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
							kit.Label(filepath.Base(path)).Style(style.FontWeight(500), style.SingleLine(true), style.Ellipsis("…")).Description(filepath.Base(path))
							kit.Help(path).Style(style.SingleLine(true), style.Ellipsis("…")).Description(path)
						})
						kit.IconButton(icons.Trash2, tr("remove")+" "+path).OnClick(bindui.Action(func() {
							f.Paths = slices.DeleteFunc(slices.Clone(f.Paths), func(v string) bool { return v == path })
						}))
					})
				}
			})
		}
	})
	widgets.DropArea(p.env, zone, widgets.DropAny, true, p.busy || !active, func(paths []string, err error) {
		if err != nil {
			p.err = err.Error()
			return
		}
		p.add(paths)
	})
}

func (p *transferPanel) receiveInput(gofile bool) {
	c := ui.Current()
	f := &p.form

	ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Padding(12, 0)).Children(func() {
		ui.Icon(icons.Download).Style(style.FontSize(24), style.TextColor(style.Palette.TextMuted))
		heading, placeholder := "enterReceiveCode", "receivePlaceholder"
		if gofile {
			heading, placeholder = "enterCloudLink", "cloudLinkPlaceholder"
		}
		kit.Strong(tr(heading))
		kit.TextInput(&f.Code).Style(style.Width(style.Fill)).Placeholder(tr(placeholder)).Label(tr("code"))

		kit.Button(tr("clipboardCode"), icons.ClipboardPaste, false).OnClick(bindui.Action(func() {

			f.Code = c.Clipboard().Text()
		}))
	})
}

func (p *transferPanel) submit(gofile bool, target *taskRecord, settingsPending bool) {
	f := &p.form
	label := "receiveNow"
	mode := "receive"
	icon := icons.Download
	switch {
	case p.stored && p.direction == "send":
		label, mode, icon = "uploadAndShare", "store_send", icons.Send
	case p.stored && gofile:
		label, mode = "openCloudDownload", "store_inspect"
	case p.stored:
		label, mode = "inspect", "store_inspect"
	case p.direction == "send" && target != nil:
		label, mode, icon = "addToShare", "send", icons.Send
	case p.direction == "send":
		label, mode, icon = "sendSelection", "send", icons.Send
	}
	empty := strings.TrimSpace(f.Code) == ""
	if p.direction == "send" {
		empty = len(f.Paths) == 0
		if p.payload == "text" {
			empty = strings.TrimSpace(f.Text) == ""
		}
	}
	updating := !p.stored && p.direction == "send" && target != nil && target.State.Updating
	action := func() {
		kit.PrimaryButton(tr(label), icon, p.busy).Disabled(settingsPending || updating || empty).OnClick(bindui.Action(func() {
			p.start(mode, nil)
		}))
	}
	hints := func(center bool) {
		hint := "sendOnlineHint"
		switch {
		case p.stored && gofile:
			hint = "gofileHint"
		case p.stored:
			hint = "crocHint"
		case p.direction == "receive":
			hint = "receiveSteps"
		case target != nil:
			hint = "appendShareHint"
		}
		text := kit.Help(tr(hint))
		if center {

			text.Style(style.TextAlign(style.Center))
		}
		if gofile {
			text = kit.Help(tr("gofileRetention"))
			if center {

				text.Style(style.TextAlign(style.Center))
			}
		}
	}

	if p.direction == "send" && p.payload == "files" && len(f.Paths) > 0 {
		ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0), style.Gap(4)).Children(func() { hints(false) })
			action()
		})
	} else {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() { action(); hints(true) })
	}
}

// optionText is the text of an option field, kept while the form is.
func (p *transferPanel) optionText(key string) *string {
	if text := p.optionTexts[key]; text != nil {
		return text
	}
	value := ""
	switch v := p.form.Options[key].(type) {
	case string:
		value = v
	case []any:
		var parts []string
		for _, part := range v {
			if s, ok := part.(string); ok {
				parts = append(parts, s)
			}
		}
		value = strings.Join(parts, ",")
	case []string:
		value = strings.Join(v, ",")
	}
	p.optionTexts[key] = &value
	return &value
}

func splitList(text string) []string {
	parts := []string{}
	for _, part := range strings.Split(text, ",") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

// disclosure is a collapsible group whose open state the panel keeps.
func (p *transferPanel) disclosure(key, title string, fn func()) {
	open := p.disclosures[key]

	ui.Collapsible(title, bindui.Value(&open), func() {

		ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(8, 0, 4)).Children(fn)
	}).Style(style.FontSize(kit.HelpSize()))
	p.disclosures[key] = open
}

func (p *transferPanel) textField(label string, value *string) {
	kit.Stack(label, "", func() { kit.TextInput(value).Style(style.Width(style.Fill)).Label(label) })
}

func (p *transferPanel) optionField(key, label, placeholder string, list bool) {
	text := p.optionText(key)
	kit.Stack(label, "", func() {
		in := kit.TextInput(text).Style(style.Width(style.Fill)).Label(label)
		if placeholder != "" {
			in.Placeholder(placeholder)
		}

		in.OnChange(bindui.Action(func() {
			if list {
				p.form.Options[key] = splitList(*text)
			} else {
				p.form.Options[key] = *text
			}
		}))
	})
}

func (p *transferPanel) optionToggle(key, label string) {
	on := p.form.Options[key] == true

	kit.Toggle(&on, label, "").OnChange(bindui.Action(func() {
		p.form.Options[key] = on
	}))
}

func (p *transferPanel) optionSelect(label, value string, choices []kit.SelectOption, change func(string)) {
	kit.Stack(label, "", func() {
		changed, trigger := kit.Select(&value, choices)
		trigger.Label(label).Style(style.Width(style.Fill))
		if changed {
			change(value)
		}
	})
}

func (p *transferPanel) advanced(gofile bool, target *taskRecord) {
	f := &p.form
	title := "advancedOptions"
	if p.stored {
		title = "shareSettings"
	}
	send := p.direction == "send"
	p.disclosure("advanced", tr(title), func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Disabled(p.busy || !p.stored && send && target != nil).Children(func() {

			if p.stored && send {
				if !gofile {
					p.textField(tr("origin"), &f.StoreOrigin)
					kit.HelpHint(tr("storeOriginHint"))
					ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Wrap(true)).Children(func() {
						ui.Column().Style(style.Basis(200), style.Grow(1)).Children(func() {
							kit.Stack(tr("downloads"), "", func() {
								kit.NumberField(&f.Downloads, 0, 1e6, 1, "", tr("downloads")).Style(style.Width(style.Fill))
							})
						})
						ui.Column().Style(style.Basis(200), style.Grow(1)).Children(func() {
							kit.Stack(tr("expiration"), "", func() {
								kit.NumberField(&f.ExpirationHours, 0, 1e6, 1, "", tr("expiration")).Style(style.Width(style.Fill))
							})
						})
					})
				}
				limits := "storeFilesOnly"
				if gofile {
					limits = "gofileLimits"
				}
				kit.Help(tr(limits))
				kit.HelpHint(tr("cloudPayloadHint"))
			}

			if !send && !gofile {
				zone := kit.Stack(tr("output"), "", func() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
						kit.TextInput(&f.OutputDir).Style(style.Grow(1), style.MinWidth(0)).Label(tr("output"))
						kit.Button(tr("choose"), icons.FolderPlus, false).OnClick(bindui.Action(func() {
							folder := ""
							p.action(func() (err error) { folder, err = p.env.Dialogs.PickFolder(tr("output")); return err }, func() {
								if folder != "" {
									f.OutputDir = folder
								}
							})
						}))
					})
				})
				dropFolder(p.env, zone, p.busy, func(path string) { f.OutputDir = path }, func(err error) { p.err = err.Error() })
			}
			p.disclosure("network", tr("networkOptions"), func() {
				if p.stored {
					kit.HelpHint(tr("cloudProxyHint"))
				} else {
					kit.HelpHint(tr("advancedHint"))
				}
				if !p.stored {
					p.textField(tr("derpMap"), &f.DerpMapURL)
					if !send {
						p.textField(tr("listenPort"), &f.Listen)
					}
					p.optionField("relayAddress", tr("relay"), tr("automaticRelay"), false)
					p.optionField("relayAddress6", tr("relay6"), "", false)
					p.optionField("relayPassword", tr("relayPassword"), "", false)
					p.optionField("IP", tr("senderIP"), "", false)
					p.optionField("multicastAddress", tr("multicast"), "", false)
					p.optionField("relayPorts", tr("ports"), "", true)
				}
				// One proxy choice covers cloud uploads and croc relay dials;
				// only the fields of the chosen mode are shown.
				p.optionSelect(tr("proxyMode"), f.ProxyMode, []kit.SelectOption{
					{Value: "manual", Label: tr("proxyManual")}, {Value: "system", Label: tr("proxySystem")}, {Value: "pac", Label: tr("proxyPAC")},
				}, func(v string) { f.ProxyMode = v })
				switch f.ProxyMode {
				case "manual":
					kit.HelpHint(tr("proxyManualHint"))
					p.textField(tr("socks5"), &f.Socks5)
					p.textField(tr("httpProxy"), &f.HTTPProxy)
				case "pac":
					p.textField(tr("pacURL"), &f.PACURL)
				}
				if !p.stored {
					p.optionToggle("onlyLocal", tr("localOnly"))
					p.optionToggle("disableLocal", tr("disableLocal"))
				}
			})
			if !p.stored && send {
				kit.Toggle(&f.AllowWrites, tr("allowWrites"), "")
			}
			if !p.stored {
				p.disclosure("transfer", tr("transferOptions"), func() {
					if send {
						p.textField(tr("customCode"), &f.Code)
						transport, _ := f.Options["transport"].(string)
						if transport == "" {
							transport = "auto"
						}
						p.optionSelect(tr("transport"), transport, []kit.SelectOption{
							{Value: "auto", Label: tr("auto")}, {Value: "derp", Label: tr("derp")}, {Value: "relay", Label: tr("relayOnly")},
						}, func(v string) { f.Options["transport"] = v })
					}
					collision := "ask"
					if f.Options["rename"] == true {
						collision = "rename"
					} else if f.Options["overwrite"] == true {
						collision = "overwrite"
					}
					p.optionSelect(tr("collision"), collision, []kit.SelectOption{
						{Value: "ask", Label: tr("ask")}, {Value: "rename", Label: tr("rename")}, {Value: "overwrite", Label: tr("overwrite")},
					}, func(v string) { f.Options["rename"], f.Options["overwrite"] = v == "rename", v == "overwrite" })
					p.optionField("curve", tr("curve"), "", false)
					if send {
						p.optionField("hashAlgorithm", tr("hash"), "", false)
						p.optionField("throttleUpload", tr("throttle"), "", false)
						p.optionToggle("zipFolder", tr("zip"))
						p.optionToggle("gitIgnore", tr("gitIgnore"))
						p.optionToggle("noCompress", tr("noCompress"))
						p.optionToggle("noMultiplexing", tr("noMulti"))
						p.optionToggle("ask", tr("verifyPeer"))
						p.optionField("exclude", tr("exclude"), "", true)
						p.optionField("excludeFile", tr("excludeFile"), "", true)
					}
				})
			}
		})
	})
}

// records are the tasks this panel lists.
func (p *transferPanel) records() []taskRecord {
	var records []taskRecord
	gofile := p.gofile()
	for _, item := range p.items {
		mode := item.Spec.Mode
		if p.stored {
			if strings.HasPrefix(mode, "store_") && (item.Spec.StoreOrigin == gofileOrigin) == gofile {
				records = append(records, item)
			}
		} else if slices.Contains([]string{"send", "receive", "share_server", "share_client"}, mode) {
			records = append(records, item)
		}
	}
	return records
}

func (p *transferPanel) tasksView() {
	title := "receivingAndHistory"
	if p.stored {
		title = "tasks"
	}
	records := p.records()
	// With no tasks, the empty sentence is the section's description, at
	// the same distance from the heading as every other description.
	empty := ""
	if len(records) == 0 {
		empty = tr("noTasks")
		if p.stored && p.direction == "send" {
			empty = tr("storeEmpty")
		} else if p.stored {
			empty = tr("storeReceiveEmpty")
		}
	}
	kit.Section(icons.RefreshCw, tr(title), kit.Visible(empty), func() {
		if len(records) == 0 {
			return
		}
		kit.Panel(func() {
			for _, item := range records {
				if strings.HasPrefix(item.Spec.Mode, "share_") {
					task := p.tasks[item.ID]
					if task == nil {
						task = &peerTask{env: p.env}
						p.tasks[item.ID] = task
					}
					task.View(item, "share", p.busy, p.action, func(v string) { p.copy(v) }, p.reveal == item.ID, func() { p.reveal = "" })
					continue
				}
				p.taskView(item)
			}
		})
	})
}

func (p *transferPanel) taskView(item taskRecord) {
	c := ui.Current()
	theme := c.Theme()
	s := item.State
	r := s.Result
	if r == nil {
		r = &taskResult{}
	}
	expired := false
	if r.ExpiresAt != "" {
		if when, err := time.Parse(time.RFC3339Nano, r.ExpiresAt); err == nil && !when.After(time.Now()) {
			expired = true
		}
	}
	available := (s.Status == "completed" || !p.stored && s.Status == "running") && !r.Revoked && !expired
	code := r.Code
	if code == "" {
		code = s.Code
	}
	image := r.QR
	if image == "" {
		image = s.QR
	}
	var current, maximum float64
	description := ""
	if s.StoreProgress != nil {
		current, maximum, description = s.StoreProgress.TotalBytes, s.StoreProgress.TotalSize, s.StoreProgress.FileName
	} else if s.Progress != nil && s.Progress.Progress != nil {
		bar := s.Progress.Progress
		current, maximum, description = bar.CurrentNum, bar.Max, bar.Description
	}
	statuses := map[string]string{"running": "runningTask", "completed": "completedTask", "failed": "failedTask", "cancelled": "cancelledTask", "interrupted": "interruptedTask"}
	status := s.Status
	if key, ok := statuses[status]; ok {
		status = tr(key)
	}
	fallback := "receive"
	switch item.Spec.Mode {
	case "store_inspect":
		fallback = "inspect"
	case "store_revoke":
		fallback = "revoke"
	case "send":
		fallback = "sendText"
	}
	article := ui.Column().Key(item.ID).Style(style.Width(style.Fill), style.Padding(kit.RowPadY, kit.RowPadX), style.Gap(12))
	if p.reveal == item.ID && (s.Ready || s.Status != "running") {
		// The result shows once per send, not on every progress read.

		article.ScrollIntoView(ui.ScrollIntoViewOptions{})
		p.reveal = ""
	}
	article.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Justify(style.SpaceBetween)).Children(func() {
			kit.Strong(item.title(tr(fallback))).Style(style.MinWidth(0), style.Grow(1))
			kit.Caption(status)
		})
		if maximum > 0 {
			line := description + " · " + tr("fileProgress") + " " + size(current) + " / " + size(maximum)
			if s.Progress != nil && s.Progress.Progress != nil && s.Progress.Progress.KBsPerSecond > 0 {
				line += " · " + size(s.Progress.Progress.KBsPerSecond*1024) + "/s"
			}
			kit.Help(line)
			ui.ProgressBar(min(1, current/maximum)).Style(style.Width(style.Fill)).Label(tr("fileProgress"))
		}
		if s.Status == "running" && maximum == 0 && s.Prompt == nil {
			kit.Help(tr("waitTask"))
		}

		if available && (code != "" || image != "" || r.Link != "") {
			// The code, its link and their buttons read as one centered block.
			ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				if image != "" {
					heading := "scanToReceive"
					if p.stored {
						heading = "storeReady"
					}
					kit.Strong(tr(heading))
					qrImage(image, tr(heading))
				}
				if p.stored {
					kit.Help(tr("storeReceiveHint")).Style(style.TextAlign(style.Center))
				}
				if r.Link != "" {
					ui.Text(r.Link).Selectable().Style(style.MinWidth(0), style.TextAlign(style.Center))
				}
				if !p.stored && code != "" {

					ui.Text(code).Style(style.Font(kit.MonoFont), style.FontSize(theme.Rem(1.25)), style.MinWidth(0), style.TextAlign(style.Center)).Selectable()
				}
				ui.Row().Style(style.Gap(8), style.Wrap(true), style.Justify(style.Center)).Children(func() {

					if r.Link != "" {
						kit.PrimaryButton(tr("linkCopy"), icons.Copy, false).OnClick(bindui.Action(func() {
							p.copy(r.Link)
						}))
					}

					if r.Service == "gofile" && r.Link != "" {
						kit.Button(tr("openCloudDownload"), icons.Download, false).OnClick(bindui.Action(func() {
							link := r.Link
							p.action(func() error {
								return p.env.Host.CallCompletingInto("interconnect.transfer_open_cloud", map[string]any{"url": link}, nil)
							}, nil)
						}))
					}

					if !p.stored && code != "" {
						kit.Button(tr("codeCopy"), icons.Copy, false).OnClick(bindui.Action(func() {
							p.copy(code)
						}))
					}
				})
				if r.ExpiresAt != "" {
					line := tr("expiresAt") + " " + formatTime(r.ExpiresAt)
					if r.Downloads > 0 {
						line += " · " + tr("downloads") + " " + kit.Itoa(r.Downloads)
					}
					kit.Help(line).Style(style.TextAlign(style.Center))
				}
				if p.stored && code != "" {
					p.disclosure("native:"+item.ID, tr("storeNativeCode"), func() {
						ui.Text(code).Selectable().Style(style.MinWidth(0))
						ui.Row().Children(func() {
							kit.Button(tr("codeCopy"), icons.Copy, false).OnClick(bindui.Action(func() {
								p.copy(code)
							}))
						})
					})
				}
			})
		}
		if r.Revoked {
			kit.Help(tr("revoked"))
		} else if expired {
			kit.Help(tr("storeExpired"))
		}
		for _, warning := range []string{s.Error, s.PersistenceError, s.CleanupError, s.NotificationError} {
			if warning != "" {
				kit.Notice(kit.Failure, "", warning, nil)
			}
		}
		if s.Prompt != nil {
			p.promptView(item.ID, s.Prompt, s.Output, "transfer_answer")
		}
		if r.Manifest != nil {
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				for _, file := range r.Manifest.F {
					ui.Row().Key(file.N).Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Justify(style.SpaceBetween)).Children(func() {
						ui.Text(file.N).Style(style.MinWidth(0))
						kit.Caption(size(file.S))
					})
				}
			})
			ui.Row().Children(func() {
				kit.Button(tr("accept"), icons.Download, false).Disabled(p.busy).OnClick(bindui.Action(func() {
					code, output := item.Spec.Code, item.Spec.OutputDir
					p.start("store_receive", func(f *transferForm) { f.Code, f.OutputDir = code, output })
				}))
			})
		}
		if r.TextPath != "" {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				ui.Text(tr("textReceived") + " " + r.TextPath).Selectable().Style(style.MinWidth(0))
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
					id := item.ID
					kit.Button(tr("openText"), nil, false).OnClick(bindui.Action(func() {
						p.action(func() error {
							return p.env.Host.CallCompletingInto("interconnect.transfer_text_open", map[string]any{"id": id}, nil)
						}, nil)
					}))
					kit.Button(tr("copyReceivedText"), icons.Copy, false).OnClick(bindui.Action(func() {
						text := ""
						p.action(func() error {
							return p.env.Host.CallCompletingInto("interconnect.transfer_text", map[string]any{"id": id}, &text)
						}, func() { p.copy(text) })
					}))
				})
			})
		}
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
			id := item.ID
			call := func(method string) {
				p.action(func() error {
					return p.env.Host.CallCompletingInto("interconnect."+method, map[string]any{"id": id}, nil)
				}, nil)
			}
			if s.Status == "running" {
				kit.Button(tr("cancel"), icons.Square, false).Disabled(p.busy).OnClick(bindui.Action(func() {
					call("transfer_stop")
				}))
				return
			}
			live := item.Spec.Mode == "store_send" && (r.Code != "" || r.ID != "") && !r.Revoked

			if live {
				kit.Button(tr("revoke"), nil, false).Disabled(p.busy).OnClick(bindui.Action(func() {
					call("share_revoke")
				}))
			}
			// Finished records, succeeded or failed, can always go; a share
			// still online asks first, as it cannot be revoked afterwards.

			kit.GhostButton(tr("forget"), icons.Trash2, false).Disabled(p.busy).OnClick(bindui.Action(func() {
				if live && !expired {
					p.forgetting = id
				} else {
					p.action(func() error {
						return p.env.Host.CallCompletingInto("interconnect.transfer_remove", map[string]any{"id": id, "force": live}, nil)
					}, nil)
				}
			}))
			if p.forgetting == id {
				open := true
				if kit.Dialog(&open, kit.DialogOptions{Title: tr("forgetLiveShare"), Message: tr("forgetLiveShareHint"),
					Confirm: tr("forget"), Cancel: i18n.T("common.cancel"), Danger: true}) {
					open = false
					p.action(func() error {
						return p.env.Host.CallCompletingInto("interconnect.transfer_remove", map[string]any{"id": id, "force": true}, nil)
					}, nil)
				}
				if !open {
					p.forgetting = ""
				}
			}

			if item.Spec.Mode != "store_revoke" {
				kit.GhostButton(tr("reuse"), icons.Play, false).Disabled(p.busy).OnClick(bindui.Action(func() {
					p.reuse(item.Spec)
				}))
			}
		})
		if s.Output != "" || s.Detail != "" {
			p.disclosure("details:"+item.ID, tr("details"), func() {
				text := s.Detail
				if text != "" && s.Output != "" {
					text += "\n"
				}
				ui.Text(text+s.Output).Style(style.Font(kit.MonoFont), style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
			})
		}
	})
}

// reuse fills the composer with a past task's request.
func (p *transferPanel) reuse(spec taskSpec) {
	form := initialForm()
	data, _ := json.Marshal(spec.raw)
	_ = json.Unmarshal(data, &form)
	if form.Options == nil {
		form.Options = map[string]any{}
	}
	if form.Paths == nil {
		form.Paths = []string{}
	}
	p.setForm(form)
	p.direction = "receive"
	if strings.HasSuffix(spec.Mode, "send") {
		p.direction = "send"
	}
	p.payload = "files"
	if spec.Text != "" {
		p.payload = "text"
	}
	p.message = tr("restoreDraft")
}

// promptView answers a question the transfer asks: yes, no, or text.
func (p *transferPanel) promptView(id string, question *prompt, output, method string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		kit.Strong(tr("confirmation"))
		text := output
		if len(text) > 4096 {
			text = text[len(text)-4096:]
		}
		ui.Text(text+question.Text).Style(style.Font(kit.MonoFont), style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
		answer := func(value string) {
			promptID := question.ID
			p.action(func() error {
				return p.env.Host.CallCompletingInto("interconnect."+method, map[string]any{"id": id, "promptId": promptID, "answer": value}, nil)
			}, nil)
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			for _, value := range []string{"yes", "no"} {
				kit.Button(tr(value), nil, false).Disabled(p.busy).OnClick(bindui.Action(func() {
					answer(value)
				}))
			}
			text := p.answers[id]
			if text == nil {
				text = new(string)
				p.answers[id] = text
			}
			kit.TextInput(text).Style(style.Grow(1), style.MinWidth(120)).Label(tr("answer"))
			kit.Button(tr("reply"), nil, false).Disabled(p.busy || *text == "").OnClick(bindui.Action(func() {
				answer(*text)
			}))
		})
	})
}

func formatTime(value string) string {
	when, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return value
	}
	return when.Local().Format("2006/1/2 15:04:05")
}
