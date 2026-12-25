package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/ui"
)

// EditKey identifies a settings edit without retaining another copy of secrets.
// Callers supply the same JSON-compatible documents used by their save request.
func EditKey(values ...any) string {
	data, err := json.Marshal(values)
	if err != nil {
		panic(fmt.Errorf("settings edit: %w", err))
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type saveTransaction struct {
	observed, submitted, failedKey string
	due                            time.Time
	running                        bool
}

// Tick persists snapshots after input has settled. The form reports its
// actual outcome; a dirty returned document is never mistaken for a failed
// request merely because no frame saw the intervening edit. All settings
// transactions share this scheduler, including navigation and explicit retry.
func (r *Persistence) Tick(flush bool) {
	c := ui.Current()
	r.waiting, r.failed, r.changed = false, false, false
	if r.states == nil {
		r.states = map[string]*saveTransaction{}
	}
	// Resolve every outcome before starting another write. This keeps forms
	// sharing the same Host document serialized even when both were edited.
	inFlight := false
	current := make([]SaveState, len(r.forms))
	for i, save := range r.forms {
		if save.State == nil {
			continue
		}
		a := r.states[save.ID]
		if a == nil {
			a = &saveTransaction{}
			r.states[save.ID] = a
		}
		state := save.State()
		current[i] = state
		if state.Key != a.observed {
			r.changed = r.changed || a.observed != "" && state.Dirty
			a.observed = state.Key
			a.due = c.Now().Add(300 * time.Millisecond)

			bindui.After(0)
		}
		if state.Saving {
			a.running, inFlight = true, true
			continue
		}
		if a.running {
			a.running = false
			if state.Error != "" && state.Key == a.submitted {
				a.failedKey = state.Key
			} else {
				a.failedKey = ""
				a.due = c.Now()
			}
		}
		if !state.Dirty {
			a.failedKey = ""
		}
		if r.retry {
			a.failedKey = ""
			a.due = time.Time{}
		}
	}
	r.retry = false
	for i, save := range r.forms {
		if save.State == nil {
			continue
		}
		state, a := current[i], r.states[save.ID]
		if state.Saving {
			r.waiting = true
			continue
		}
		if !state.Dirty {
			continue
		}
		if a.failedKey != "" && a.failedKey == state.Key {
			r.failed = true
			continue
		}
		if state.Blocked || save.Run == nil {
			continue
		}
		r.waiting = true
		if inFlight {
			continue
		}
		if delay := a.due.Sub(c.Now()); !flush && !save.Immediate && delay > 0 {

			bindui.After(delay)
			continue
		}
		a.running, inFlight = true, true
		a.submitted = state.Key
		save.Run()

		bindui.After(0)
	}
}

// Saving covers both the short input delay and the outstanding transaction.
func (r *Persistence) Saving() bool  { return r.waiting }
func (r *Persistence) Failed() bool  { return r.failed }
func (r *Persistence) Changed() bool { return r.changed }

// Retry reuses the current draft and validation on the next frame.
func (r *Persistence) Retry() { r.retry = true }

// Reset forgets a departed page; the next page starts with its own transaction.
func (r *Persistence) Reset() { *r = Persistence{} }
