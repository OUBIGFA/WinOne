//go:build windows

package worker

import (
	"sort"

	"winone/modules/wintray/internal/orchestrator"
)

// Keep startup failures by program so a successful manual retry removes only
// that program's warning, without hiding another failed automatic launch.
func (r *Runtime) recordStartupResult(language, id string, result orchestrator.Result) {
	r.jobsMu.Lock()
	defer r.jobsMu.Unlock()
	if r.startupFailures == nil {
		r.startupFailures = make(map[string]orchestrator.Result)
	}
	if result.Managed {
		delete(r.startupFailures, id)
	} else {
		r.startupFailures[id] = result
	}
	r.refreshStartupError(language)
}

func (r *Runtime) clearStartupFailure(language, id string) {
	r.jobsMu.Lock()
	defer r.jobsMu.Unlock()
	delete(r.startupFailures, id)
	r.refreshStartupError(language)
}

// Caller holds jobsMu; sorting keeps the displayed summary stable on refresh.
func (r *Runtime) refreshStartupError(language string) {
	ids := make([]string, 0, len(r.startupFailures))
	for id := range r.startupFailures {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	results := make([]orchestrator.Result, 0, len(ids))
	for _, id := range ids {
		results = append(results, r.startupFailures[id])
	}
	r.startupError = ""
	if err := startupResultError(language, results); err != nil {
		r.startupError = err.Error()
	}
}
