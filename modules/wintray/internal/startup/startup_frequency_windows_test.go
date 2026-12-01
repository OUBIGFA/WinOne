//go:build windows

package startup

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"winone/modules/wintray/internal/config"
)

func frequencySettings(t *testing.T, path string) config.Settings {
	t.Helper()
	settings := taskSettings(path)
	settings.ManagedApps[0].LaunchViaLogonTask = false
	if err := json.Unmarshal([]byte(`{"enabled":true,"frequencyEnabled":true,"frequencyDays":1,"frequencyRuns":1}`), &settings.ManagedApps[0].Schedule); err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestFrequencyManagedLaunchSurvivesRemovedOriginalStartup(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "background"}[hidden], func(t *testing.T) {
			fake := newFakeSchtasks()
			tasks := testAppTasks(t, fake)
			source, run, _ := withRunSource(t, tasks)
			const exe = `C:\Apps\daily.exe`
			if err := run.SetStringValue("Daily", `"C:\Apps\daily.exe" --native`); err != nil {
				t.Fatal(err)
			}
			settings := frequencySettings(t, exe)
			entry := &settings.ManagedApps[0]
			entry.Args = `--profile "daily work"`
			entry.WorkingDirectory = `C:\Daily data`
			entry.LaunchHiddenInBackground = hidden
			entry.Schedule.StartDelayMinutes = 15
			if err := tasks.Sync(settings, false); err != nil {
				t.Fatal(err)
			}
			if err := run.DeleteValue("Daily"); err != nil {
				t.Fatal(err)
			}
			// Reproduce the first reconciliation after a restart, when only
			// the persisted takeover record remembers the removed Run value.
			fresh := testAppTasks(t, fake)
			fresh.statePath, fresh.findEntries = tasks.statePath, tasks.findEntries
			if err := fresh.Sync(settings, false); err != nil {
				t.Fatalf("removed original blocked configured managed startup: %v", err)
			}
			var task taskDefinition
			name := tasks.namePrefix + "1"
			if err := decodeTaskXML([]byte(fake.tasks[name]), &task); err != nil {
				t.Fatal(err)
			}
			if len(task.Triggers) != 0 || len(task.Actions.Exec) != 1 {
				t.Fatalf("configured startup bypasses frequency admission: %+v", task)
			}
			action := task.Actions.Exec[0]
			args, err := windows.DecomposeCommandLine(action.Arguments)
			if hidden {
				if len(args) == 0 || args[0] != AppTaskHelperHidden {
					t.Fatalf("background mode lost: %q", args)
				}
				args = args[1:]
			}
			if err != nil || action.Command != tasks.selfExe || action.WorkingDirectory != `C:\Daily data` ||
				len(args) != 3 || args[0] != AppTaskHelperConfigured || args[1] != `--profile "daily work"` || args[2] != exe {
				t.Fatalf("configured launch settings lost: action=%+v args=%q err=%v", action, args, err)
			}
			if value, err := readApproval(source.root, source.approvalPath, "Daily"); err != nil || value.Exists {
				t.Fatalf("obsolete approval was not restored: %+v %v", value, err)
			}
			if got, err := fresh.frequencyTaskName(*entry); err != nil || got != name {
				t.Fatalf("configured frequency launch is not ready: %q %v", got, err)
			}
			fake.reset()
			if err := fresh.Sync(settings, false); err != nil || len(fake.callNames("/Create")) != 0 {
				t.Fatalf("repeated reconciliation rewrote the task: %v", err)
			}
			if err := fresh.Sync(config.Settings{}, false); err != nil || len(fake.tasks) != 0 {
				t.Fatalf("disabling management left a task: %v", err)
			}
		})
	}
}

func TestFrequencyRemovedSourceWaitsForOldTaskRemoval(t *testing.T) {
	fake := newFakeSchtasks()
	tasks := testAppTasks(t, fake)
	source, run, _ := withRunSource(t, tasks)
	if err := run.SetStringValue("Daily", `"C:\Apps\daily.exe" --native`); err != nil {
		t.Fatal(err)
	}
	settings := frequencySettings(t, `C:\Apps\daily.exe`)
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	if err := run.DeleteValue("Daily"); err != nil {
		t.Fatal(err)
	}
	fake.reset()
	fake.deleteErr = errors.New("cannot remove old task")
	if err := tasks.Sync(settings, false); !errors.Is(err, fake.deleteErr) {
		t.Fatalf("old task removal failure was lost: %v", err)
	}
	if enabled, err := runEntryApproved(source.root, source.approvalPath, "Daily"); err != nil || enabled || len(fake.callNames("/Create")) != 0 {
		t.Fatalf("failed cleanup registered a replacement or released suppression: %t %v", enabled, err)
	}
	fake.deleteErr = nil
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatalf("retry did not recover configured startup: %v", err)
	}
}

func TestFrequencyRejectsScriptStartupThatCannotBeTakenOver(t *testing.T) {
	fake := newFakeSchtasks()
	tasks := testAppTasks(t, fake)
	tasks.findEntries = func(string) ([]startupEntry, error) {
		return []startupEntry{{enabled: true, label: "external script startup"}}, nil
	}
	if err := tasks.Sync(frequencySettings(t, `C:\Scripts\daily.ps1`), false); err == nil {
		t.Fatal("script's external startup silently bypasses its quota")
	}
}

func TestFrequencyNativeTaskRejectsExternalEditsWithoutOverwriting(t *testing.T) {
	fake := newFakeSchtasks()
	tasks := testAppTasks(t, fake)
	settings := frequencySettings(t, `C:\Apps\daily.exe`)
	original := strings.ReplaceAll(nativeTaskFixture("Daily", settings.ManagedApps[0].ExePath, "--original", tasks.userSID), "HighestAvailable", "LeastPrivilege")
	fake.tasks["Daily"] = original
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	edited := strings.ReplaceAll(fake.tasks["Daily"], "--original", "--user-change")
	fake.tasks["Daily"] = edited
	if err := tasks.Sync(config.Settings{}, false); err == nil {
		t.Fatal("external edit was overwritten")
	}
	if fake.tasks["Daily"] != edited {
		t.Fatal("external task changes were lost")
	}
	state, err := loadMigrationState(tasks.statePath)
	if err != nil || state.Apps[tasks.namePrefix+"1"].NativeTask == nil {
		t.Fatal("failed restore lost its backup")
	}
}

func TestFrequencyNativeTaskKeepsNonLogonTriggersAndUnknownSettings(t *testing.T) {
	const original = `<Task xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task"><Triggers><LogonTrigger><Enabled>true</Enabled></LogonTrigger><CalendarTrigger><ScheduleByDay><DaysInterval>7</DaysInterval></ScheduleByDay></CalendarTrigger></Triggers><Settings><RestartOnFailure><Interval>PT5M</Interval><Count>3</Count></RestartOnFailure></Settings><Actions><Exec><Command>C:\App.exe</Command><Arguments> --literal &amp; spaced </Arguments></Exec></Actions></Task>`
	got, err := removeLogonTriggers(original)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(original, "<LogonTrigger><Enabled>true</Enabled></LogonTrigger>", "", 1)
	if got != want {
		t.Fatalf("task content changed beyond logon trigger: %s", got)
	}
}

func TestFrequencyTakesOverRunAndRestoresWhenDisabled(t *testing.T) {
	fake := newFakeSchtasks()
	tasks := testAppTasks(t, fake)
	source, run, _ := withRunSource(t, tasks)
	const path = `C:\Apps\daily.exe`
	if err := run.SetStringValue("Daily", `"C:\Apps\daily.exe" --original`); err != nil {
		t.Fatal(err)
	}
	settings := frequencySettings(t, path)
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	if enabled, err := runEntryApproved(source.root, source.approvalPath, "Daily"); err != nil || enabled {
		t.Fatalf("original startup bypasses limit: enabled=%t err=%v", enabled, err)
	}
	if len(fake.tasks) != 1 {
		t.Fatalf("want one demand task, got %d", len(fake.tasks))
	}
	for _, definition := range fake.tasks {
		var task taskDefinition
		if err := decodeTaskXML([]byte(definition), &task); err != nil {
			t.Fatal(err)
		}
		if task.logonFor(tasks.userSID) {
			t.Fatal("replacement must wait for WinTray's frequency decision")
		}
	}
	settings.ManagedApps[0].Schedule.Enabled = false
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	if enabled, err := runEntryApproved(source.root, source.approvalPath, "Daily"); err != nil || !enabled || len(fake.tasks) != 0 {
		t.Fatalf("original not restored: %t %v", enabled, err)
	}
}

func TestFrequencyRetainsScheduleWhenStartupIsUnchecked(t *testing.T) {
	fake := newFakeSchtasks()
	tasks := testAppTasks(t, fake)
	source, run, _ := withRunSource(t, tasks)
	if err := run.SetStringValue("Daily", `"C:\Apps\daily.exe" --original`); err != nil {
		t.Fatal(err)
	}
	settings := frequencySettings(t, `C:\Apps\daily.exe`)
	settings.ManagedApps[0].Schedule.AutoExitMinutes = 5
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	settings.ManagedApps[0].RunOnStartup = false
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	enabled, err := runEntryApproved(source.root, source.approvalPath, "Daily")
	if err != nil || enabled || len(fake.tasks) != 1 || config.ScheduledRunLimit(settings.ManagedApps[0]) != 5 {
		t.Fatalf("ordinary startup off bypassed the custom schedule: %t %v", enabled, err)
	}
	settings.ManagedApps[0].Schedule.Enabled = false
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	if enabled, err := runEntryApproved(source.root, source.approvalPath, "Daily"); err != nil || !enabled || len(fake.tasks) != 0 {
		t.Fatalf("disabling both choices did not restore native startup: %t %v", enabled, err)
	}
}

func TestFrequencyTakesOverNativeTaskAndRestoresDefinition(t *testing.T) {
	fake := newFakeSchtasks()
	tasks := testAppTasks(t, fake)
	tasks.elevateSelf = func(args ...string) error {
		_, err := fake.run("/Create", "/TN", args[1], "/XML", args[2], "/F")
		return err
	}
	settings := frequencySettings(t, `C:\Apps\daily.exe`)
	original := nativeTaskFixture("Daily", settings.ManagedApps[0].ExePath, "--original", tasks.userSID)
	fake.tasks["Daily"] = original
	if err := tasks.Sync(settings, true); err != nil {
		t.Fatal(err)
	}
	var task taskDefinition
	if err := decodeTaskXML([]byte(fake.tasks["Daily"]), &task); err != nil {
		t.Fatal(err)
	}
	if task.logonFor(tasks.userSID) {
		t.Fatal("native task bypasses frequency decision")
	}
	if task.Actions.Exec[0].Arguments != "--original" {
		t.Fatal("original arguments lost")
	}
	fake.reset()
	if err := tasks.Sync(settings, false); err != nil {
		t.Fatal(err)
	}
	if len(fake.callNames("/Create")) != 0 {
		t.Fatal("unchanged tasks rewritten")
	}
	if err := tasks.Sync(config.Settings{}, true); err != nil {
		t.Fatal(err)
	}
	if fake.tasks["Daily"] != original || len(fake.tasks) != 1 {
		t.Fatal("native definition not restored")
	}
}
