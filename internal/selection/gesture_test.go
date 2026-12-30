package selection

import "testing"

func TestUserClipboardShortcutsProtectConcurrentCopyAndCut(t *testing.T) {
	for _, chord := range []struct {
		key                 uint32
		shift, control, alt bool
		want                bool
	}{
		{'C', false, true, false, true},
		{'X', false, true, false, true},
		{0x2d, false, true, false, true},
		{0x2e, true, false, false, true},
		{0x2d, true, false, false, false},
		{'V', false, true, false, false},
		{'C', false, false, false, false},
		{'C', false, true, true, false},
	} {
		if got := clipboardShortcut(chord.key, chord.shift, chord.control, chord.alt); got != chord.want {
			t.Fatalf("clipboard chord key=%x shift=%v ctrl=%v alt=%v: got %v want %v", chord.key, chord.shift, chord.control, chord.alt, got, chord.want)
		}
	}
}

func TestGestureRecognizesSelectionButNotClicksOrWindowChanges(t *testing.T) {
	g := Gesture{DragX: 4, DragY: 4, DoubleClickMilliseconds: 500}
	g.Pointer(true, 10, 10, 100, 1, false)
	if g.Pointer(false, 10, 10, 110, 1, false) {
		t.Fatal("single click is not a selection")
	}
	g.Pointer(true, 11, 10, 200, 1, false)
	if !g.Pointer(false, 11, 10, 210, 1, false) || g.lastDrag {
		t.Fatal("double click was missed or classified as a drag")
	}
	g.Pointer(true, 10, 10, 900, 1, false)
	if !g.Pointer(false, 160, 80, 1000, 1, false) || !g.lastDrag {
		t.Fatal("drag selection was missed")
	}
	g.Pointer(true, 10, 10, 1500, 1, false)
	if g.Pointer(false, 160, 80, 1600, 2, false) {
		t.Fatal("selection crossed source windows")
	}
	// A cross-window release invalidates the prior click anchor; re-anchor on window 1 first.
	g.Pointer(true, 10, 10, 1650, 1, false)
	g.Pointer(false, 10, 10, 1660, 1, false)
	g.Pointer(true, 110, 10, 1700, 1, true)
	if !g.Pointer(false, 110, 10, 1710, 1, true) || g.lastDrag {
		t.Fatal("shift click was missed or classified as a drag")
	}
}

func TestGestureShiftClickRequiresPriorAnchorInSameWindow(t *testing.T) {
	g := Gesture{DragX: 4, DragY: 4, DoubleClickMilliseconds: 500}
	g.Pointer(true, 20, 20, 100, 1, true)
	if g.Pointer(false, 20, 20, 120, 1, true) {
		t.Fatal("unanchored first shift click triggered selection")
	}
	g.Pointer(true, 20, 20, 200, 1, false)
	g.Pointer(false, 20, 20, 220, 1, false)
	g.Pointer(true, 60, 20, 300, 2, true)
	if g.Pointer(false, 60, 20, 320, 2, true) {
		t.Fatal("shift click in a different window triggered selection")
	}
}

func TestKeyboardGestureDistinguishesSelectAllFromShiftNavigation(t *testing.T) {
	var g KeyboardGesture
	g.KeyKind(true, 'A', false, true, false)
	selected, selectAll := g.KeyKind(false, 'A', false, false, false)
	if !selected || !selectAll {
		t.Fatalf("Ctrl+A not classified as selectAll: selected=%v selectAll=%v", selected, selectAll)
	}
	g.KeyKind(true, 0x27, true, false, false)
	selected, selectAll = g.KeyKind(false, 0x27, false, false, false)
	if !selected || selectAll {
		t.Fatalf("Shift+Right misclassified: selected=%v selectAll=%v", selected, selectAll)
	}
}

func TestKeyboardSelectionDoesNotTreatOrdinaryTypingAsSelection(t *testing.T) {
	for _, key := range []uint32{0x25, 0x27, 0x26, 0x28, 0x24, 0x23, 0x21, 0x22} {
		if !SelectionKey(key, true, false, false) {
			t.Fatalf("shift-selection missed: %x", key)
		}
	}
	if !SelectionKey('A', false, true, false) {
		t.Fatal("select all was missed")
	}
	if SelectionKey('A', false, false, false) || SelectionKey('C', false, true, false) || SelectionKey(0x25, true, false, true) {
		t.Fatal("nonselection input accepted")
	}
}

func TestTripleClickKeepsParagraphSelection(t *testing.T) {
	g := Gesture{DragX: 4, DragY: 4, DoubleClickMilliseconds: 500}
	for i := uint32(0); i < 3; i++ {
		g.Pointer(true, 30, 30, 100+i*100, 1, false)
		got := g.Pointer(false, 30, 30, 110+i*100, 1, false)
		if got != (i > 0) {
			t.Fatalf("click %d: selection=%v", i+1, got)
		}
	}
}

func TestGestureWindowMoveCancelsDragSelectionWhileJitterIsTolerated(t *testing.T) {
	g := Gesture{DragX: 4, DragY: 4, DoubleClickMilliseconds: 500}
	r1 := WindowRect{Left: 100, Top: 100, Right: 900, Bottom: 700}
	rMoved := WindowRect{Left: 140, Top: 100, Right: 940, Bottom: 700}
	rJitter := WindowRect{Left: 101, Top: 100, Right: 901, Bottom: 700}

	g.PointerWithRect(true, 200, 120, 1000, 1, r1, false)
	if g.PointerWithRect(false, 260, 120, 1200, 1, rMoved, false) {
		t.Fatal("dragging a window frame triggered selection")
	}
	g.PointerWithRect(true, 200, 200, 2000, 1, r1, false)
	if !g.PointerWithRect(false, 320, 200, 2200, 1, rJitter, false) {
		t.Fatal("normal drag with 1px rect jitter was rejected")
	}
}

func TestGestureDragHeldTooLongAndSlowFirstClickAreRejected(t *testing.T) {
	g := Gesture{DragX: 4, DragY: 4, DoubleClickMilliseconds: 500}
	g.Pointer(true, 10, 10, 1000, 1, false)
	if g.Pointer(false, 200, 10, 1000+maxDragDurationMilliseconds+1, 1, false) {
		t.Fatal("overly long drag triggered selection")
	}
	// Slow first hold (> doubleClickTime) must not pair with a quick second click.
	g.Pointer(true, 50, 50, 12000, 1, false)
	if g.Pointer(false, 50, 50, 12600, 1, false) {
		t.Fatal("slow single click triggered selection")
	}
	g.Pointer(true, 50, 50, 12700, 1, false)
	if g.Pointer(false, 50, 50, 12740, 1, false) {
		t.Fatal("slow first press formed a false double click")
	}
}

func TestGestureShiftClickRecordsPreviousReleaseAsOrigin(t *testing.T) {
	g := Gesture{DragX: 4, DragY: 4, DoubleClickMilliseconds: 500}
	g.Pointer(true, 50, 100, 1000, 1, false)
	g.Pointer(false, 50, 100, 1040, 1, false)
	g.Pointer(true, 300, 100, 2000, 1, true)
	if !g.Pointer(false, 300, 100, 2040, 1, true) {
		t.Fatal("shift click did not trigger selection")
	}
	if g.lastOriginX != 50 || g.lastOriginY != 100 {
		t.Fatalf("shift click origin=%d,%d want 50,100", g.lastOriginX, g.lastOriginY)
	}
}
