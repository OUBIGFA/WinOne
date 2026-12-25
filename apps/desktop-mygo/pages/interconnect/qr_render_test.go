package interconnect

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"winone/modules/nativeui/bindui"
)

// The phone probe supplies real worker output and decodes these rendered pixels.
func TestPhoneQRRendering(t *testing.T) {
	input := os.Getenv("WINONE_PHONE_QR_INPUT")
	if input == "" {
		t.Skip("run through the phone QR probe")
	}
	raw, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	var info struct{ URL, QR string }
	if err = json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	task := &peerTask{route: "lan"}
	var copied string
	tt := bindui.NewTester(func() {
		task.routes("probe", taskState{}, nil, nil, info.URL, false, nil, func(value string) { copied = value })
	}, float32(480), float32(420))
	tt.Update()
	if err = tt.Click(tr("copyPhoneLink")); err != nil || copied != info.URL {
		t.Fatalf("copy link mismatch: %v", err)
	}
	file, err := os.Create(filepath.Join(filepath.Dir(input), "qr-native.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err = png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
