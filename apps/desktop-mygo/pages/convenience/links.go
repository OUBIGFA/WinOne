package convenience

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/internal/directorylinks"
)

// React source: features/directory-links.tsx and directory-links-menu.tsx.

// The links tab's own tabs.
const (
	linksBatch = iota
	linksScan
	linksMigration
)

// linkLaunchItem is a prefill waiting for the workspace: paths Explorer
// or a drop gave, for the sources or the destination, with options.
type linkLaunchItem struct {
	paths   []string
	options *linkLaunch
	target  bool
}

// linksTab is file and folder links: creating them, finding existing ones
// with their history, moving folders behind a link, and Explorer's menu.
// Every status shown comes from the Host's inspection of the entry's type,
// identity and access, never from an earlier successful creation.
type linksTab struct {
	env       *core.Env
	tab       int
	batch     *linkBatch
	scan      *linkScan
	archive   linkArchive
	migration *linkMigration
	records   []directorylinks.Record
	selected  map[string]bool
	busy      bool
	loading   bool
	closed    bool
	err       string
	notice    string
	action    int
	confirm   *directorylinks.Record
	forget    bool
	confirmOn bool
	queue     []linkLaunchItem
	open      map[string]bool
	details   map[string]bool
	menu      *directorylinks.ExplorerMenuState
	menuBusy  bool
	menuErr   string
}

func newLinksTab(env *core.Env) *linksTab {
	t := &linksTab{env: env, batch: newLinkBatch(env), scan: newLinkScan(env), migration: newLinkMigration(env),
		selected: map[string]bool{}, open: map[string]bool{}, details: map[string]bool{}, loading: true}
	t.archive.env = env
	// A prefill queued before this page showed.
	core.Go(env, func() (core.Intent, error) {
		var pending core.Intent
		err := env.Host.CallCompletingInto("directory-links.pending", nil, &pending)
		return pending, err
	}, func(pending core.Intent, err error) {
		if t.closed {
			return
		}
		if err != nil {
			t.err = err.Error()
			return
		}
		if pending.Requested {
			t.Queue(pending)
		}
	})
	core.Go(env, func() ([]directorylinks.Record, error) {
		var rows []directorylinks.Record
		if err := env.Host.CallCompletingInto("directory-links.list", nil, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	}, func(rows []directorylinks.Record, err error) {
		if t.closed {
			return
		}
		if err != nil {
			t.loading, t.err = false, err.Error()
			return
		}
		t.records = rows
		var ids []string
		for _, row := range rows {
			if row.Status != "removed" {
				ids = append(ids, row.ID)
			}
		}
		if len(ids) == 0 {
			t.loading = false
			return
		}
		core.Go(env, func() ([]directorylinks.Record, error) {
			var checked []directorylinks.Record
			err := env.Host.CallCompletingInto("directory-links.inspectBatch", map[string]any{"ids": ids}, &checked)
			return checked, err
		}, func(checked []directorylinks.Record, err error) {
			t.loading = false
			if t.closed {
				return
			}
			if err != nil {
				t.err = err.Error()
				return
			}
			t.merge(checked)
		})
	})
	core.Go(env, func() (directorylinks.ExplorerMenuState, error) {
		var state directorylinks.ExplorerMenuState
		err := env.Host.CallCompletingInto("directory-links.menu.get", nil, &state)
		return state, err
	}, func(state directorylinks.ExplorerMenuState, err error) {
		if err != nil {
			t.menuErr = err.Error()
			return
		}
		t.menu = &state
	})
	return t
}

// Queue takes a prefill from Explorer's command; it applies once nothing
// on the page is busy.
func (t *linksTab) Queue(intent core.Intent) {
	item := linkLaunchItem{paths: intent.Paths}
	if len(intent.Options) > 0 && string(intent.Options) != "null" {
		var options linkLaunch
		if json.Unmarshal(intent.Options, &options) == nil {
			item.options = &options
		}
	}
	t.queue = append(t.queue, item)
}

// merge replaces records by ID and adds new ones.
func (t *linksTab) merge(changed []directorylinks.Record) {
	for _, row := range changed {
		if i := slices.IndexFunc(t.records, func(r directorylinks.Record) bool { return r.ID == row.ID }); i >= 0 {
			t.records[i] = row
		} else {
			t.records = append(t.records, row)
		}
	}
}

func (t *linksTab) childBusy() bool {
	return t.batch.busy || t.batch.source.loading || t.batch.target.loading || t.batch.rename != nil ||
		t.scan.busy || t.archive.busy || t.migration.busy() || t.menuBusy
}

// work runs one history operation at a time.
func (t *linksTab) work(run func() error, done func()) {
	if t.busy {
		return
	}
	t.action++
	id := t.action
	t.busy, t.err, t.notice = true, "", ""
	core.Do(t.env, run, func(err error) {
		if t.closed || id != t.action {
			return
		}
		t.busy = false
		if err != nil {
			t.err = err.Error()
			return
		}
		if done != nil {
			done()
		}
	})
}

func (t *linksTab) refresh(ids []string) {
	var checked []directorylinks.Record
	t.work(func() error {
		return t.env.Host.CallCompletingInto("directory-links.inspectBatch", map[string]any{"ids": ids}, &checked)
	}, func() { t.merge(checked) })
}

func (t *linksTab) forgetInvalid() {
	var result struct {
		Records   []directorylinks.Record `json:"records"`
		Forgotten int                     `json:"forgotten"`
	}
	t.work(func() error {
		return t.env.Host.CallCompletingInto("directory-links.forgetInvalid", map[string]any{"confirmed": true}, &result)
	}, func() {
		t.records = result.Records
		for id := range t.selected {
			if !slices.ContainsFunc(result.Records, func(r directorylinks.Record) bool { return r.ID == id }) {
				delete(t.selected, id)
			}
		}
		t.notice = i18n.T("links.invalidForgotten", "count", result.Forgotten)
	})
}

func (t *linksTab) confirmAction() {
	if t.confirm == nil {
		return
	}
	record, forget := *t.confirm, t.forget
	var row directorylinks.Record
	t.work(func() error {
		if forget {
			return t.env.Host.CallCompletingInto("directory-links.forget", map[string]any{"id": record.ID, "confirmed": true}, nil)
		}
		return t.env.Host.CallCompletingInto("directory-links.remove", map[string]any{"id": record.ID, "confirmed": true, "checkedAt": record.CheckedAt}, &row)
	}, func() {
		if forget {
			t.records = slices.DeleteFunc(t.records, func(r directorylinks.Record) bool { return r.ID == record.ID })
			t.notice = i18n.T("links.forgotten")
		} else {
			t.merge([]directorylinks.Record{row})
			t.notice = i18n.T("links.removed")
		}
		delete(t.selected, record.ID)
		t.confirm, t.confirmOn = nil, false
	})
}

func (t *linksTab) setMenu(enabled bool) {
	t.menuBusy, t.menuErr = true, ""
	core.Go(t.env, func() (directorylinks.ExplorerMenuState, error) {
		var state directorylinks.ExplorerMenuState
		err := t.env.Host.CallCompletingInto("directory-links.menu.set", map[string]any{"enabled": enabled}, &state)
		return state, err
	}, func(state directorylinks.ExplorerMenuState, err error) {
		t.menuBusy = false
		if err != nil {
			t.menuErr = err.Error()
			return
		}
		t.menu = &state
	})
}

// openMigration shows a history action in the migration tab, through the
// guard, as it replaces that tab's form.
func (t *linksTab) openMigration(record directorylinks.Record, action string, index int) {
	t.env.RequestChange(func() {
		t.migration.choose(migrationSelection{record: record, action: action, index: index})
		t.tab = linksMigration
	})
}

func (t *linksTab) Close() {
	t.closed = true
	t.migration.Close()
	t.batch.sourcePane.pasting = false
	for _, source := range []string{"directory-links", "directory-links-batch", "directory-links-scan", "directory-links-archive", "directory-links-migration", "directory-links-menu"} {
		t.env.Activity.Report(source, false, false, nil)
	}
}

// applyQueue takes waiting prefills once nothing runs: sources join the
// selection, the last destination opens, the last options apply.
func (t *linksTab) applyQueue(disabled bool) {
	if disabled || t.busy || t.childBusy() || len(t.queue) == 0 {
		return
	}
	var sources []string
	var destination *linkLaunchItem
	var options *linkLaunch
	for i := range t.queue {
		item := &t.queue[i]
		if item.target {
			destination = item
		} else {
			sources = append(sources, item.paths...)
		}
		if item.options != nil {
			options = item.options
		}
	}
	t.queue = nil
	if len(sources) > 0 {
		t.batch.add(sources)
	}
	if destination != nil {
		t.batch.dropDestination(destination.paths)
	}
	if options != nil {
		t.batch.launch(*options)
	}
	t.tab = linksBatch
}

func (t *linksTab) View(locked bool) {
	// Links act on the file system; they wait while the shell reads its
	// state, as the React page's actions did.
	disabled := false
	t.env.Activity.Report("directory-links", false, t.busy, nil)
	t.env.Activity.Report("directory-links-menu", false, t.menuBusy, nil)
	t.batch.Report()
	t.scan.Report()
	t.archive.Report()
	t.migration.Report()
	t.applyQueue(disabled)
	pageLocked := disabled || t.busy || t.childBusy() || t.loading
	changed := t.merge
	root := ui.Column().Style(style.Width(style.Fill), style.Gap(16))
	root.Children(func() {
		kit.SubTabs(&t.tab, []string{i18n.T("links.createWorkspace"), i18n.T("links.findExisting"), i18n.T("links.migrationTitle")}, t.env.RequestChange)
		if t.err != "" {
			kit.Notice(kit.Failure, "", t.err, nil)
		}
		if t.notice != "" {
			kit.Notice(kit.Info, "", t.notice, nil)
		}
		switch t.tab {
		case linksBatch:
			kit.Help(i18n.T("links.intro"))
			t.batch.View(disabled || t.loading || t.busy, changed)
		case linksScan:
			t.scan.View(disabled || t.loading || t.busy, changed)
			t.history(disabled, pageLocked)
		default:
			t.migration.View(disabled || t.busy || t.loading || t.batch.busy || t.scan.busy || t.archive.busy, changed)
		}
		t.menuView(disabled)
	})
	// Files dropped elsewhere on the page join the sources, as Explorer's
	// command does, and show the workspace.

	bindui.Files(root, false, func(files []string) { t.queue = append(t.queue, linkLaunchItem{paths: files}) })
	t.confirmDialog()
}

// menuView switches Explorer's "create link" command.
func (t *linksTab) menuView(disabled bool) {
	kit.Panel(func() {
		on := t.menu != nil && t.menu.Enabled
		unavailable := disabled || t.busy || t.menuBusy || t.menu == nil || t.menu.Conflict != ""

		kit.Toggle(&on, i18n.T("links.explorerIntegration"), i18n.T("links.explorerMenuHint")).Disabled(unavailable).OnChange(bindui.Action(func() {
			t.setMenu(on)
		}))

		if t.menu != nil && t.menu.Partial {

			ui.Column().Style(style.Padding(0, kit.RowPadX, 12)).Children(func() { kit.InlineError(i18n.T("links.explorerMenuPartial")) })
		}

		if t.menu != nil && t.menu.Conflict != "" {

			ui.Column().Style(style.Padding(0, kit.RowPadX, 12)).Children(func() { kit.InlineError(t.menu.Conflict) })
		}

		if t.menuErr != "" {

			ui.Column().Style(style.Padding(0, kit.RowPadX, 12)).Children(func() { kit.InlineError(t.menuErr) })
		}
	}).Label(i18n.T("links.explorerIntegration"))
}

// invalidLink reports a record whose link no longer stands. Unknown and
// offline results stay valid: failing to inspect proves nothing.
func invalidLink(r directorylinks.Record) bool {
	return slices.Contains([]string{"broken", "replaced", "target-changed", "source-changed", "unlinked", "removed"}, r.Status)
}

type linkGroup struct {
	key, target string
	directory   bool
	records     []directorylinks.Record
}

// groupLinks groups records by what they point at: folders first, then by
// path, numbers in order; newest first within a group.
func groupLinks(records []directorylinks.Record) []linkGroup {
	index := map[string]int{}
	var groups []linkGroup
	for _, record := range records {
		key := pathKey(record.TargetPath)
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, linkGroup{key: key, target: record.TargetPath, directory: record.ObjectType == "directory"})
		}
		groups[i].records = append(groups[i].records, record)
	}
	when := func(r directorylinks.Record) string {
		if r.CreatedAt != "" {
			return r.CreatedAt
		}
		return r.RegisteredAt
	}
	for i := range groups {
		slices.SortStableFunc(groups[i].records, func(a, b directorylinks.Record) int {
			if c := strings.Compare(when(b), when(a)); c != 0 {
				return c
			}
			return strings.Compare(a.LinkPath, b.LinkPath)
		})
	}
	slices.SortStableFunc(groups, func(a, b linkGroup) int {
		if a.directory != b.directory {
			if a.directory {
				return -1
			}
			return 1
		}
		return naturalCompare(a.key, b.key)
	})
	return groups
}

// naturalCompare orders text with its numbers by value, as
// localeCompare(..., {numeric: true}) does.
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digits(a), digits(b)
		if da > 0 && db > 0 {
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if len(na) != len(nb) {
				return len(na) - len(nb)
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return int(a[0]) - int(b[0])
		}
		a, b = a[1:], b[1:]
	}
	return len(a) - len(b)
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

func formatLinkTime(value string) string {
	if value == "" {
		return i18n.T("links.neverChecked")
	}
	when, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return value
	}
	return when.Local().Format("2006/1/2 15:04:05")
}

// history lists the registered links by what they point at, each with its
// latest inspection and actions.
func (t *linksTab) history(disabled, locked bool) {
	pal := kit.Colors()
	ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Role(ui.RoleGroup).Label(i18n.T("links.history")).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.GapX(16), style.GapY(12), style.Wrap(true), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1)).Children(func() {
				ui.Icon(icons.History).Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted))
				kit.Heading(i18n.T("links.history")).Role(ui.RoleHeading).Level(3)
				kit.Caption(kit.Itoa(len(t.records)))
			})
			ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
				var ids []string
				for id := range t.selected {
					ids = append(ids, id)
				}
				kit.Button(i18n.T("links.checkSelected"), icons.RefreshCw, false).Disabled(locked || len(ids) == 0).OnClick(bindui.Action(func() {
					t.refresh(ids)
				}))
				kit.Button(i18n.T("links.checkAll"), icons.RefreshCw, false).Disabled(locked || len(t.records) == 0).OnClick(bindui.Action(func() {
					all := make([]string, len(t.records))
					for i, r := range t.records {
						all[i] = r.ID
					}
					t.refresh(all)
				}))
				kit.Button(i18n.T("links.forgetInvalid"), icons.Trash2, false).Description(i18n.T("links.forgetInvalidHint")).
					Disabled(locked || len(t.records) == 0).OnClick(bindui.Action(func() {
					t.forgetInvalid()
				}))
			})
		})
		var ids []string
		for _, r := range t.records {
			if t.selected[r.ID] {
				ids = append(ids, r.ID)
			}
		}
		t.archive.View(ids, disabled || t.busy || t.loading || t.childBusy(), t.merge)
		if t.busy || t.loading {
			key := "links.working"
			if t.loading {
				key = "links.checking"
			}
			kit.Status(i18n.T(key))
		}
		if !t.loading && len(t.records) == 0 {
			kit.Help(i18n.T("links.empty"))
		}

		if len(t.records) > 0 {
			all := len(t.selected) == len(t.records)

			box := bindui.Mixed(&all, len(t.selected) > 0 && !all, i18n.T("links.selectAll")).Disabled(locked)

			box.OnChange(bindui.Action(func() {
				t.selected = map[string]bool{}
				if all {
					for _, r := range t.records {
						t.selected[r.ID] = true
					}
				}
			}))
		}

		for _, group := range groupLinks(t.records) {
			open := t.open[group.key]

			ui.Column().Key(group.key).Style(style.Width(style.Fill), style.Radius(kit.PanelRadius), style.BorderWidth(1), style.BorderColor(pal.Hairline)).Children(func() {
				header := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(12, 12), style.Gap(8), style.Justify(style.Start), style.Align(style.Center)).Label(group.target).
					Description(group.target).Expanded(open)

				header.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
				header.Children(func() {
					chevron := icons.ChevronRight
					if open {
						chevron = icons.ChevronDown
					}
					ui.Icon(chevron).Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					icon := icons.File
					if group.directory {
						icon = icons.Folder
					}
					ui.Icon(icon).Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
						ui.Text(pathName(group.target)).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
						kit.Help(group.target).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
					})
					kit.Caption(i18n.T("links.groupCount", "count", len(group.records))).Style(style.NoShrink(true))
				})

				header.OnClick(bindui.Action(func() {
					t.open[group.key] = !open
				}))
				if !open {
					return
				}

				ui.Column().Style(style.Width(style.Fill), style.BorderColor(pal.Hairline), style.BorderWidth(1, 0, 0, 0)).Dividers(style.Rule{Width: 1, Color: pal.Hairline}).Children(func() {
					for _, record := range group.records {
						t.recordView(record, locked)
					}
				})
			})
		}
	})
}

func (t *linksTab) recordView(record directorylinks.Record, locked bool) {
	invalid := invalidLink(record)
	row := ui.Column().Key(record.ID).Style(style.Width(style.Fill), style.Padding(12, kit.RowPadX), style.Gap(8))
	if invalid {

		row.Style(style.TextColor(style.Palette.TextMuted))
	}
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			on := t.selected[record.ID]

			bindui.Checkbox(&on, "").Label(i18n.T("links.select", "name", record.Name)).Disabled(locked).OnChange(bindui.Action(func() {
				if on {
					t.selected[record.ID] = true
				} else {
					delete(t.selected, record.ID)
				}
			}))
			kit.Strong(record.Name).Style(style.Grow(1), style.MinWidth(0))
			kindLabel(record.Kind)
		})
		ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Children(func() {
			status := kit.Strong(i18n.T("links.status." + record.Status)).Style(style.FontSize(kit.HelpSize()))
			if record.Status != "active" {

				status.Style(style.TextColor(style.Palette.TextMuted))
			}
			reason := "links.reason." + record.Reason
			text := record.Reason
			if i18n.Has(reason) {
				text = i18n.T(reason)
			}
			kit.Help(text)
		})
		kit.Caption(i18n.T("links.checked") + "：" + formatLinkTime(record.CheckedAt))
		ui.Row().Style(style.Width(style.Fill), style.GapX(12), style.GapY(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			expected := "links.expectedTarget"
			if record.Kind == "hardlink" {
				expected = "links.recordedSource"
			}
			ui.Column().Style(style.Basis(200), style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				kit.Caption(i18n.T(expected))
				ui.Text(record.TargetPath).Style(style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
			})
			ui.Icon(icons.ArrowRight).Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted))
			ui.Column().Style(style.Basis(200), style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				kit.Caption(i18n.T("links.newEntry"))
				ui.Text(record.LinkPath).Style(style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
			})
		})
		open := t.details[record.ID]

		ui.Collapsible(i18n.T("links.details"), bindui.Value(&open), func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Padding(8, 0)).Children(func() {
				created, label := record.CreatedAt, "links.createdAt"
				if created == "" {
					created, label = record.RegisteredAt, "links.registeredAt"
				}
				facts := []kit.Fact{{Label: i18n.T(label), Value: formatLinkTime(created)}}
				if record.ActualType != "" {
					facts = append(facts, kit.Fact{Label: i18n.T("links.actualType"), Value: record.ActualType})
				}
				if record.ActualTarget != "" {
					facts = append(facts, kit.Fact{Label: i18n.T("links.rawTarget"), Value: record.ActualTarget})
				}
				if record.ResolvedTarget != "" {
					facts = append(facts, kit.Fact{Label: i18n.T("links.resolvedTarget"), Value: record.ResolvedTarget})
				}
				kit.Facts(facts)
				if record.Kind == "hardlink" && record.LinkCount > 0 {
					kit.Help(i18n.T("links.linksCount", "count", record.LinkCount))
				}
				if record.Accessible {
					kit.Help(i18n.T("links.dataAvailable"))
				}
				if record.Detail != "" {
					kit.InlineError(record.Detail)
				}
			})
		}).Style(style.FontSize(kit.HelpSize()))
		t.details[record.ID] = open
		if j := record.Migration; j != nil {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
				phase := "links.migrationPhase." + j.Phase
				phaseText := j.Phase
				if i18n.Has(phase) {
					phaseText = i18n.T(phase)
				}
				kit.Help(i18n.T("links.migrationHistory") + " · " + phaseText + " · " + migrationSize(float64(j.Bytes)))
				if j.Message != "" {
					kit.InlineError(j.Message)
				}
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {

					if j.Operation == "migrate" && j.Phase == "complete" && record.Status == "active" {
						kit.Button(i18n.T("links.migrationRestore"), nil, false).Disabled(locked).OnClick(bindui.Action(func() {
							t.openMigration(record, "restore", 0)
						}))
					}

					if j.Phase != "complete" && j.Phase != "failed" {
						kit.Button(i18n.T("links.migrationAction.recover"), nil, false).Disabled(locked).OnClick(bindui.Action(func() {
							t.openMigration(record, "recover", 0)
						}))
					}
				})
				for i, backup := range j.Retained {
					index := i
					ui.Column().Key(i).Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
						kit.Help(i18n.T("links.migrationRetained") + "：" + backup.Path).Selectable()
						ui.Row().Children(func() {
							kit.Button(i18n.T("links.migrationAction.cleanup"), nil, false).Disabled(locked).OnClick(bindui.Action(func() {
								t.openMigration(record, "cleanup", index)
							}))
						})
					})
				}
			})
		}
		ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
			kit.Button(i18n.T("links.check"), icons.RefreshCw, false).Disabled(locked || record.Status == "removed").OnClick(bindui.Action(func() {
				t.refresh([]string{record.ID})
			}))
			kit.Button(i18n.T("links.openLocation"), icons.FolderOpen, false).Disabled(locked).OnClick(bindui.Action(func() {
				id := record.ID
				t.work(func() error {
					return t.env.Host.CallCompletingInto("directory-links.reveal", map[string]any{"id": id, "side": "link"}, nil)
				}, nil)
			}))
			migrating := record.Migration != nil && record.Migration.Phase != "complete"
			removable := !slices.Contains([]string{"removed", "restored", "replaced"}, record.Status) && !migrating && record.EntryIdentity.File != ""

			kit.Button(i18n.T("links.remove"), icons.Trash2, false).Disabled(locked || !removable).OnClick(bindui.Action(func() {
				r := record
				t.confirm, t.forget, t.confirmOn = &r, false, true
			}))
			kit.GhostButton(i18n.T("links.forget"), icons.Unlink, false).Disabled(locked).OnClick(bindui.Action(func() {
				r := record
				t.confirm, t.forget, t.confirmOn = &r, true, true
			}))
		})
	})
}

func (t *linksTab) confirmDialog() {
	if t.confirm == nil {
		return
	}
	record := *t.confirm
	title, hint, confirm := "links.removeTitle", "links.removeHint", "links.confirmRemove"
	if t.forget {
		title, hint, confirm = "links.forgetTitle", "links.forgetHint", "links.confirmForget"
	}

	if kit.Dialog(&t.confirmOn, kit.DialogOptions{
		Title: i18n.T(title), Message: i18n.T(hint), Error: t.err, Danger: true, Busy: t.busy,
		Cancel: i18n.T("links.cancel"), Confirm: i18n.T(confirm),
		Body: func() {
			ui.Text(record.LinkPath).Style(style.Font(kit.MonoFont), style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
			if !t.forget {
				target := record.ResolvedTarget
				if target == "" {
					target = record.ActualTarget
				}
				if target == "" {
					target = record.TargetPath
				}
				ui.Text(i18n.T("links.resolvedTarget")+"："+target).Style(style.Font(kit.MonoFont), style.FontSize(kit.HelpSize()), style.MinWidth(0)).Selectable()
			}
		},
	}) {
		t.confirmAction()
	}
	if !t.confirmOn && !t.busy {
		t.confirm = nil
	}
}
