//go:build windows

package worker

import (
	"sort"

	"winone/modules/wintray/internal/config"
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
	r.startupFailureSeq++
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
	r.startupFailureSeq++
	delete(r.startupFailures, id)
	r.refreshStartupError(language)
}

// reconcileStartupFailures drops startup warnings that no longer apply to the
// committed settings (removed programs, disabled startup triggers, disabled
// post-launch window dismissal, or window-wait warnings for programs already
// running quietly without a visible window), while retaining unresolved launch
// errors such as missing executable paths.
func (r *Runtime) reconcileStartupFailures(settings config.Settings) {
	r.jobsMu.Lock()
	if len(r.startupFailures) == 0 {
		r.jobsMu.Unlock()
		return
	}
	snapshot := make(map[string]orchestrator.Result, len(r.startupFailures))
	recordedSeq := make(map[string]uint64, len(r.startupFailures))
	seq := r.startupFailureSeq
	for id, result := range r.startupFailures {
		snapshot[id] = result
		recordedSeq[id] = seq
	}
	r.jobsMu.Unlock()

	byID := make(map[string]config.ManagedAppEntry, len(settings.ManagedApps))
	for _, app := range settings.ManagedApps {
		byID[app.ID] = app
	}

	drop := make(map[string]bool)
	renamed := make(map[string]string)
	for id, failure := range snapshot {
		entry, exists := byID[id]
		if !exists || (!entry.RunOnStartup && !config.StartupFrequencyEnabled(entry)) {
			drop[id] = true
			continue
		}
		if failure.Code == orchestrator.ResultNoWindowManaged {
			managesWindow := !entry.LaunchViaLogonTask && !entry.LaunchHiddenInBackground && entry.TrayBehavior.AutoMinimizeAndHideOnLaunch
			if !managesWindow || (r.orchestrator != nil && r.orchestrator.IsRunningWithoutVisibleProgramWindow(entry)) {
				drop[id] = true
				continue
			}
		}
		if entry.Name != "" && entry.Name != failure.AppName {
			renamed[id] = entry.Name
		}
	}

	r.jobsMu.Lock()
	defer r.jobsMu.Unlock()
	if r.startupFailureSeq != seq {
		// A concurrent launch/retry updated startupFailures; recheck non-IO rules only.
		for id, failure := range r.startupFailures {
			entry, exists := byID[id]
			if !exists || (!entry.RunOnStartup && !config.StartupFrequencyEnabled(entry)) {
				delete(r.startupFailures, id)
				continue
			}
			if failure.Code == orchestrator.ResultNoWindowManaged && (entry.LaunchViaLogonTask || entry.LaunchHiddenInBackground || !entry.TrayBehavior.AutoMinimizeAndHideOnLaunch) {
				delete(r.startupFailures, id)
			}
		}
		r.refreshStartupError(settings.Language)
		return
	}
	_ = recordedSeq
	for id := range drop {
		delete(r.startupFailures, id)
	}
	for id, name := range renamed {
		if current, ok := r.startupFailures[id]; ok {
			current.AppName = name
			r.startupFailures[id] = current
		}
	}
	r.refreshStartupError(settings.Language)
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
