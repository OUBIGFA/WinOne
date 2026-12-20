//go:build windows

package selection

import "testing"

func TestLateFocusNotificationDoesNotDismissNewSelection(t *testing.T) {
	w := &Watcher{events: make(chan Event, 1)}
	w.emit(Event{Kind: "selection", Window: 100, ProcessID: 10})
	selected := w.sequence.Load()
	w.emitFocus(100, 100)
	if !w.Current(selected) {
		t.Fatal("same-window focus canceled a valid selection")
	}
	if event := <-w.events; event.Kind != "selection" {
		t.Fatal("toolbar dismissed", event)
	}
	w.emitFocus(200, 200)
	if w.Current(selected) {
		t.Fatal("real foreground change did not cancel selection")
	}
	changed := w.sequence.Load()
	w.emitFocus(100, 200)
	if !w.Current(changed) {
		t.Fatal("stale foreground event changed current state")
	}
}

func TestPointerDownUsesWindowUnderPointerBeforeActivation(t *testing.T) {
	// Low-level hooks run before Windows activates the clicked window.
	if got := pointerSource(100, 200, true); got != 200 {
		t.Fatalf("source=%d", got)
	}
	if got := pointerSource(100, 200, false); got != 100 {
		t.Fatalf("mouse-up source=%d", got)
	}
	if got := pointerSource(100, 0, true); got != 100 {
		t.Fatalf("missing hit source=%d", got)
	}
}

func TestSelectionPointerReleaseSurvivesInactiveWindowActivationLagAndOvershoot(t *testing.T) {
	// Background window 200 clicked while foreground is still 100 on release:
	// hit == downWindow preserves the gesture until activation finishes.
	if got := pointerReleaseSource(100, 200, 200); got != 200 {
		t.Fatalf("delayed activation lost release: got %d want 200", got)
	}
	// Drag overshot outside active window 200 onto desktop/other window 300:
	// foreground == downWindow preserves the overshoot drag.
	if got := pointerReleaseSource(200, 300, 200); got != 200 {
		t.Fatalf("drag overshoot lost foreground target: got %d want 200", got)
	}
	// Genuine cross-window drag to another foreground window still fails match.
	if got := pointerReleaseSource(300, 300, 200); got != 300 {
		t.Fatalf("cross-window release did not report new foreground: got %d want 300", got)
	}
}

func TestKeyboardModifierOnlyKeysDoNotDismissSelectionToolbar(t *testing.T) {
	for _, key := range []uint32{0x10, 0xA0, 0xA1, 0x11, 0xA2, 0xA3, 0x12, 0xA4, 0xA5} {
		if !isModifierOnlyKey(key) {
			t.Fatalf("modifier key %x was treated as dismiss key", key)
		}
	}
	for _, key := range []uint32{'A', 'C', 0x1B, 0x0D, 0x20, 0x27} {
		if isModifierOnlyKey(key) {
			t.Fatalf("regular key %x was misclassified as modifier", key)
		}
	}
}

func TestWatcherMouseDownPreSeedsForegroundSoActivationWinEventIsNotFocusLoss(t *testing.T) {
	w := &Watcher{events: make(chan Event, 1)}
	w.emit(Event{Kind: "dismiss", Window: 200, ProcessID: 20})
	<-w.events
	before := w.sequence.Load()
	// Windows delivers EVENT_SYSTEM_FOREGROUND for window 200 right after click.
	w.emitFocus(200, 200)
	if !w.Current(before) {
		t.Fatal("activation focus notification for clicked window incremented sequence")
	}
}

func TestKeyboardSelectionSurvivesModifierReleasedFirst(t *testing.T) {
	var g KeyboardGesture
	g.Key(true, 0x10, true, false, false)
	g.Key(true, 0x27, true, false, false)
	if g.Key(false, 0x10, false, false, false) {
		t.Fatal("selection key still down")
	}
	if !g.Key(false, 0x27, false, false, false) {
		t.Fatal("lost Shift selection on release")
	}
	g.Key(true, 'A', false, true, false)
	g.Key(false, 0x11, false, false, false)
	if !g.Key(false, 'A', false, false, false) {
		t.Fatal("lost select all on release")
	}
	if g.Key(false, 'C', false, false, false) {
		t.Fatal("ordinary key became selection")
	}
}
