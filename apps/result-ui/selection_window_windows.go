package resultui

import (
	"errors"
	"math"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"
	"winone/modules/nativeui/design"
)

type selectionRect struct{ Left, Top, Right, Bottom int32 }
type selectionMonitor struct {
	Size          uint32
	Monitor, Work selectionRect
	Flags         uint32
}

type windowGrowth struct {
	height     *ui.Animated
	last, work selectionRect
	epoch      uint64
}

func (c *Controller) stopGrowth() {
	if c.growth != nil {
		c.growth.height.Stop()
		c.growth = nil
	}
}

// Take at most one native step per frame. Window.Update runs after
// TrackScroll publishes the final layout, including a non-streaming reply.
func (c *Controller) scheduleGrowth() {
	if (!c.growthPending && c.growth == nil) || c.growthScheduled || c.Window == nil {
		return
	}
	measure := c.growthPending
	c.growthPending = false
	if !c.Panel.Configuration.AutoGrowResults && c.growth == nil {
		return
	}
	c.growthScheduled = true
	epoch := c.sequence
	c.Window.Update(func() {
		c.growthScheduled = false
		if c.ctx.Err() != nil || epoch != c.sequence || c.Toolbar || !c.Panel.Configuration.AutoGrowResults || c.Panel.vocabulary != nil && c.Panel.vocabulary.open {
			c.stopGrowth()
			return
		}
		var overflow float32
		if measure {
			overflow = c.Panel.scroll.MaxY()
		}
		if err := c.growWindow(c.Window.NativeHandle(), overflow); err != nil {
			c.stopGrowth()
			c.Panel.Error = err.Error()
			bindui.Refresh()
		}
	})
}

func (c *Controller) growWindow(window uintptr, overflow float32) error {
	if overflow <= 0 && c.growth == nil {
		return nil
	}
	rect, work, dpi, err := resultBounds(window, 0)
	if err != nil {
		return err
	}
	previous := c.growth
	next := c.growthStep(rect, work, overflow, dpi)
	if g := c.growth; g != nil && g != previous {
		// A native resize is not a MyGo paint change. Frames without a
		// dirty element skip AfterFrame, but still advance the animation.
		ui.OnFrame(func(ui.Frame) bool {
			if c.growth != g {
				return false
			}
			c.scheduleGrowth()
			return true
		})
	}
	if next != rect {
		if ok, _, _ := frameUser.NewProc("SetWindowPos").Call(window, 0, uintptr(next.Left), uintptr(next.Top), uintptr(next.Right-next.Left), uintptr(next.Bottom-next.Top), 0x14); ok == 0 {
			return errors.New("无法增高结果窗口")
		}
	}
	return nil
}

// A new streamed line redirects the same track. A user move, resize or
// monitor change takes precedence over the previously measured target.
func (c *Controller) growthStep(rect, work selectionRect, overflow float32, dpi uintptr) selectionRect {
	if g := c.growth; g != nil {
		if g.last != rect || g.work != work {
			c.stopGrowth()
			return rect
		}
		if g.epoch != c.sequence {
			c.stopGrowth()
		}
	}
	height := rect.Bottom - rect.Top
	if overflow > 0 {
		target := grownBounds(rect, work, overflow, dpi)
		if target != rect {
			if c.growth == nil {
				c.growth = &windowGrowth{height: ui.NewAnimated(float32(height), design.MotionStandard), work: work, epoch: c.sequence}
			}
			c.growth.height.Set(float32(target.Bottom - target.Top))
		}
	}
	g := c.growth
	if g == nil {
		return rect
	}
	next := int32(math.Round(float64(g.height.Peek())))
	g.last = grownBounds(rect, work, float32(next-height), 96)
	if g.height.Settled() {
		c.growth = nil
	}
	return g.last
}

func grownBounds(rect, work selectionRect, overflow float32, dpi uintptr) selectionRect {
	extra := int32(math.Ceil(float64(overflow) * float64(dpi) / 96))
	height := min(rect.Bottom-rect.Top+extra, work.Bottom-work.Top)
	if height <= rect.Bottom-rect.Top {
		return rect
	}
	rect.Top = max(work.Top, min(rect.Top, work.Bottom-height))
	rect.Bottom = rect.Top + height
	return rect
}

func resultBounds(window, monitor uintptr) (rect, work selectionRect, dpi uintptr, err error) {
	if monitor == 0 {
		monitor, _, _ = frameUser.NewProc("MonitorFromWindow").Call(window, 2)
	}
	info := selectionMonitor{}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := frameUser.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return rect, work, 0, errors.New("无法读取结果窗口屏幕范围")
	}
	if ok, _, _ := frameRect.Call(window, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return rect, work, 0, errors.New("无法读取结果窗口尺寸")
	}
	dpi, _, _ = frameDPI.Call(window)
	if dpi == 0 {
		dpi = 96
	}
	return rect, info.Work, dpi, nil
}

// Fit the initial window immediately, before it becomes visible.
func fitResultWindow(window, monitor uintptr) error {
	rect, work, dpi, err := resultBounds(window, monitor)
	if err != nil {
		return err
	}
	margin := int32(12 * dpi / 96)
	width := min(rect.Right-rect.Left, max(1, work.Right-work.Left-2*margin))
	height := min(rect.Bottom-rect.Top, max(1, work.Bottom-work.Top-2*margin))
	x := max(work.Left+margin, min(rect.Left, work.Right-margin-width))
	y := max(work.Top+margin, min(rect.Top, work.Bottom-margin-height))
	if ok, _, _ := frameUser.NewProc("SetWindowPos").Call(window, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x14); ok == 0 {
		return errors.New("无法调整结果窗口到屏幕范围")
	}
	return nil
}

// PlaceSelectionWindow uses physical screen coordinates from UIA and Win32
// monitor work areas, including negative origins. Window chrome remains native.
func PlaceSelectionWindow(window uintptr, anchor [2]int32) error {
	packed := uintptr(uint64(uint32(anchor[0])) | uint64(uint32(anchor[1]))<<32)
	monitor, _, _ := frameUser.NewProc("MonitorFromPoint").Call(packed, 2)
	info := selectionMonitor{}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := frameUser.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return errors.New("无法确定划词窗口位置")
	}
	set := frameUser.NewProc("SetWindowPos")
	if ok, _, _ := set.Call(window, 0, uintptr(anchor[0]), uintptr(anchor[1]+8), 0, 0, 0x0015); ok == 0 {
		return errors.New("无法移动划词窗口")
	}
	if err := fitResultWindow(window, monitor); err != nil {
		return err
	}
	var bounds selectionRect
	if ok, _, _ := frameRect.Call(window, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		return errors.New("无法读取划词窗口尺寸")
	}
	width, height := bounds.Right-bounds.Left, bounds.Bottom-bounds.Top
	x := max(info.Work.Left, min(anchor[0], info.Work.Right-width))
	y := anchor[1] + 8
	if y+height > info.Work.Bottom {
		y = anchor[1] - height - 8
	}
	y = max(info.Work.Top, min(y, info.Work.Bottom-height))
	if ok, _, _ := set.Call(window, 0, uintptr(x), uintptr(y), 0, 0, 0x0015); ok == 0 {
		return errors.New("无法定位划词窗口")
	}
	return nil
}
func (c *Controller) DismissToolbar(point [2]int32, force bool, focusWindow uint64) {
	if !c.Toolbar {
		return
	}
	if force && focusWindow == uint64(c.Window.NativeHandle()) {
		return
	}
	if !force {
		var bounds selectionRect
		if ok, _, _ := frameRect.Call(c.Window.NativeHandle(), uintptr(unsafe.Pointer(&bounds))); ok != 0 && point[0] >= bounds.Left && point[0] < bounds.Right && point[1] >= bounds.Top && point[1] < bounds.Bottom {
			return
		}
	}
	c.Window.Close()
}
