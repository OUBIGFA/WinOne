//go:build windows

package d3d11

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/wait"
)

func TestWinOnePrepareDrawBeforeHandoff(t *testing.T) {
	done := make(chan struct{})
	if Prepare(func() { close(done) }) {
		t.Fatal("expected a fresh device")
	}
	wait.For(t, "asynchronous D3D11 preparation", done)
	d, err := acquireDevice()
	if err != nil {
		t.Skip("no Direct3D 11 device:", err)
	}
	defer releaseDevice(d)
	if d.refs != 1 {
		t.Fatalf("device retained after handoff: %d references", d.refs)
	}
	for _, class := range []gpu.Class{gpu.ClassPlain, gpu.ClassFill} {
		p := d.classes[1<<class]
		if d.warp {
			if p != nil {
				t.Fatal("prepared a hardware pipeline for software rendering")
			}
		} else if p == nil || p.ps == 0 || p.vs == 0 {
			t.Errorf("missing prepared fill pipeline %d", class)
		}
	}
}
