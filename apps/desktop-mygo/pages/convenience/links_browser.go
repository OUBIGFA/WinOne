package convenience

import (
	"regexp"
	"strings"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
	"winone/internal/directorylinks"
	"winone/modules/nativeui/hint"
)

// React source: features/directory-links-browser.tsx.

var drivePrefix = regexp.MustCompile(`^[A-Za-z]:\\?`)

// pathKey compares Windows paths as one object: separators, case, "." and
// ".." resolved, trailing separators dropped. The Host's answers may remove
// dot segments a user typed; the text shown stays as typed.
func pathKey(path string) string {
	value := strings.ReplaceAll(strings.TrimSpace(path), "/", `\`)
	prefix := ""
	switch {
	case strings.HasPrefix(value, `\\`):
		prefix = `\\`
	case drivePrefix.MatchString(value):
		prefix = drivePrefix.FindString(value)
	case strings.HasPrefix(value, `\`):
		prefix = `\`
	}
	var stack []string
	for _, part := range strings.Split(value[len(prefix):], `\`) {
		switch {
		case part == "" || part == ".":
		case part == ".." && len(stack) > 0 && stack[len(stack)-1] != "..":
			stack = stack[:len(stack)-1]
		default:
			stack = append(stack, part)
		}
	}
	return strings.ToLower(strings.TrimRight(prefix+strings.Join(stack, `\`), `\`))
}

// pathName is a path's last element.
func pathName(path string) string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '\\' || r == '/' })
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

func destinationPath(directory, name string) string {
	return strings.TrimRight(directory, `\/`) + `\` + name
}

// directoryBrowser reads one folder at a time. A read belongs to the
// address that asked for it: typing or navigating again discards older
// answers, so a slow folder never replaces the one shown.
type directoryBrowser struct {
	env      *core.Env
	address  string
	listing  *directorylinks.DirectoryListing
	loading  bool
	err      string
	sequence int
}

func (b *directoryBrowser) edit(value string) {
	b.sequence++
	b.address, b.listing, b.loading, b.err = value, nil, false, ""
}

// load reads directory, or the next page of the listing with more; done
// receives the listing once it shows.
func (b *directoryBrowser) load(directory string, more bool, done func(*directorylinks.DirectoryListing)) {
	requested := strings.TrimSpace(directory)
	if requested == "" {
		if done != nil {
			done(nil)
		}
		return
	}
	b.sequence++
	ticket := b.sequence
	var previous *directorylinks.DirectoryListing
	offset := 0
	if more && b.listing != nil {
		previous, offset = b.listing, len(b.listing.Entries)
	}
	b.address, b.loading, b.err = requested, true, ""
	if !more {
		b.listing = nil
	}
	core.Go(b.env, func() (directorylinks.DirectoryListing, error) {
		var value directorylinks.DirectoryListing
		err := b.env.Host.CallCompletingInto("directory-links.browse", map[string]any{"directory": requested, "offset": offset}, &value)
		return value, err
	}, func(value directorylinks.DirectoryListing, err error) {
		if ticket != b.sequence {
			return
		}
		b.loading = false
		if err != nil {
			b.err = err.Error()
			if done != nil {
				done(nil)
			}
			return
		}
		if previous != nil {
			value.Entries = append(append([]directorylinks.BrowseEntry(nil), previous.Entries...), value.Entries...)
		}
		b.listing, b.address = &value, value.Directory
		if done != nil {
			done(&value)
		}
	})
}

// accept shows a listing read elsewhere, as a dropped destination's.
func (b *directoryBrowser) accept(value directorylinks.DirectoryListing) {
	b.sequence++
	b.address, b.listing, b.loading, b.err = value.Directory, &value, false, ""
}

// folderPane is one side of the workspace: an address, the folder's
// entries, and what is planned there.
type folderPane struct {
	side     string // "source" or "target"
	browser  *directoryBrowser
	disabled bool
	// selected holds the chosen sources by pathKey; kinds tint rows by the
	// link type they have or will have.
	selected  map[string]bool
	kinds     map[string]string
	onSelect  func(paths []string, selected bool)
	onAddress func()
	onRename  func(entry directorylinks.BrowseEntry)
	onPaste   func(text string)
	onError   func(string)
	actions   func()
	// extra shows what is planned or chosen beside the listing, and
	// reports whether it showed anything.
	extra   func() bool
	pasting bool
}

func (p *folderPane) navigate(path string) {
	if p.onAddress != nil {
		p.onAddress()
	}
	p.browser.load(path, false, nil)
}

// linkKindBackground keeps source, destination and preview rows paired by type.
// These hues match the original links workspace; unresolved types stay neutral.
func linkKindBackground(theme *ui.Theme, kind string) s.Color {
	var tint s.Color
	switch kind {
	case "hardlink":
		tint = s.Hex("#527ba8")
	case "junction":
		tint = s.Hex("#8a70a7")
	case "symlink":
		tint = s.Hex("#398b91")
	default:
		return theme.SurfaceHover
	}
	amount := float32(0.18)
	if theme.Dark {
		amount = 0.3
	}
	return theme.Background.Mix(tint, amount)
}

// kindLabel is a link type's badge.
func kindLabel(kind string) {
	c := ui.Current()
	theme, pal := c.Theme(), kit.Colors()

	ui.Box().Style(s.Padding(0, 8), s.Radius(kit.PillRadius), s.BorderWidth(1), s.BorderColor(pal.Hairline), s.Background(linkKindBackground(theme, kind)), s.NoShrink(true)).Children(func() {
		ui.Text(i18n.T("links."+kind)).Style(s.FontSize(kit.CaptionSize()), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
	})
}

func (p *folderPane) View(env *core.Env, height float32) ui.Element {
	c := ui.Current()
	theme, pal := c.Theme(), kit.Colors()
	source := p.side == "source"
	title, addressLabel := "links.targetFolder", "links.location"
	if source {
		title, addressLabel = "links.sourceFolder", "links.sourceFolder"
	}
	b := p.browser
	pane := ui.Column().Style(s.Width(s.Fill), s.Height(height), s.MinHeight(0)).Role(ui.RoleGroup).Label(i18n.T(title))
	pane.Children(func() {

		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(12), s.NoShrink(true), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			kit.Strong(i18n.T(title))
			address := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))
			address.Children(func() {
				in := kit.TextInput(&b.address)
				in.Style(s.Grow(1), s.MinWidth(0)).Placeholder(i18n.T("links.enterFolder")).
					Label(i18n.T(addressLabel)).Disabled(p.disabled)

				in.OnChange(bindui.Action(func() {
					b.edit(b.address)
					if p.onAddress != nil {
						p.onAddress()
					}
				}))
				in.OnSubmit(bindui.Action(func() {
					p.navigate(b.address)
				}))
				open := "links.openTargetFolder"
				if source {
					open = "links.openSourceFolder"
				}
				kit.OutlineIconButton(icons.ChevronRight, i18n.T(open), false).Disabled(p.disabled || strings.TrimSpace(b.address) == "").OnClick(bindui.Action(func() {
					p.navigate(b.address)
				}))
			})
			// A folder dropped on the address opens there.
			widgets.DropArea(env, address, widgets.DropFolders, false, p.disabled, func(paths []string, err error) {
				if err != nil {
					p.onError(err.Error())
					return
				}
				p.navigate(paths[0])
			})
			ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
				browse := "links.pickLocation"
				if source {
					browse = "links.browseSource"
				}
				kit.Button(i18n.T("links.browseFolder"), icons.FolderOpen, false).Label(i18n.T(browse)).Disabled(p.disabled).OnClick(bindui.Action(func() {
					core.Go(env, func() (string, error) { return env.Dialogs.PickFolder(i18n.T("links.browseFolder")) }, func(path string, err error) {
						if err != nil {
							p.onError(err.Error())
						} else if path != "" {
							p.navigate(path)
						}
					})
				}))
				parent, refresh := "links.targetParent", "links.refreshTarget"
				if source {
					parent, refresh = "links.sourceParent", "links.refreshSource"
				}
				hint.Attach(kit.OutlineIconButton(icons.ArrowUp, i18n.T(parent), false), i18n.T("links.parentFolder")).
					Disabled(p.disabled || b.listing == nil || b.listing.Parent == "").OnClick(bindui.Action(func() {
					p.navigate(b.listing.Parent)
				}))
				hint.Attach(kit.OutlineIconButton(icons.RefreshCw, i18n.T(refresh), false), i18n.T("links.refreshFolder")).
					Disabled(p.disabled || b.address == "" || b.loading).OnClick(bindui.Action(func() {
					p.navigate(b.address)
				}))
				if p.actions != nil {
					p.actions()
				}
			})
		})

		if b.err != "" {

			ui.Column().Style(s.Padding(8, 12, 0), s.NoShrink(true)).Children(func() { kit.Notice(kit.Failure, "", b.err, nil) })
		}
		var entries []directorylinks.BrowseEntry
		if b.listing != nil {
			entries = b.listing.Entries
		}
		var selectable []directorylinks.BrowseEntry
		for _, entry := range entries {
			if entry.Error == "" {
				selectable = append(selectable, entry)
			}
		}

		if source && len(selectable) > 0 {
			chosen := 0
			for _, entry := range selectable {
				if p.selected[pathKey(entry.Path)] {
					chosen++
				}
			}
			all := chosen == len(selectable)

			ui.Row().Style(s.Width(s.Fill), s.Padding(12, 12), s.NoShrink(true), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {

				box := bindui.Mixed(&all, chosen > 0 && chosen < len(selectable), i18n.T("links.selectCurrentFolder")).Disabled(p.disabled || b.loading)

				box.OnChange(bindui.Action(func() {
					paths := make([]string, len(selectable))
					for i, entry := range selectable {
						paths[i] = entry.Path
					}
					p.onSelect(paths, all)
				}))
			})
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Role(ui.RoleList).Children(func() {
			shown := false
			if p.extra != nil {
				shown = p.extra()
			}

			switch {
			case b.loading && b.listing == nil:
				ui.Column().Style(s.Padding(20, kit.RowPadX)).Children(func() { kit.Status(i18n.T("links.loadingFolder")) })
			case !b.loading && b.listing == nil && b.err == "" && !shown:
				empty := "links.targetEmpty"
				if source {
					empty = "links.sourceEmpty"
				}
				ui.Column().Style(s.Padding(20, kit.RowPadX)).Children(func() { kit.Help(i18n.T(empty)) })
			case b.listing != nil && len(entries) == 0:
				ui.Column().Style(s.Padding(20, kit.RowPadX)).Children(func() { kit.Help(i18n.T("links.folderEmpty")) })
			}
			for _, entry := range entries {
				p.entryRow(entry, theme, pal)
			}

			if b.listing != nil && b.listing.HasMore {
				ui.Row().Style(s.Padding(12)).Children(func() {
					label := i18n.T("links.loadMore", "shown", len(entries), "total", b.listing.Total)
					kit.Button(label, nil, b.loading).Disabled(p.disabled).OnClick(bindui.Action(func() {
						b.load(b.address, true, nil)
					}))
				})
			}
		})
	})
	// Pasting a list of paths in the source pane, outside its address,
	// selects them; the clipboard is read with the next frame.
	if source && p.onPaste != nil {
		if p.pasting {
			p.pasting = false

			if text := c.Clipboard().Text(); text != "" {
				p.onPaste(text)
			}
		}

		pane.ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputCommand && ev.Text == "paste" && !p.disabled {
				p.pasting = true
				bindui.Refresh()
			}
		})
	}
	return pane
}

func (p *folderPane) entryRow(entry directorylinks.BrowseEntry, theme *ui.Theme, pal kit.Palette) {
	folder := entry.ObjectType == "directory"
	key := pathKey(entry.Path)
	selected := p.selected[key]
	kind := entry.Kind
	if tint := p.kinds[key]; tint != "" {
		kind = tint
	}

	row := ui.Row().Key(entry.Path).Style(s.Width(s.Fill), s.Padding(12, 12), s.Gap(8), s.Wrap(true), s.Align(s.Center), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Role(ui.RoleListItem)
	if selected || kind != "" {

		row.Style(s.Background(linkKindBackground(theme, kind)))
	}
	canRename := p.onRename != nil && !p.disabled && entry.Identity.File != ""
	if p.onRename != nil {
		row.Focusable()

		row.OnKey(func(k ui.KeyEvent) bool {
			if canRename && k.Key == ui.KeyF2 && k.Mods == 0 {
				p.onRename(entry)
				bindui.Refresh()
				return true
			}
			return false
		})
	}
	row.Children(func() {

		if p.side == "source" {
			on := selected

			bindui.Checkbox(&on, "").Label(i18n.T("links.selectSource", "name", entry.Name)).Disabled(p.disabled || entry.Error != "").OnChange(bindui.Action(func() {
				p.onSelect([]string{entry.Path}, on)
			}))
		}
		icon := icons.File
		if folder {
			icon = icons.Folder
		}

		ui.Icon(icon).Style(s.FontSize(16), s.TextColor(theme.TextMuted), s.NoShrink(true))
		// Reserve readable name width; metadata wraps below in a narrow pane.
		ui.Column().Style(s.Basis(160), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4), s.TextAlign(s.Start)).Children(func() {
			if folder {
				open := kit.GhostButton(entry.Name, nil, false).Label(i18n.T("links.openFolder", "name", entry.Name)).
					Description(entry.Path).Disabled(p.disabled).Style(s.Justify(s.Start), s.TextAlign(s.Start), s.Padding(0))
				open.OnClick(bindui.Action(func() {
					p.navigate(entry.Path)
				}))
			} else {
				ui.Text(entry.Name).Description(entry.Path).Style(s.MinWidth(0), s.TextAlign(s.Start))
			}
			if entry.TargetPath != "" {
				kit.Help("→ " + entry.TargetPath).Description(entry.TargetPath)
			}
			if entry.Error != "" {
				kit.InlineError(entry.Error)
			}
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			switch {
			case entry.Kind != "":
				kindLabel(entry.Kind)
				if entry.Error == "" {
					kit.Caption(i18n.T("links.linked"))
				}
			case folder:
				kit.Caption(i18n.T("links.directoryType"))
			default:
				kit.Caption(i18n.T("links.fileType"))
			}
			if p.onRename != nil {
				label := i18n.T("links.renameEntry", "name", entry.Name)
				kit.IconButton(icons.PencilLine, label+" (F2)").Label(label).Disabled(!canRename).OnClick(bindui.Action(func() {
					p.onRename(entry)
				}))
			}
		})
	})
}
