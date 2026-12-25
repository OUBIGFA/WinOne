package convenience

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/desktopmygo/widgets"
	"winone/internal/timedpower"
)

var powerActions = []string{"shutdown", "restart", "hibernate", "sleep", "lock", "logoff"}

// closing actions end the session's programs.
func closing(action string) bool {
	return action == "shutdown" || action == "restart" || action == "logoff"
}

// clock is hours, minutes and seconds, edited apart; they become seconds
// or a time of day only at the Host boundary, never while a digit is typed.
type clock [3]float64

func secondsClock(seconds int) clock {
	return clock{float64(seconds / 3600), float64(seconds / 60 % 60), float64(seconds % 60)}
}

func timeClock(value string) clock {
	var parts clock
	for i, part := range strings.SplitN(value, ":", 3) {
		n, _ := strconv.Atoi(part)
		parts[i] = float64(n)
	}
	return parts
}

// powerDraft is the form: the saved template with its times in parts.
type powerDraft struct {
	preferences timedpower.Preferences
	delay, at   clock
	reminder    float64
}

func toDraft(p timedpower.Preferences) powerDraft {
	p = p.Clone()
	return powerDraft{preferences: p, delay: secondsClock(p.DelaySeconds), at: timeClock(p.TimeOfDay), reminder: float64(p.ReminderSeconds)}
}

func (d powerDraft) toPreferences() timedpower.Preferences {
	p := d.preferences.Clone()
	p.DelaySeconds = int(d.delay[0])*3600 + int(d.delay[1])*60 + int(d.delay[2])
	p.TimeOfDay = fmt.Sprintf("%02d:%02d:%02d", int(d.at[0]), int(d.at[1]), int(d.at[2]))
	p.ReminderSeconds = int(d.reminder)
	return p
}

// remaining formats the time left before deadline as hh:mm:ss.
func remaining(deadline, now time.Time) string {
	return core.PowerRemaining(deadline, now)
}

// powerTab is timed power: the running task, from the Host's state, and
// the saved template that starts one. Live state never replaces an
// unfinished template.
//
// React source: features/timed-power.tsx.
type powerTab struct {
	env       *core.Env
	modules   *widgets.Modules
	draft     *powerDraft
	saved     *powerDraft
	status    *timedpower.Snapshot
	live      *core.TimedPower
	busy      bool
	err       string
	closed    bool
	confirm   *timedpower.Preferences
	confirmOn bool
}

func newPowerTab(env *core.Env) *powerTab {
	if env.Power == nil {
		env.Power = core.NewTimedPower(env)
	}
	t := &powerTab{env: env, modules: widgets.NewModules(env), live: env.Power}
	t.load()
	if !moduleDisabled(env, "timed-power") {
		t.live.Read()
	}
	return t
}

func (t *powerTab) load() {
	t.err = ""
	core.Go(t.env, func() (timedpower.Preferences, error) {
		var p timedpower.Preferences
		err := t.env.Host.CallCompletingInto("timed-power.settings.get", map[string]any{}, &p)
		return p, err
	}, func(p timedpower.Preferences, err error) {
		if t.closed {
			return
		}
		if err != nil {
			t.err = err.Error()
			return
		}
		draft, saved := toDraft(p), toDraft(p)
		t.draft, t.saved = &draft, &saved
	})
}

// run performs one operation at a time, then done applies its result on
// the UI thread; polls started before it are discarded, as their state is
// older.
func (t *powerTab) run(work func() error, done func()) {
	if t.busy {
		return
	}
	t.live.Invalidate()
	t.busy, t.err = true, ""
	core.Do(t.env, work, func(err error) {
		t.live.Invalidate()
		t.busy = false
		if err != nil {
			t.err = err.Error()
			return
		}
		done()
	})
}

// setStatus shows a state an operation returned.
func (t *powerTab) setStatus(s timedpower.Snapshot) { t.live.Update(s); t.status = t.live.Status }

// start runs a schedule: setting one is what turns timed power on. The
// form is kept as the next template and a turned-off module is turned on
// first, so there is no separate switch or Save.
func (t *powerTab) start(p timedpower.Preferences, confirmed bool) {
	var s timedpower.Snapshot
	revision, enable := t.moduleToEnable()
	changed := !reflect.DeepEqual(p, t.saved.toPreferences())
	var saved *timedpower.Preferences
	t.run(func() error {
		if enable {
			if err := t.enableModule(revision); err != nil {
				return err
			}
		}
		// The template is a convenience; failing to keep it never
		// blocks the task itself.
		if changed {
			var kept timedpower.Preferences
			if t.env.Host.CallCompletingInto("timed-power.settings.save", p, &kept) == nil {
				saved = &kept
			}
		}
		return t.env.Host.CallCompletingInto("timed-power.start", map[string]any{"preferences": p, "confirmed": confirmed}, &s)
	}, func() {
		t.setStatus(s)
		t.confirm, t.confirmOn = nil, false
		if saved != nil {
			kept := toDraft(*saved)
			t.saved = &kept
		}
		if enable {
			t.modules.Reload(nil)
		}
	})
}

// moduleToEnable reports whether timed power is turned off, with the
// module revision the change applies to.
func (t *powerTab) moduleToEnable() (uint64, bool) {
	if !moduleDisabled(t.env, "timed-power") || t.modules.Snapshot == nil {
		return 0, false
	}
	return t.modules.Snapshot.Revision, true
}

func (t *powerTab) enableModule(revision uint64) error {
	var job core.ModuleJob
	if err := t.env.Host.CallCompletingInto("modules.setEnabled", map[string]any{"id": "timed-power", "enabled": true, "revision": revision}, &job); err != nil {
		return err
	}
	job, err := core.FollowJob(t.env, "modules", job)
	if err != nil {
		return err
	}
	if job.State != "completed" {
		if job.Error != "" {
			return core.Errorf(job.Error)
		}
		return core.Errorf(i18n.T("module.failed"))
	}
	return nil
}

func (t *powerTab) Close() {
	t.closed = true
	t.env.Activity.Report("timed-power", false, false, nil)
	t.env.Activity.Report("module-availability:timed-power", false, false, nil)
}

func (t *powerTab) taskLabel(p timedpower.Preferences) string {
	tag := p.Mode
	switch {
	case p.DryRun:
		tag = "dryRunTag"
	case closing(p.Action) && p.Force:
		tag = "forceTag"
	case closing(p.Action):
		tag = "normalTag"
	}
	return i18n.T("timedPower."+p.Action) + " · " + i18n.T("timedPower."+tag)
}

func (t *powerTab) View(locked bool) {
	disabled := moduleDisabled(t.env, "timed-power")
	t.env.Activity.Report("timed-power", false, t.busy, nil)
	t.modules.Notices()
	// The sidebar and page share one read, including starts and cancellations.
	t.status = t.live.Status
	if disabled {
		t.status = nil
	}
	pageLocked := t.busy || t.confirm != nil
	ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Children(func() {
		if t.live.Err != "" {
			kit.InlineError(t.live.Err)
		}
		if t.err != "" {
			kit.Notice(kit.Failure, "", t.err, func() {

				if t.draft == nil {
					kit.Button(i18n.T("common.retry"), icons.RefreshCw, false).OnClick(bindui.Action(func() {
						t.load()
					}))
				}
			})
		}
		t.current()
		// A running task is the page's focus; the next one is set after it.
		if t.status != nil && t.status.Active {
			return
		}
		if t.draft == nil {
			if t.err == "" {
				kit.Status(i18n.T("timedPower.loading"))
			}
			return
		}
		valid := t.draft.toPreferences().Validate() == nil
		ui.Column().Style(style.Width(style.Fill), style.Gap(kit.GroupGap)).Disabled(pageLocked).Children(func() {
			t.schedule()
			t.power()
			t.reminder()
		})
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			if !valid {
				kit.InlineError(i18n.T("timedPower.invalid"))
			}
			ui.Row().Children(func() {

				kit.PrimaryButton(i18n.T("timedPower.start"), icons.Play, t.busy).Disabled(pageLocked || !valid).OnClick(bindui.Action(func() {
					p := t.draft.toPreferences()
					if p.DryRun {
						t.start(p, false)
					} else {
						t.confirm, t.confirmOn = &p, true
					}
				}))
			})
			kit.Help(i18n.T("timedPower.lifetime"))
		})
	})
	t.confirmation()
}

// current shows the running task from the Host's state: a large,
// centered countdown while one runs, a single status line for a task
// that ended. With nothing scheduled the form below is the page.
func (t *powerTab) current() {
	c := ui.Current()
	theme := c.Theme()
	s := t.status

	if s != nil && s.Active && s.Task != nil {
		now := t.live.Clock()
		kit.Panel(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Padding(24, 0)).Children(func() {
				// The caption names the number under it; other states say
				// why the task is past counting.
				caption := i18n.T("timedPower.remaining")
				if s.State != "running" {
					caption = i18n.T("timedPower." + s.State)
				}
				ui.Text(caption).Style(style.FontSize(kit.HelpSize()), style.TextColor(style.Palette.TextMuted))

				ui.Text(func() string { return remaining(s.Deadline, now()) }).Style(style.FontSize(theme.Rem(3.5)), style.FontWeight(500), style.Font(kit.MonoFont)).Label(i18n.T("timedPower.remaining"))
				ui.Text(t.taskLabel(*s.Task) + " · " + s.Deadline.Local().Format("2006/1/2 15:04:05")).Style(style.TextColor(style.Palette.TextMuted))
				kit.Button(i18n.T("timedPower.cancel"), icons.Square, t.busy).Disabled(t.busy || s.State == "executing").OnClick(bindui.Action(func() {
					var next timedpower.Snapshot
					t.run(func() error {
						return t.env.Host.CallCompletingInto("timed-power.cancel", map[string]any{}, &next)
					}, func() { t.setStatus(next) })
				}))
			})
		})
		if s.LastEvent == "missed" {
			kit.Help(i18n.T("timedPower.missed"))
		}
	} else {
		if s != nil && s.State != "" && s.State != "idle" {
			kit.Status(i18n.T("timedPower." + s.State))
		}
	}
	if s != nil && s.Error != "" {
		kit.Notice(kit.Failure, "", s.Error, nil)
	}
	if s != nil && s.NoticeError != "" {
		kit.Notice(kit.Failure, "", i18n.T("timedPower.noticeError", "message", s.NoticeError), nil)
	}
}

// clockFields edits hours, minutes and seconds side by side; after shows
// what fills them, as presets.
func clockFields(label string, value *clock, maxHours float64, after func()) {
	kit.Stack(label, "", func() {
		ui.Box().Style(style.Width(style.Fill), style.Columns(style.Tracks(style.Fr(1), style.Fr(1), style.Fr(1))), style.Gap(12)).Role(ui.RoleGroup).Label(label).Children(func() {
			for i, part := range []string{"hours", "minutes", "seconds"} {
				high := 59.0
				if i == 0 {
					high = maxHours
				}
				kit.UnitNumber(&value[i], 0, high, i18n.T("timedPower."+part+"Unit"), i18n.T("timedPower."+part)).Key(part)
			}
		})
		if after != nil {
			after()
		}
	})
}

func (t *powerTab) schedule() {
	d := t.draft
	kit.Group(icons.Timer, i18n.T("timedPower.schedule"), "", func() {
		kit.Row(i18n.T("timedPower.mode"), "", func() {
			kit.Segmented(&d.preferences.Mode, []kit.SelectOption{
				{Value: "countdown", Label: i18n.T("timedPower.countdown")},
				{Value: "time", Label: i18n.T("timedPower.time")},
				{Value: "weekly", Label: i18n.T("timedPower.weekly")},
			}, i18n.T("timedPower.mode"))
		})

		if d.preferences.Mode == "countdown" {
			clockFields(i18n.T("timedPower.delay"), &d.delay, 168, func() {
				// Presets are light and outlined, so they never compete
				// with the fields they fill.
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Role(ui.RoleGroup).Label(i18n.T("timedPower.presets")).Children(func() {
					for _, minutes := range []int{15, 30, 60, 90, 120, 150} {

						presetChip(i18n.T("timedPower.preset" + strconv.Itoa(minutes))).OnClick(bindui.Action(func() {
							d.delay = clock{float64(minutes / 60), float64(minutes % 60), 0}
						}))
					}
				})
			})
		} else {
			clockFields(i18n.T("timedPower.timeOfDay"), &d.at, 23, func() { kit.HelpHint(i18n.T("timedPower.timeHint")) })
		}

		if d.preferences.Mode == "weekly" {
			kit.Stack(i18n.T("timedPower.days"), "", func() {
				ui.Row().Style(style.Gap(20), style.Wrap(true)).Role(ui.RoleGroup).Label(i18n.T("timedPower.days")).Children(func() {
					for _, day := range []int{1, 2, 3, 4, 5, 6, 0} {
						on := slices.Contains(d.preferences.Weekdays, day)

						bindui.Checkbox(&on, i18n.T("timedPower.day"+strconv.Itoa(day))).Key(day).OnChange(bindui.Action(func() {
							days := slices.DeleteFunc(slices.Clone(d.preferences.Weekdays), func(v int) bool { return v == day })
							if on {
								days = append(days, day)
								slices.Sort(days)
							}
							d.preferences.Weekdays = days
						}))
					}
				})
			})
		}
	})
}

// presetChip is a light, rounded button that fills a value.
func presetChip(label string) ui.Element {
	p := kit.Colors()

	b := ui.ButtonBase().Style(style.Padding(4, 12), style.Radius(kit.PillRadius), style.BorderWidth(1), style.BorderColor(p.Hairline)).Label(label)
	b.Style(style.TextColor(style.Palette.TextMuted), style.Hover(style.Background(style.Palette.SurfaceHover), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.TextColor(style.Palette.Text))).Children(func() { ui.Text(label).Style(style.FontSize(kit.HelpSize()), style.SingleLine(true)) })
	return b
}

func (t *powerTab) power() {
	p := &t.draft.preferences
	kit.Group(icons.Power, i18n.T("timedPower.power"), "", func() {
		kit.Row(i18n.T("timedPower.action"), "", func() {
			options := make([]kit.SelectOption, len(powerActions))
			for i, action := range powerActions {
				options[i] = kit.SelectOption{Value: action, Label: i18n.T("timedPower." + action)}
			}
			_, trigger := kit.Select(&p.Action, options)
			trigger.Label(i18n.T("timedPower.action"))
		})
		if closing(p.Action) {
			hint := "timedPower.normalHint"
			if p.Force {
				hint = "timedPower.forceHint"
			}
			help := i18n.T(hint)
			if p.Force {
				help = kit.Visible(help)
			}
			kit.Toggle(&p.Force, i18n.T("timedPower.force"), help)
		}
	})
}

func (t *powerTab) reminder() {
	d := t.draft
	kit.Group(icons.BellRing, i18n.T("timedPower.reminderGroup"), "", func() {
		kit.Row(i18n.T("timedPower.reminder"), "", func() {
			kit.NumberField(&d.reminder, 0, 3600, 1, i18n.T("timedPower.secondsUnit"), i18n.T("timedPower.reminder"))
		})
		kit.Toggle(&d.preferences.DryRun, i18n.T("timedPower.dryRun"), i18n.T("timedPower.dryRunHint"))
	})
}

// confirmation asks before a task that acts on the computer starts.
func (t *powerTab) confirmation() {
	if t.confirm == nil {
		return
	}
	p := *t.confirm
	description := "timedPower.confirmNormal"
	if p.Force && closing(p.Action) {
		description = "timedPower.confirmForce"
	}
	when := p.TimeOfDay
	if p.Mode == "countdown" {
		when = remaining(time.Now().Add(time.Duration(p.DelaySeconds)*time.Second), time.Now())
	}
	err := ""
	if t.confirmOn {
		err = t.err
	}
	if kit.Dialog(&t.confirmOn, kit.DialogOptions{
		Title: i18n.T("timedPower.confirmTitle"), Message: i18n.T(description), Error: err,
		Confirm: i18n.T("timedPower.confirm"), Cancel: i18n.T("timedPower.back"), Danger: p.Force && closing(p.Action),
		Busy: t.busy,
		Body: func() { kit.Strong(t.taskLabel(p) + " · " + when) },
	}) {
		t.start(p, true)
	}
	if !t.confirmOn && !t.busy {
		t.confirm = nil
	}
}
