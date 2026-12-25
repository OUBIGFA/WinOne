package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
)

// value is a JSON value that keeps its objects' members in the order the
// archive wrote them, as the React review listed them.
type value struct {
	kind    valueKind
	members []member
	items   []value
	// scalar is a string, json.Number, bool or nil.
	scalar any
}

type member struct {
	key   string
	value value
}

type valueKind int

const (
	scalarValue valueKind = iota
	objectValue
	arrayValue
)

func parseValue(raw json.RawMessage) (value, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return value{}, errors.New("empty")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return decodeValue(decoder)
}

func decodeValue(decoder *json.Decoder) (value, error) {
	token, err := decoder.Token()
	if err != nil {
		return value{}, err
	}
	switch delim := token.(type) {
	case json.Delim:
		if delim == '{' {
			v := value{kind: objectValue}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return value{}, err
				}
				item, err := decodeValue(decoder)
				if err != nil {
					return value{}, err
				}
				v.members = append(v.members, member{key.(string), item})
			}
			_, err := decoder.Token()
			return v, err
		}
		v := value{kind: arrayValue}
		for decoder.More() {
			item, err := decodeValue(decoder)
			if err != nil {
				return value{}, err
			}
			v.items = append(v.items, item)
		}
		_, err := decoder.Token()
		return v, err
	}
	return value{kind: scalarValue, scalar: token}, nil
}

// field returns an object's member.
func (v value) field(key string) (value, bool) {
	for _, m := range v.members {
		if m.key == key {
			return m.value, true
		}
	}
	return value{}, false
}

// text is the scalar as the React review printed it: String(value ?? "").
func (v value) text() string {
	switch s := v.scalar.(type) {
	case string:
		return s
	case json.Number:
		return s.String()
	case bool:
		if s {
			return "true"
		}
		return "false"
	}
	return ""
}

// reviewSettings shows a module's settings from an archive: each field
// under its localized name (or its key), booleans as on/off, lists,
// nested settings, local path references resolved to the chosen location,
// and action scripts as written, never interpreted. Identifiers and
// revisions are left out. nested lays the fields out one under another.
func reviewSettings(values value, paths []profilePath, nested bool) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		for i, m := range values.members {
			if slices.Contains([]string{"id", "version", "revision", "schemaVersion"}, m.key) {
				continue
			}
			name := m.key
			if key := "profileFields." + m.key; i18n.Has(key) {
				name = i18n.T(key)
			}
			entry := ui.Row().Key(i).Style(style.Width(style.Fill), style.GapX(16), style.GapY(4), style.Wrap(true), style.Align(style.Start))
			if nested {
				entry = ui.Column().Key(i).Style(style.Width(style.Fill), style.Gap(4))
			}
			entry.Children(func() {
				label := kit.Help(name)
				if !nested {

					label.Style(style.Basis(130)).Style(style.Grow(1)).Style(style.Shrink(1), style.MinWidth(0))
				}
				body := ui.Column().Style(style.MinWidth(0), style.Gap(4))
				if !nested {

					body.Style(style.Basis(260)).Style(style.Grow(2), style.Shrink(1))
				}
				body.Children(func() { showField(m.key, m.value, paths) })
			})
		}
	})
}

func showField(key string, v value, paths []profilePath) {
	c := ui.Current()
	t := c.Theme()
	plain := func(s string) { kit.Body(s).Selectable() }

	switch {
	case key == "openEditor" && v.kind == scalarValue && isBool(v):
		if v.scalar.(bool) {
			plain(i18n.T("capture.editFirst"))
		} else {
			plain(i18n.T("capture.quickSave"))
		}
	case key == "fileNameTemplate" && v.kind == scalarValue && v.scalar == "":
		plain(i18n.T("profiles.defaultFilename"))
	case key == "toolbarTools":
		switch {
		case v.kind == scalarValue && v.scalar == nil:
			plain(i18n.T("capture.defaultToolbar"))
		case v.kind == arrayValue && len(v.items) > 0:
			names := make([]string, len(v.items))
			for i, tool := range v.items {
				names[i] = i18n.T("capture." + tool.text())
			}
			plain(strings.Join(names, "、"))
		default:
			plain(i18n.T("profiles.none"))
		}
	case slices.Contains([]string{"outputDirectoryRef", "programRef", "pathRef", "processPathRef"}, key):
		location := ""
		if id, ok := v.scalar.(string); ok {
			for _, path := range paths {
				if path.ID == id {
					location = path.Value
				}
			}
		}
		if location == "" {
			location = i18n.T("profiles.pendingLocation")
		}
		kit.Mono(location).Selectable()
	case key == "code":
		// An action script is shown as text, never run or rendered.
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(240), style.Padding(8, 12), style.Radius(t.Radius), style.Background(style.Palette.Surface)).Children(func() {
			kit.Mono(v.text()).Selectable()
		})
	case v.kind == scalarValue && isBool(v):
		if v.scalar.(bool) {
			plain(i18n.T("profiles.on"))
		} else {
			plain(i18n.T("profiles.off"))
		}
	case v.kind == arrayValue:
		if len(v.items) == 0 {
			plain(i18n.T("profiles.none"))
			return
		}
		for i, item := range v.items {
			ui.Row().Key(i).Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Start)).Children(func() {
				kit.Help("•").Style(style.NoShrink(true))
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() { showField("", item, paths) })
			})
		}
	case v.kind == objectValue:
		reviewSettings(v, paths, true)
	default:
		text := v.text()
		if text == "" {
			text = i18n.T("profiles.unset")
		}
		plain(text)
	}
}

func isBool(v value) bool {
	_, ok := v.scalar.(bool)
	return ok
}
