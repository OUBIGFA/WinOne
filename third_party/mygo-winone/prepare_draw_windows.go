//go:build windows

package d3d11

import (
	"errors"
	"log"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/scene"
)

// Some drivers compile the pipeline at Draw, long after CreatePixelShader.
// Only asynchronous windows register a callback while drawing on the CPU.
// Keep that work off the window thread, before publishing the device.
func prepareWindowDraw(d *sharedDevice) {
	if d.warp {
		return
	}
	prepared.Lock()
	waiting := len(prepared.ready) != 0
	prepared.Unlock()
	if waiting {
		if err := drawWindowPipelines(d); err != nil {
			log.Printf("mygo: could not prepare window drawing, retrying at first frame: %v", err)
		}
	}
}

func drawWindowPipelines(d *sharedDevice) error {
	// Borrow the unpublished device. The device owns the shaders, the
	// temporary renderer owns only the buffers used by this solid fill.
	r := &Renderer{}
	r.useDevice(d)
	defer func() {
		ctxCall(r.ctx, ctxClearState)
		ctxCall(r.ctx, ctxFlush)
		free(&r.instBuf)
		free(&r.cbuf)
		free(&r.passCB)
		r.b.Release()
	}()
	if err := r.init(); err != nil {
		return err
	}
	var target texture
	defer freeTarget(&target)
	if err := r.newTarget(&target, 8, 8, true); err != nil {
		return err
	}
	s := scene.Scene{Width: 8, Height: 8, Ops: []scene.Op{
		{Kind: scene.OpFill, Rect: scene.Rect{W: 4, H: 4}, Color: scene.Color{A: 255}},
	}}
	built := r.b.Build(&s, nil)
	if len(r.b.Batches) != 1 {
		return errors.New("unexpected D3D11 fill batch count")
	}
	// The general, solid and decorated fill paths can all draw this quad.
	for _, class := range []gpu.Class{gpu.ClassGeneral, gpu.ClassPlain, gpu.ClassFill} {
		r.b.Batches[0].Class = class
		if err := r.drawBuilt(built, &r.b, target.rtv, nil); err != nil {
			return err
		}
	}
	if !r.awaitDrawn() {
		return errors.New("D3D11 did not confirm the offscreen draw")
	}
	return nil
}
