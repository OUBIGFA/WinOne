// Package bindui connects the settings and result document models to MyGo signals.
package bindui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

// Each window owns its document revision. Only an edit, a completed host
// request or a window preference change invalidates the document. MyGo
// handles paint, hover, caret animation and scrolling independently.
var documents = map[*ui.Context]*document{}

func View(build func()) func() {
	return func() {
		c := ui.Current()
		revision := ui.NewSignal(uint64(0))
		doc := &document{revision: revision, fields: make(map[any]any)}
		documents[c] = doc
		ui.OnCleanup(func() { delete(documents, c) })
		type change struct {
			Revision    uint64
			Size        ui.Size
			Preferences ui.Preferences
			Dark        bool
		}
		ui.DynamicOn(func() change { return change{revision.Get(), c.Size().Get(), c.Preferences(), c.Theme().Dark} }, func(change) {
			doc.index = make(map[string]int)
			doc.restore = doc.focus
			doc.focus = nil
			build()
		})
	}
}

func Refresh() {
	if r := documents[ui.Current()]; r != nil {
		r.revision.Set(r.revision.Peek() + 1)
	}
}

func Action(fn func()) func() {
	if fn == nil {
		return nil
	}
	return func() { fn(); Refresh() }
}

// Value connects a native control to an editable Go field. Updating the
// document also replaces the binding when its owner loads another record.
func Value[T comparable](field *T) *ui.Signal[T] {
	v := ui.NewSignal(*field)
	ui.Watch(v.Get, func(next, prev T) {
		if *field != next {
			*field = next
			Refresh()
		}
	})
	return v
}

type caret struct {
	field      *string
	start, end int
}

// Restore a draft's selection when a model update replaces its input.
// Each field owns its identity, so a different record never inherits focus.
func Track(field *string, el ui.Element, selection func() (int, int), set func(int, int)) {
	doc := documents[ui.Current()]
	if doc == nil {
		return
	}
	remember := func() {
		if el.Focused() {
			a, b := selection()
			doc.focus = &caret{field, a, b}
		} else if doc.focus != nil && doc.focus.field == field {
			doc.focus = nil
		}
	}
	// Another key or a Host reply can arrive before the next layout.
	// Keep the replacement editor ready for input in the same update.
	el.OnFocus(func(bool) { remember() })
	if saved := doc.restore; saved != nil && saved.field == field {
		el.Focus()
		set(saved.start, saved.end)
		remember()
	}
	ui.AfterFrame(remember)
	el.OnChange(remember)
}

func Input(field *string) *ui.TextInputElement {
	v := ui.NewSignal(*field)
	in := ui.TextInput(v)
	Track(field, in.Element, in.TextSelection, func(a, b int) { in.SetTextSelection(a, b) })
	return in.OnChange(func() { *field = v.Peek(); Refresh() })
}
func Area(field *string) *ui.TextAreaElement {
	v := ui.NewSignal(*field)
	in := ui.TextArea(v)
	Track(field, in.Element, in.TextSelection, func(a, b int) { in.SetTextSelection(a, b) })
	return in.OnChange(func() { *field = v.Peek(); Refresh() })
}
func Switch(field *bool) ui.Element {
	v := ui.NewSignal(*field)
	return ui.SwitchBase(v).OnChange(func() { *field = v.Peek(); Refresh() })
}
func Checkbox(field *bool, label string) ui.Element {
	v := ui.NewSignal(*field)
	return ui.Checkbox(v, label).OnChange(func() { *field = v.Peek(); Refresh() })
}
func Size() (float32, float32) {
	size := ui.Current().Size().Get()
	return size.Width, size.Height
}
func After(d time.Duration) {
	ui.OnCleanup(ui.Current().After(max(time.Millisecond, d), Refresh))
}

// Transient form state belongs to the open window, including fields without
// a persisted value (a partially typed number or a dismissed notice).
type document struct {
	revision       *ui.Signal[uint64]
	fields         map[any]any
	index          map[string]int
	focus, restore *caret
}
type slot struct {
	name  string
	index int
}

func Field[T any](key any, init func() T) *T {
	doc := documents[ui.Current()]
	if doc == nil {
		v := init()
		return &v
	}
	if v, ok := doc.fields[key].(*T); ok {
		return v
	}
	v := init()
	doc.fields[key] = &v
	return &v
}

func Draft[T any](name string, init func() T) *T {
	doc := documents[ui.Current()]
	if doc == nil {
		v := init()
		return &v
	}
	doc.index[name]++
	return Field(slot{name, doc.index[name]}, init)
}

// Choice keeps the selected value until the document consumes the change.
// Some controls edit a local value that is mapped back into the document.
func Choice[T comparable](name string, field *T) (*ui.Signal[T], bool) {
	pending := Draft(name, func() *T { return nil })
	changed := *pending != nil
	if changed {
		*field = **pending
		*pending = nil
		// The consumer may map or reject this choice after its row was built.
		Refresh()
	}
	sig := ui.NewSignal(*field)
	ui.Watch(sig.Get, func(next, prev T) {
		if *field != next {
			*field = next
			*pending = &next
			Refresh()
		}
	})
	return sig, changed
}

func Drag(el ui.Element, move func(dx, dy float32)) {
	var last ui.Point
	el.OnPointer(func(e ui.PointerEvent) {
		if e.Button != 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			last = e.Window
		case ui.PointerMove:
			move(e.Window.X-last.X, e.Window.Y-last.Y)
			last = e.Window
		case ui.PointerRelease:
			Refresh()
		}
	})
}

func Notify(c *ui.Context) {
	if doc := documents[c]; doc != nil {
		doc.revision.Set(doc.revision.Peek() + 1)
	}
}

func CheckBase(field *bool) ui.Element {
	sig := ui.NewSignal(*field)
	return ui.CheckboxBase(sig).OnChange(func() { *field = sig.Peek(); Refresh() })
}

func Mixed(field *bool, partial bool, label string) ui.Element {
	state := ui.CheckOff
	if partial {
		state = ui.CheckMixed
	} else if *field {
		state = ui.CheckOn
	}
	sig := ui.NewSignal(state)
	return ui.CheckboxState(sig, label).OnChange(func() { *field = sig.Peek() == ui.CheckOn; Refresh() })
}

func Files(target ui.Element, disabled bool, done func([]string)) {
	over := ui.NewSignal(false)
	target.OnFileDragOver(over.Set).Style(style.When(func() bool { return !disabled && over.Get() }, style.Background(style.Palette.SurfaceHover)))
	target.OnFileDrop(func(files []string) {
		if len(files) > 0 && !disabled {
			done(append([]string(nil), files...))
			Refresh()
		}
	})
}
