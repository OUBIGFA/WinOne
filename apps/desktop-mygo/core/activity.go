package core

// Activity collects what the current page is doing, by source: a draft
// with unsaved changes (dirty) or an operation still running (busy). The
// shell reads it before leaving the page, switching a tab or closing the
// window, as the React window's usePageNavigation did.
//
// Pages report on every build, from their page-level state, so a tab that
// is not shown still counts: its draft lives in the page, not the view.
type Activity struct {
	sections map[string]section
}

type section struct {
	dirty, busy bool
	saving      bool
	discard     func()
}

// SetSaving distinguishes routine background persistence from operations that
// need a visible wait decision, such as permission prompts or imports.
func (a *Activity) SetSaving(source string, saving bool) {
	if s, ok := a.sections[source]; ok {
		s.saving = saving
		a.sections[source] = s
	}
}

func (a *Activity) Saving() bool {
	for _, s := range a.sections {
		if s.saving {
			return true
		}
	}
	return false
}

// Report records the activity of source. discard reverts its draft in
// place; it is called when the user chooses to abandon changes while the
// page stays, as on a tab switch.
func (a *Activity) Report(source string, dirty, busy bool, discard func()) {
	if a.sections == nil {
		a.sections = map[string]section{}
	}
	if !dirty && !busy {
		delete(a.sections, source)
		return
	}
	a.sections[source] = section{dirty: dirty, busy: busy, discard: discard}
}

// Reset forgets every source, as the shell shows another page.
func (a *Activity) Reset() { clear(a.sections) }

// State returns whether any source is dirty or busy.
func (a *Activity) State() (dirty, busy bool) {
	for _, s := range a.sections {
		dirty = dirty || s.dirty
		busy = busy || s.busy
	}
	return dirty, busy
}

// Discard reverts every dirty source that can revert in place.
func (a *Activity) Discard() {
	for _, s := range a.sections {
		if s.dirty && s.discard != nil {
			s.discard()
		}
	}
}

// Persistence owns the page's independently saved forms. Save/Undo describe the last
// bound form for explicit actions; automatic persistence visits every binding.
type Persistence struct {
	Save, Undo                      Action
	active                          bool
	forms                           []Action
	states                          map[string]*saveTransaction
	waiting, failed, retry, changed bool
}

// Action describes a settings transaction or explicit discard.
type Action struct {
	// Label names the action; for Save it is the transaction's own name,
	// as "保存翻译设置".
	Label    string
	Disabled bool
	Busy     bool
	Run      func()
	// ID is stable across renders and distinct for independently saved forms.
	ID string
	// State reads live values after input, rather than reusing button flags
	// captured before the controls handled that input.
	State func() SaveState
	// Immediate is for completed choices such as theme/language toggles.
	Immediate bool
}

// SaveState separates unsaved input, an in-progress write, an unfinished
// control and an actual write failure. Incomplete connection text is data;
// readiness for a network operation is not a persistence requirement.
type SaveState struct {
	Key                    string
	Dirty, Saving, Blocked bool
	Error                  string
}

// Bind registers a form's live persistence state and explicit discard action.
func (r *Persistence) Bind(save, undo Action) {
	if save.State != nil {
		state := save.State()
		save.Disabled, save.Busy = !state.Dirty || state.Saving || state.Blocked, state.Saving
	}
	r.Save, r.Undo, r.active = save, undo, true
	for i, form := range r.forms {
		if form.ID == save.ID {
			r.forms[i] = save
			return
		}
	}
	r.forms = append(r.forms, save)
}

// Replace combines forms that share one request or completion boundary.
func (r *Persistence) Replace(ids ...string) {
	for _, id := range ids {
		for i, form := range r.forms {
			if form.ID == id {
				r.forms = append(r.forms[:i], r.forms[i+1:]...)
				break
			}
		}
	}
}

// Active reports whether the page set an action this frame.
func (r *Persistence) Active() bool { return r.active }

// BeginFrame clears bindings, retaining transaction outcomes across renders.
func (r *Persistence) BeginFrame() {
	r.Save, r.Undo, r.active = Action{}, Action{}, false
	r.forms = r.forms[:0]
}
