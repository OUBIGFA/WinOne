//go:build windows

package selection

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	// A reader fixture is a protocol peer, not another complete test run.
	// Dispatch before tests so growing the suite cannot consume its deadline
	// or mix test-runner output into the private JSON response.
	if os.Getenv("WINONE_SELECTION_READER_FIXTURE") != "" {
		TestReaderFixture(nil)
		os.Exit(4)
	}
	os.Exit(m.Run())
}

func TestReaderFixture(t *testing.T) {
	mode := os.Getenv("WINONE_SELECTION_READER_FIXTURE")
	if mode == "" {
		return
	}
	if mode == "child" {
		for {
			time.Sleep(time.Second)
		}
	}
	if mode == "session" {
		scanner := bufio.NewScanner(os.Stdin)
		count := 0
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var req map[string]any
			_ = json.Unmarshal([]byte(line), &req)
			if wake, _ := req["wake"].(bool); wake {
				_ = json.NewEncoder(os.Stdout).Encode(Selection{Status: "woken"})
				continue
			}
			count++
			statuses := strings.Fields(os.Getenv("WINONE_SELECTION_SESSION_STATUSES"))
			if count <= len(statuses) {
				_ = json.NewEncoder(os.Stdout).Encode(Selection{Status: statuses[count-1]})
				continue
			}
			_ = json.NewEncoder(os.Stdout).Encode(Selection{Status: "selected", Text: fmt.Sprintf("pid=%d count=%d", os.Getpid(), count)})
		}
		os.Exit(0)
	}
	if mode == "session-crash-once" {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			marker := os.Getenv("WINONE_SELECTION_CRASH_MARKER")
			if _, err := os.Stat(marker); errors.Is(err, os.ErrNotExist) {
				_ = os.WriteFile(marker, []byte("crashed"), 0600)
				os.Exit(1)
			}
			_ = json.NewEncoder(os.Stdout).Encode(Selection{Status: "selected", Text: "recovered"})
		}
		os.Exit(0)
	}
	if mode == "session-hung" {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			self, _ := os.Executable()
			child := exec.Command(self, "-test.run=^TestReaderFixture$")
			child.Env = append(os.Environ(), "WINONE_SELECTION_READER_FIXTURE=child")
			child.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			if child.Start() != nil {
				os.Exit(2)
			}
			pids, _ := json.Marshal([]int{os.Getpid(), child.Process.Pid})
			_ = os.WriteFile(os.Getenv("WINONE_SELECTION_PID_FILE"), pids, 0600)
			for {
				time.Sleep(time.Second)
			}
		}
		os.Exit(0)
	}
	data, _ := io.ReadAll(os.Stdin)
	if mode == "request" {
		_ = json.NewEncoder(os.Stdout).Encode(Selection{Status: "selected", Text: string(data)})
		os.Exit(0)
	}
	if mode == "valid" {
		_, _ = os.Stdout.WriteString(`{"status":"selected","text":"fixture selection","rectangles":[]}`)
		os.Exit(0)
	}
	if mode == "copyable" {
		_ = json.NewEncoder(os.Stdout).Encode(Selection{Status: "copyable"})
		os.Exit(0)
	}
	if mode == "invalid" {
		_, _ = os.Stdout.WriteString(`{"status":"sensitive","text":"must not escape"}`)
		os.Exit(0)
	}
	self, _ := os.Executable()
	child := exec.Command(self, "-test.run=^TestReaderFixture$")
	child.Env = append(os.Environ(), "WINONE_SELECTION_READER_FIXTURE=child")
	child.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if child.Start() != nil {
		os.Exit(2)
	}
	data, _ = json.Marshal([]int{os.Getpid(), child.Process.Pid})
	if os.WriteFile(os.Getenv("WINONE_SELECTION_PID_FILE"), data, 0600) != nil {
		os.Exit(3)
	}
	for {
		time.Sleep(time.Second)
	}
}

func TestReaderPreservesManualIntentAndPointerOrigin(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "request")
	for _, event := range []Event{
		{Kind: "selection", Window: 123, ProcessID: 456, Point: [2]int32{90, 80}, Origin: [2]int32{10, 20}, OriginValid: true, Drag: true},
		{Kind: "manual", Window: 123, ProcessID: 456, Keyboard: true},
	} {
		got, err := readSelection(context.Background(), self, event, 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		var request struct {
			Window        uint64
			PID           uint32
			Manual        bool
			Drag          bool
			Point, Origin []int32
		}
		if err := json.Unmarshal([]byte(got.Text), &request); err != nil {
			t.Fatal(err)
		}
		if request.Window != 123 || request.PID != 456 || request.Manual != (event.Kind == "manual") || request.Drag != event.Drag {
			t.Fatalf("reader lost source or manual intent: %+v", request)
		}
		if event.Keyboard {
			if len(request.Point) != 0 || len(request.Origin) != 0 {
				t.Fatalf("keyboard request guessed a pointer target: %+v", request)
			}
		} else if len(request.Point) != 2 || len(request.Origin) != 2 || request.Point[0] != 90 || request.Origin[0] != 10 {
			t.Fatalf("pointer request lost actual selection origin: %+v", request)
		}
	}
}

func TestReaderGatesCompatibilityCopyOnManualOrTextCursorAndRejectsSelectAll(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// An impossible source makes entry into the copy path observable as "stale"
	// before it can open the clipboard or send keystrokes.
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "copyable")
	for _, test := range []struct {
		name  string
		event Event
		want  string
	}{
		{"auto_select_all_blocked", Event{Kind: "selection", Keyboard: true, SelectAll: true}, "unsupported"},
		{"auto_custom_cursor_blocked", Event{Kind: "selection", CursorSampled: true, TextCursor: false, StandardCursor: false}, "unsupported"},
		{"unknown_kind_blocked", Event{Kind: "", Keyboard: true}, "unsupported"},
		{"auto_ibeam_admitted", Event{Kind: "selection", CursorSampled: true, TextCursor: true, StandardCursor: true}, "stale"},
		{"auto_shift_nav_admitted", Event{Kind: "selection", Keyboard: true, SelectAll: false}, "stale"},
		{"manual_admitted", Event{Kind: "manual", Keyboard: true}, "stale"},
	} {
		event := test.event
		event.Window, event.ProcessID = ^uintptr(0), 1
		got, err := readSelection(context.Background(), self, event, 10*time.Second)
		if err != nil || got.Status != test.want || got.Text != "" {
			t.Errorf("%s: got %+v, %v; want %s", test.name, got, err, test.want)
		}
	}
}

func TestPointerCursorAndShellWindowClassification(t *testing.T) {
	const arrow, beam, hand, sizeWE = uintptr(1), uintptr(2), uintptr(3), uintptr(4)
	if sampled, text, std := classifyPointerCursors(beam, sizeWE, arrow, beam, hand); !sampled || !text || !std {
		t.Fatalf("press I-beam was not recognized: sampled=%v text=%v std=%v", sampled, text, std)
	}
	if sampled, text, std := classifyPointerCursors(sizeWE, sizeWE, arrow, beam, hand); !sampled || text || std {
		t.Fatalf("resize cursor was misclassified as text/standard: sampled=%v text=%v std=%v", sampled, text, std)
	}
	if sampled, text, std := classifyPointerCursors(arrow, hand, arrow, beam, hand); !sampled || text || !std {
		t.Fatalf("arrow->hand cursor was not classified as standard: sampled=%v text=%v std=%v", sampled, text, std)
	}
	for _, shellClass := range []string{"Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd"} {
		if !isDesktopOrTaskbarClass(shellClass) {
			t.Fatalf("desktop/taskbar class not filtered: %s", shellClass)
		}
	}
	if isDesktopOrTaskbarClass("Chrome_WidgetWin_1") {
		t.Fatal("application window misclassified as desktop/taskbar")
	}
}

func TestReaderRejectsSensitivePayloadAndTerminatesHungProcessTree(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	event := Event{Keyboard: true, Window: 1, ProcessID: 1}
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "valid")
	// These assertions cover the protocol, not cold launch latency of a Go
	// test executable. Cancellation/deadline checks below remain independently bounded.
	got, err := readSelection(context.Background(), self, event, 10*time.Second)
	if err != nil || got.Text != "fixture selection" {
		t.Fatal(got, err)
	}
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "invalid")
	if _, err = readSelection(context.Background(), self, event, 10*time.Second); err == nil {
		t.Fatal("sensitive payload accepted")
	}
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "hung")
	pidFile := filepath.Join(t.TempDir(), "pids.json")
	t.Setenv("WINONE_SELECTION_PID_FILE", pidFile)
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	if _, err = ReadSelection(ctx, self, event); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	// The fixed product deadline can expire before a cold test binary reaches
	// the provider. Verify process-tree cleanup separately: wait until the
	// fixture publishes its pids, then cancel and require both to exit.
	cancelCtx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, readErr := readSelection(cancelCtx, self, event, 10*time.Second)
		done <- readErr
	}()
	var data []byte
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err = os.ReadFile(pidFile)
		if err == nil || !errors.Is(err, os.ErrNotExist) || time.Now().After(deadline) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		stop()
		<-done
		t.Fatal("fixture did not reach external provider", err)
	}
	stop()
	if err = <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var pids []int
	if json.Unmarshal(data, &pids) != nil || len(pids) != 2 {
		t.Fatal("invalid process fixture")
	}
	for _, pid := range pids {
		handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if err != nil {
			continue
		}
		status, err := windows.WaitForSingleObject(handle, 2000)
		windows.CloseHandle(handle)
		if err != nil || status != windows.WAIT_OBJECT_0 {
			t.Fatal("reader child survived cancellation", strconv.Itoa(pid), err)
		}
	}
}
func TestReaderFirstDragRechecksDelayedSelectionBeforeCopy(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "session")
	for _, tc := range []struct {
		statuses string
		want     string
	}{
		{"empty", "selected"},
		{"copyable", "selected"},
		{"copyable empty", "empty"},
		{"copyable stale", "stale"},
		{"copyable sensitive", "sensitive"},
		{"copyable copyable", "copyable"},
	} {
		t.Run(tc.statuses, func(t *testing.T) {
			t.Setenv("WINONE_SELECTION_SESSION_STATUSES", tc.statuses)
			client := NewReaderClient(self)
			defer client.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			got, err := client.querySelection(ctx, Event{
				Kind: "selection", Window: 1, ProcessID: 1, Point: [2]int32{90, 20},
				Origin: [2]int32{10, 20}, OriginValid: true, Drag: true, TextCursor: true, CursorSampled: true,
			})
			if err != nil || got.Status != tc.want || tc.want == "selected" && !strings.Contains(got.Text, "count=2") {
				t.Fatalf("got %+v, %v; want %s", got, err, tc.want)
			}
		})
	}
}

func TestReaderClientReusesWarmWorkerRecoversFromCrashAndKillsHungTree(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "session")
	client := NewReaderClient(self)
	defer client.Close()

	first, err := client.queryWithRetry(context.Background(), map[string]any{"window": 1, "pid": 1})
	if err != nil || first.Status != "selected" || !strings.Contains(first.Text, "count=1") {
		t.Fatalf("first warm query failed: %+v %v", first, err)
	}
	second, err := client.queryWithRetry(context.Background(), map[string]any{"window": 1, "pid": 1})
	if err != nil || second.Status != "selected" || !strings.Contains(second.Text, "count=2") {
		t.Fatalf("second warm query did not reuse worker: first=%q second=%q err=%v", first.Text, second.Text, err)
	}
	// Verify both queries ran in the exact same warm child PID.
	if strings.Fields(first.Text)[0] != strings.Fields(second.Text)[0] {
		t.Fatalf("worker was respawned instead of reused: first=%q second=%q", first.Text, second.Text)
	}

	// Wake hint must keep the worker alive for subsequent reads.
	client.Wake(context.Background(), 1, 1, [2]int32{10, 20})
	third, err := client.queryWithRetry(context.Background(), map[string]any{"window": 1, "pid": 1})
	if err != nil || !strings.Contains(third.Text, "count=3") {
		t.Fatalf("worker lost state after wake: %+v %v", third, err)
	}
	_ = client.Close()

	// A crashed warm worker must respawn once transparently and succeed.
	marker := filepath.Join(t.TempDir(), "crashed")
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "session-crash-once")
	t.Setenv("WINONE_SELECTION_CRASH_MARKER", marker)
	recoverClient := NewReaderClient(self)
	defer recoverClient.Close()
	recovered, err := recoverClient.queryWithRetry(context.Background(), map[string]any{"window": 1, "pid": 1})
	if err != nil || recovered.Status != "selected" || recovered.Text != "recovered" {
		t.Fatalf("client did not recover from crashed warm worker: %+v %v", recovered, err)
	}
	_ = recoverClient.Close()

	// Cancellation of a hung warm worker must kill its Job Object child tree.
	pidFile := filepath.Join(t.TempDir(), "session-pids.json")
	t.Setenv("WINONE_SELECTION_READER_FIXTURE", "session-hung")
	t.Setenv("WINONE_SELECTION_PID_FILE", pidFile)
	hungClient := NewReaderClient(self)
	defer hungClient.Close()
	cancelCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, qErr := hungClient.queryWorker(cancelCtx, map[string]any{"window": 1, "pid": 1})
		done <- qErr
	}()
	var data []byte
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err = os.ReadFile(pidFile)
		if err == nil || !errors.Is(err, os.ErrNotExist) || time.Now().After(deadline) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		cancel()
		<-done
		t.Fatal("session hung fixture did not start", err)
	}
	cancel()
	if err = <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	var pids []int
	if json.Unmarshal(data, &pids) != nil || len(pids) != 2 {
		t.Fatal("invalid session pid fixture")
	}
	for _, pid := range pids {
		handle, openErr := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if openErr != nil {
			continue
		}
		status, waitErr := windows.WaitForSingleObject(handle, 2000)
		windows.CloseHandle(handle)
		if waitErr != nil || status != windows.WAIT_OBJECT_0 {
			t.Fatalf("session reader child %d survived cancellation: %v", pid, waitErr)
		}
	}
}

func TestReaderWaitForForegroundMatchAcceptsDelayedActivationAndHonorsCancel(t *testing.T) {
	var polls atomic.Int32
	ok := waitForForegroundMatch(context.Background(), 200, 20, 200*time.Millisecond, func() (uintptr, uint32) {
		if polls.Add(1) >= 3 {
			return 200, 20
		}
		return 100, 10
	})
	if !ok || polls.Load() < 3 {
		t.Fatalf("delayed foreground match failed: ok=%v polls=%d", ok, polls.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if waitForForegroundMatch(ctx, 200, 20, 200*time.Millisecond, func() (uintptr, uint32) { return 100, 10 }) {
		t.Fatal("cancelled wait succeeded")
	}
}

func TestWatcherCanStartStopAndRestart(t *testing.T) {
	if os.Getenv("WINONE_SELECTION_HOOK_TEST") != "1" {
		t.Skip("opt in to real global hook lifecycle")
	}
	for range 3 {
		watcher, err := StartWatcher()
		if err != nil {
			t.Fatal(err)
		}
		if err = watcher.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if activeWatcher.Load() != nil {
		t.Fatal("watcher remained active")
	}
}
