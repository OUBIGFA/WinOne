package kit

import (
	"testing"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/ui"
)

func TestNumberFieldShowsExternalChangesBeforeDrawing(t *testing.T) {
	value := 1.0
	tt := bindui.NewTester(func() {
		ui.Column().Children(func() {
			NumberField(&value, 0, 100, .1, "s", "Duration")

			Button("Preset", nil, false).OnClick(bindui.Action(func() {
				value = 2.5
			}))
		})
	}, float32(300), float32(200))
	if err := tt.Click("Preset"); err != nil {
		t.Fatal(err)
	}
	if field, ok := tt.AccessNamed("Duration"); !ok || field.Value != "2.5" {
		t.Fatalf("preset leaves the visible field stale: %+v", field)
	}
}

func TestNumberFieldKeepsTypingAndNormalizesOnBlur(t *testing.T) {
	value := 1.0
	tt := bindui.NewTester(func() {
		ui.Column().Children(func() {
			NumberField(&value, 0, 100, .1, "s", "Duration")
			Button("Done", nil, false)
		})
	}, float32(300), float32(200))
	if err := tt.Click("Duration"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2.")
	if field, _ := tt.AccessNamed("Duration"); field.Value != "2." {
		t.Fatalf("partial decimal changed while typing: %+v", field)
	}
	tt.Type("5")
	if value != 2.5 {
		t.Fatalf("typed decimal = %v", value)
	}
	tt.Key(0, ui.KeyUp)
	if field, _ := tt.AccessNamed("Duration"); field.Value != "2.6" || value != 2.6 {
		t.Fatalf("arrow step left stale text: field=%+v value=%v", field, value)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("101")
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	if field, _ := tt.AccessNamed("Duration"); field.Value != "2.6" || value != 2.6 {
		t.Fatalf("blur did not show the last valid value: field=%+v value=%v", field, value)
	}
}
