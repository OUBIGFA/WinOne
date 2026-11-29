package core

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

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

type autoSave struct {
	key, attempted           string
	due                      time.Time
	running, waiting, failed bool
	edited                   bool
}

// AutoSave coalesces typing for 300 ms, then uses the page's existing validation
// and transaction. Navigation flushes the delay. A failed edit is attempted
// once; changing its value or explicitly retrying permits another attempt.
func (r *Rail) AutoSave(c *ui.Context, flush bool) {
	a, save := &r.auto, r.Save
	a.waiting, a.failed = false, false
	if !r.active || save.Key == nil {
		*a = autoSave{}
		return
	}
	key := save.Key()
	if a.running {
		if save.Busy {
			a.edited = a.edited || key != a.key
			a.waiting = true
			return
		}
		// A composite transaction can succeed partly. Remember its returned
		// draft so a failure cannot turn into an endless automatic retry.
		a.running = false
		a.key, a.attempted = key, key
		if a.edited {
			a.attempted, a.due = "", c.Now()
		}
		a.edited = false
	}
	if key != a.key {
		a.key, a.attempted = key, ""
		a.due = c.Now().Add(300 * time.Millisecond)
		c.After(0) // refresh validation/activity computed before this input
	}
	if save.Disabled || save.Busy || save.Run == nil {
		return
	}
	if a.attempted == key {
		a.failed = true
		return
	}
	a.waiting = true
	if delay := a.due.Sub(c.Now()); !flush && delay > 0 {
		c.After(delay)
		return
	}
	a.attempted, a.running = key, true
	save.Run()
	c.After(0)
}

// Saving covers both the short input delay and the outstanding transaction.
func (r *Rail) Saving() bool { return r.auto.waiting }
func (r *Rail) Failed() bool { return r.auto.failed }

// Retry reuses the current draft and validation on the next frame.
func (r *Rail) Retry() { r.auto.attempted, r.auto.due = "", time.Time{} }

// Reset forgets a departed page; the next page starts with its own transaction.
func (r *Rail) Reset() { *r = Rail{} }
