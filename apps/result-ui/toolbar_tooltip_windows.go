package resultui

import (
	"errors"
	"math"
	"sync"
	"syscall"
	"time"
	"unsafe"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
	"winone/modules/nativeui/hint"
)

const (
	hintPopupClassName = "WinOneHintPopup"

	wsPopup          = 0x80000000
	wsExLayered      = 0x00080000
	wsExTopmost      = 0x00000008
	wsExToolWindow   = 0x00000080
	wsExNoActivate   = 0x08000000
	wsExTransparent  = 0x00000020
	wmMouseActivate  = 0x0021
	maNoActivate     = 3
	swHide           = 0
	swShowNoActivate = 4
	ulwAlpha         = 0x00000002
	acSrcOver        = 0
	acSrcAlpha       = 1
	monitorNearest   = 2
)

var (
	tooltipGDI32 = windows.NewLazySystemDLL("gdi32.dll")

	procRegisterClassExW   = frameUser.NewProc("RegisterClassExW")
	procDefWindowProcW     = frameUser.NewProc("DefWindowProcW")
	procCreateWindowExW    = frameUser.NewProc("CreateWindowExW")
	procDestroyWindow      = frameUser.NewProc("DestroyWindow")
	procShowWindow         = frameUser.NewProc("ShowWindow")
	procUpdateLayeredWnd   = frameUser.NewProc("UpdateLayeredWindow")
	procClientToScreen     = frameUser.NewProc("ClientToScreen")
	procMonitorFromRect    = frameUser.NewProc("MonitorFromRect")
	procGetMonitorInfoW    = frameUser.NewProc("GetMonitorInfoW")
	procGetDC              = frameUser.NewProc("GetDC")
	procReleaseDC          = frameUser.NewProc("ReleaseDC")
	procCreateCompatibleDC = tooltipGDI32.NewProc("CreateCompatibleDC")
	procDeleteDC           = tooltipGDI32.NewProc("DeleteDC")
	procCreateDIBSection   = tooltipGDI32.NewProc("CreateDIBSection")
	procSelectObject       = tooltipGDI32.NewProc("SelectObject")
	procDeleteObject       = tooltipGDI32.NewProc("DeleteObject")
)

var (
	hintClassOnce  sync.Once
	hintClassErr   error
	hintWndProcPtr uintptr
)

type wndClassExW struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type winPoint struct{ X, Y int32 }
type winSize struct{ W, H int32 }
type winRect struct{ Left, Top, Right, Bottom int32 }

type monitorInfo struct {
	size    uint32
	monitor winRect
	work    winRect
	flags   uint32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type bitmapInfo struct {
	header bitmapInfoHeader
	colors [1]uint32
}

type toolbarItemState struct {
	id      uint64
	label   string
	hovered bool
	focused bool
	pressed bool
}

type hintStateMachine struct {
	hoverID, focusID, dismissedID uint64
	hoverSince, focusSince        time.Time
	shownID                       uint64
	shownText                     string
	shownAt                       time.Time
	lastShownAt                   time.Time
	forcedID                      uint64
	forcedText                    string
}

type toolbarTooltip struct {
	window, target uintptr
	dpi            uintptr
	themeDark      bool
	fontScale      float32
	highContrast   bool

	rects       map[uint64]ui.Rect
	frameItems  []toolbarItemState
	cancelTimer func()
	state       hintStateMachine

	visible      bool
	renderedText string
	renderedDPI  uintptr
	renderedDark bool
	renderedFS   float32
	renderedHC   bool
	memDC        uintptr
	hbmp         uintptr
	winW, winH   int32
	pillW, pillH int32
	shadowPad    int32
	lastAlpha    byte
}

func hintPopupWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmMouseActivate {
		return maNoActivate
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func ensureHintPopupClass() error {
	hintClassOnce.Do(func() {
		hintWndProcPtr = syscall.NewCallback(hintPopupWndProc)
		classPtr, err := windows.UTF16PtrFromString(hintPopupClassName)
		if err != nil {
			hintClassErr = err
			return
		}
		var hinst windows.Handle
		_ = windows.GetModuleHandleEx(0, nil, &hinst)
		wc := wndClassExW{
			size:      uint32(unsafe.Sizeof(wndClassExW{})),
			wndProc:   hintWndProcPtr,
			instance:  uintptr(hinst),
			className: classPtr,
		}
		atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 && callErr != windows.ERROR_CLASS_ALREADY_EXISTS {
			hintClassErr = callErr
		}
	})
	return hintClassErr
}

// A native layered popup owns its own window so it can render soft shadows and
// extend beyond the 44-DIP selection toolbar without taking focus.
func newToolbarTooltip(owner uintptr, t *ui.Theme) (*toolbarTooltip, error) {
	if err := ensureHintPopupClass(); err != nil {
		return nil, err
	}
	classPtr, _ := windows.UTF16PtrFromString(hintPopupClassName)
	var hinst windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &hinst)
	exStyle := uintptr(wsExLayered | wsExTopmost | wsExToolWindow | wsExNoActivate | wsExTransparent)
	window, _, _ := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(classPtr)),
		0,
		wsPopup,
		0, 0, 0, 0,
		owner,
		0,
		uintptr(hinst),
		0,
	)
	if window == 0 {
		return nil, errors.New("无法创建工具提示窗口")
	}
	surfaceName, _ := windows.UTF16PtrFromString("MyGoSurface")
	target, _, _ := frameFind.Call(owner, 0, uintptr(unsafe.Pointer(surfaceName)), 0)
	if target == 0 {
		target = owner
	}
	tip := &toolbarTooltip{
		window: window,
		target: target,
		rects:  map[uint64]ui.Rect{},
	}
	tip.configure(owner, t, false)
	return tip, nil
}

func (t *toolbarTooltip) configure(owner uintptr, theme *ui.Theme, highContrast bool) {
	dpi, _, _ := frameDPI.Call(owner)
	if dpi == 0 {
		dpi = 96
	}
	fs := float32(1)
	dark := false
	if theme != nil {
		dark = theme.Dark
		if theme.FontSize > 0 {
			fs = theme.FontSize / 14
		}
	}
	t.dpi = dpi
	t.themeDark = dark
	t.fontScale = fs
	t.highContrast = highContrast
}

func (t *toolbarTooltip) recordRect(id uint64, rect ui.Rect) {
	if t == nil || id == 0 || rect.W <= 0 || rect.H <= 0 {
		return
	}
	t.rects[id] = rect
}

func (t *toolbarTooltip) recordFrameItem(id uint64, label string, hovered, focused, pressed bool) {
	if t == nil || id == 0 {
		return
	}
	for i, item := range t.frameItems {
		if item.id == id {
			t.frameItems[i] = toolbarItemState{id: id, label: label, hovered: hovered, focused: focused, pressed: pressed}
			return
		}
	}
	t.frameItems = append(t.frameItems, toolbarItemState{
		id:      id,
		label:   label,
		hovered: hovered,
		focused: focused,
		pressed: pressed,
	})
}

func (t *toolbarTooltip) sync(theme *ui.Theme) {
	c := ui.Current()
	if t == nil {
		return
	}
	hc := false
	reduceMotion := false
	if c != nil {
		prefs := c.Preferences()
		hc = prefs.HighContrast
		reduceMotion = prefs.ReduceMotion
	}
	if t.window != 0 {
		t.configure(t.target, theme, hc)
	}
	now := time.Now()
	if c != nil && !c.Now().IsZero() {
		now = c.Now()
	}
	spec := hint.Spec()
	targetID, targetText, wait, warm := t.state.step(t.frameItems, now, spec.Delay, spec.Warm)
	// Event handlers only report changed buttons. A delayed reveal or fade
	// must see the last known state of every button.
	if t.cancelTimer != nil {
		t.cancelTimer()
		t.cancelTimer = nil
	}

	if wait > 0 && c != nil {

		t.cancelTimer = c.After(wait, func() {
			if t.window != 0 {
				t.sync(theme)
			}
		})
	}
	if targetID == 0 || targetText == "" {
		t.hide()
		return
	}
	rect, ok := t.rects[targetID]
	if !ok || rect.W <= 0 || rect.H <= 0 {
		t.hide()
		return
	}
	if err := t.ensureBitmap(targetText); err != nil {
		return
	}
	alpha := byte(255)
	if !reduceMotion && !warm && spec.FadeDuration > 0 {
		elapsed := now.Sub(t.state.shownAt)
		if elapsed < spec.FadeDuration {
			progress := float32(elapsed) / float32(spec.FadeDuration)
			eased := easeOutCubic(progress)
			alpha = byte(math.Round(float64(eased * 255)))
			if c != nil {

				t.cancelTimer = c.After(16*time.Millisecond, func() {
					if t.window != 0 {
						t.sync(theme)
					}
				})
			}
		}
	}
	t.present(rect, alpha)
}

func (m *hintStateMachine) step(items []toolbarItemState, now time.Time, delay, warmWindow time.Duration) (id uint64, text string, wait time.Duration, warm bool) {
	if m.shownID != 0 {
		m.lastShownAt = now
	}
	var hoverID, focusID uint64
	labels := make(map[uint64]string, len(items))
	for _, it := range items {
		labels[it.id] = it.label
		if it.pressed {
			m.dismissedID = it.id
			if m.forcedID == it.id {
				m.forcedID = 0
				m.forcedText = ""
			}
		}
		if it.hovered && hoverID == 0 {
			hoverID = it.id
		}
		if it.focused && focusID == 0 {
			focusID = it.id
		}
	}
	if hoverID != m.hoverID {
		m.hoverID, m.hoverSince = hoverID, now
	}
	if focusID != m.focusID {
		m.focusID, m.focusSince = focusID, now
	}
	if m.dismissedID != hoverID && m.dismissedID != focusID {
		m.dismissedID = 0
	}
	if hoverID == m.dismissedID {
		hoverID = 0
	}
	if focusID == m.dismissedID {
		focusID = 0
	}

	if m.forcedID != 0 {
		if (hoverID != 0 && hoverID != m.forcedID) || (focusID != 0 && focusID != m.forcedID) {
			m.forcedID = 0
			m.forcedText = ""
		} else {
			if m.shownID != m.forcedID || m.shownText != m.forcedText {
				m.shownID = m.forcedID
				m.shownText = m.forcedText
				m.shownAt = now
			}
			return m.shownID, m.shownText, 0, true
		}
	}

	prevID := m.shownID
	switch {
	case focusID != 0 && (hoverID == 0 || !m.focusSince.Before(m.hoverSince)):
		text = labels[focusID]
		if text != "" {
			if prevID != focusID || m.shownText != text {
				m.shownID = focusID
				m.shownText = text
				m.shownAt = now
			}
			return focusID, text, 0, prevID != 0
		}
	case hoverID != 0:
		text = labels[hoverID]
		if text != "" {
			isWarm := !m.lastShownAt.IsZero() && m.hoverSince.Sub(m.lastShownAt) <= warmWindow
			if prevID == hoverID {
				m.shownText = text
				return hoverID, text, 0, false
			}
			if !isWarm {
				if rem := delay - now.Sub(m.hoverSince); rem > 0 {
					m.shownID = 0
					m.shownText = ""
					return 0, "", rem, false
				}
			}
			m.shownID = hoverID
			m.shownText = text
			m.shownAt = now
			return hoverID, text, 0, isWarm
		}
	}
	m.shownID = 0
	m.shownText = ""
	return 0, "", 0, false
}

func easeOutCubic(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	u := 1 - t
	return 1 - u*u*u
}

func (t *toolbarTooltip) hide() {
	if t == nil || !t.visible {
		return
	}
	t.visible = false
	t.lastAlpha = 0
	if t.window != 0 {
		procShowWindow.Call(t.window, swHide)
	}
}

func (t *toolbarTooltip) freeBitmap() {
	// Release the DC first so the selected bitmap can be deleted immediately.
	if t.memDC != 0 {
		procDeleteDC.Call(t.memDC)
		t.memDC = 0
	}
	if t.hbmp != 0 {
		procDeleteObject.Call(t.hbmp)
		t.hbmp = 0
	}
}

func (t *toolbarTooltip) close() {
	if t == nil {
		return
	}
	if t.cancelTimer != nil {
		t.cancelTimer()
		t.cancelTimer = nil
	}
	t.hide()
	if t.window != 0 {
		procDestroyWindow.Call(t.window)
		t.window = 0
	}
	t.freeBitmap()
	t.rects = nil
}

// Show a launch failure in the existing layered popup without resizing the
// compact toolbar or hiding the selected text behind a second dialog.
func (t *toolbarTooltip) showMessage(id uint64, message string) {
	if t == nil || id == 0 || message == "" {
		return
	}
	t.state.forcedID = id
	t.state.forcedText = message
	t.state.shownID = id
	t.state.shownText = message
	t.state.shownAt = time.Now()
	rect, ok := t.rects[id]
	if !ok || rect.W <= 0 || rect.H <= 0 {
		return
	}
	if err := t.ensureBitmap(message); err == nil {
		t.present(rect, 255)
	}
}

func (t *toolbarTooltip) ensureBitmap(text string) error {
	if t.hbmp != 0 && t.renderedText == text && t.renderedDPI == t.dpi &&
		t.renderedDark == t.themeDark && t.renderedFS == t.fontScale && t.renderedHC == t.highContrast {
		return nil
	}
	t.freeBitmap()
	dpi := float32(t.dpi)
	if dpi <= 0 {
		dpi = 96
	}
	scale := dpi / 96
	fontScale := t.fontScale
	if fontScale <= 0 {
		fontScale = 1
	}
	memDC, hbmp, winW, winH, pillW, pillH, shadowPad, err := renderHintBitmap(
		text, scale, fontScale, t.themeDark, t.highContrast,
	)
	if err != nil {
		return err
	}
	t.memDC = memDC
	t.hbmp = hbmp
	t.winW = winW
	t.winH = winH
	t.pillW = pillW
	t.pillH = pillH
	t.shadowPad = shadowPad
	t.renderedText = text
	t.renderedDPI = t.dpi
	t.renderedDark = t.themeDark
	t.renderedFS = t.fontScale
	t.renderedHC = t.highContrast
	return nil
}

func (t *toolbarTooltip) present(rect ui.Rect, alpha byte) {
	if t.window == 0 || t.memDC == 0 {
		return
	}
	scale := float32(t.dpi) / 96
	if scale <= 0 {
		scale = 1
	}
	tl := winPoint{
		X: int32(math.Round(float64(rect.X * scale))),
		Y: int32(math.Round(float64(rect.Y * scale))),
	}
	br := winPoint{
		X: int32(math.Round(float64((rect.X + rect.W) * scale))),
		Y: int32(math.Round(float64((rect.Y + rect.H) * scale))),
	}
	procClientToScreen.Call(t.target, uintptr(unsafe.Pointer(&tl)))
	procClientToScreen.Call(t.target, uintptr(unsafe.Pointer(&br)))
	anchor := winRect{Left: tl.X, Top: tl.Y, Right: br.X, Bottom: br.Y}
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&anchor)), monitorNearest)
	work := winRect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	if mon != 0 {
		var mi monitorInfo
		mi.size = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			work = mi.work
		}
	}
	spec := hint.Spec()
	offsetPx := int32(math.Round(float64(spec.Offset * scale)))
	marginPx := int32(math.Round(float64(8 * scale)))
	px, py := placeHintRect(anchor, work, t.pillW, t.pillH, offsetPx, marginPx)
	dst := winPoint{X: px - t.shadowPad, Y: py - t.shadowPad}
	src := winPoint{X: 0, Y: 0}
	sz := winSize{W: t.winW, H: t.winH}
	blend := blendFunction{
		BlendOp:             acSrcOver,
		SourceConstantAlpha: alpha,
		AlphaFormat:         acSrcAlpha,
	}
	procUpdateLayeredWnd.Call(
		t.window, 0,
		uintptr(unsafe.Pointer(&dst)),
		uintptr(unsafe.Pointer(&sz)),
		t.memDC,
		uintptr(unsafe.Pointer(&src)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ulwAlpha,
	)
	if !t.visible {
		procShowWindow.Call(t.window, swShowNoActivate)
		t.visible = true
	}
	t.lastAlpha = alpha
}

func placeHintRect(anchor, work winRect, pillW, pillH, offsetPx, marginPx int32) (x, y int32) {
	centerX := (anchor.Left + anchor.Right) / 2
	x = centerX - pillW/2
	minX := work.Left + marginPx
	maxX := work.Right - marginPx - pillW
	if maxX < minX {
		x = work.Left
	} else {
		if x < minX {
			x = minX
		}
		if x > maxX {
			x = maxX
		}
	}
	aboveY := anchor.Top - offsetPx - pillH
	belowY := anchor.Bottom + offsetPx
	aboveOverflow := work.Top + marginPx - aboveY
	if aboveOverflow <= 0 {
		return x, aboveY
	}
	belowOverflow := (belowY + pillH) - (work.Bottom - marginPx)
	if belowOverflow <= 0 || belowOverflow < aboveOverflow {
		return x, belowY
	}
	return x, aboveY
}

func renderHintBitmap(text string, scale, fontScale float32, dark, highContrast bool) (memDC, hbmp uintptr, winW, winH, pillW, pillH, shadowPad int32, err error) {
	spec := hint.Spec()
	bgCol, fgCol, borderCol := hint.Colors(dark)
	if highContrast {
		borderCol = fgCol.Alpha(0.75)
	}
	_, shadowOffY, shadowBlur, _, shadowCol := hint.Shadow(dark)

	padX := float32(math.Round(float64(spec.PaddingX * scale)))
	padY := float32(math.Round(float64(spec.PaddingY * scale)))
	radius := spec.Radius * scale

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法获取屏幕绘制上下文")
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ = procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法创建内存绘制上下文")
	}
	cleanupDC := true
	defer func(dc uintptr) {
		// Keep the allocated handle even when named error returns clear it.
		if cleanupDC {
			procDeleteDC.Call(dc)
		}
	}(memDC)

	textImage, ink, measuredW, measuredH, err := renderHintText(text, scale, fontScale, fgCol)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	textW := float32(math.Ceil(float64(measuredW * scale)))
	if textW < 1 {
		textW = 1
	}
	minLineH := float32(math.Ceil(float64(spec.FontSize * scale * fontScale * spec.LineHeight)))
	textH := float32(math.Ceil(float64(measuredH * scale)))
	if textH < minLineH {
		textH = minLineH
	}

	pillW = int32(textW + 2*padX)
	pillH = int32(textH + 2*padY)
	boxRadius := int(math.Round(float64(shadowBlur * 0.45 * scale)))
	if boxRadius < 1 {
		boxRadius = 1
	}
	shadowOffYPx := int(math.Round(float64(shadowOffY * scale)))
	shadowPad = int32(boxRadius*3 + int(math.Abs(float64(shadowOffYPx))) + 2)
	winW = pillW + 2*shadowPad
	winH = pillH + 2*shadowPad

	var bi bitmapInfo
	bi.header = bitmapInfoHeader{
		size:     uint32(unsafe.Sizeof(bi.header)),
		width:    winW,
		height:   -winH,
		planes:   1,
		bitCount: 32,
	}
	var bitsPtr unsafe.Pointer
	hbmp, _, _ = procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if hbmp == 0 || bitsPtr == nil {
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法分配工具提示位图")
	}
	cleanupBmp := true
	previousBitmap, _, _ := procSelectObject.Call(memDC, hbmp)
	defer func(dc, bitmap uintptr) {
		if cleanupBmp {
			procSelectObject.Call(dc, previousBitmap)
			procDeleteObject.Call(bitmap)
		}
	}(memDC, hbmp)

	pixels := unsafe.Slice((*byte)(bitsPtr), int(winW)*int(winH)*4)
	paintHintSurface(pixels, int(winW), int(winH), int(shadowPad), int(pillW), int(pillH),
		radius, spec.BorderWidth*scale, boxRadius, shadowOffYPx, bgCol, borderCol, shadowCol)

	drawHintPixels(pixels, int(winW), int(winH), textImage, ink,
		int(math.Round(float64(float32(shadowPad)+padX))),
		int(math.Round(float64(float32(shadowPad)+(float32(pillH)-textH)/2-2*scale))))

	cleanupDC = false
	cleanupBmp = false
	return memDC, hbmp, winW, winH, pillW, pillH, shadowPad, nil
}

// paintHintSurface renders an antialiased rounded pill with a scaled border
// and a 3-pass Gaussian-approximated soft elevation shadow in premultiplied BGRA.
func paintHintSurface(pixels []byte, w, h, pad, pillW, pillH int, radius, borderWidth float32, blurR, shadowOffY int, bg, border, shadow s.Color) {
	clear(pixels)
	cx := float32(pad) + float32(pillW)/2
	cy := float32(pad) + float32(pillH)/2
	halfW := float32(pillW) / 2
	halfH := float32(pillH) / 2
	if radius > halfH {
		radius = halfH
	}

	// Build shadow alpha mask centered at the pill, then run 3-pass separable box blur.
	mask := make([]float32, w*h)
	tmp := make([]float32, w*h)
	for y := pad; y < pad+pillH; y++ {
		for x := pad; x < pad+pillW; x++ {
			d := roundedRectSDF(float32(x)+0.5-cx, float32(y)+0.5-cy, halfW, halfH, radius)
			if d < 0.5 {
				cov := float32(1)
				if d > -0.5 {
					cov = 0.5 - d
				}
				mask[y*w+x] = cov
			}
		}
	}
	for pass := 0; pass < 3; pass++ {
		boxBlurH(mask, tmp, w, h, blurR)
		boxBlurV(tmp, mask, w, h, blurR)
	}

	shA := float32(shadow.A) / 255
	shR := float32(shadow.R) / 255
	shG := float32(shadow.G) / 255
	shB := float32(shadow.B) / 255

	bgR := float32(bg.R) / 255
	bgG := float32(bg.G) / 255
	bgB := float32(bg.B) / 255

	bdA := float32(border.A) / 255
	bdR := float32(border.R) / 255
	bdG := float32(border.G) / 255
	bdB := float32(border.B) / 255
	// Composite border color over opaque bg when border carries alpha.
	bdOnBgR := bdR*bdA + bgR*(1-bdA)
	bdOnBgG := bdG*bdA + bgG*(1-bdA)
	bdOnBgB := bdB*bdA + bgB*(1-bdA)

	for y := 0; y < h; y++ {
		sy := y - shadowOffY
		for x := 0; x < w; x++ {
			var sa float32
			if sy >= 0 && sy < h {
				sa = mask[sy*w+x] * shA
			}
			outR, outG, outB, outA := shR*sa, shG*sa, shB*sa, sa

			d := roundedRectSDF(float32(x)+0.5-cx, float32(y)+0.5-cy, halfW, halfH, radius)
			if d < 0.5 {
				outerCov := float32(1)
				if d > -0.5 {
					outerCov = 0.5 - d
				}
				// Scale the shared border width with the surface, keeping a one
				// physical pixel antialias band at the inner edge.
				var pillR, pillG, pillB float32
				if d >= -borderWidth+0.5 {
					pillR, pillG, pillB = bdOnBgR, bdOnBgG, bdOnBgB
				} else if d > -borderWidth-0.5 {
					t := d + borderWidth + 0.5
					pillR = bgR*(1-t) + bdOnBgR*t
					pillG = bgG*(1-t) + bdOnBgG*t
					pillB = bgB*(1-t) + bdOnBgB*t
				} else {
					pillR, pillG, pillB = bgR, bgG, bgB
				}
				inv := 1 - outerCov
				outR = pillR*outerCov + outR*inv
				outG = pillG*outerCov + outG*inv
				outB = pillB*outerCov + outB*inv
				outA = outerCov + outA*inv
			}

			idx := (y*w + x) * 4
			pixels[idx+0] = clampByte(outB * 255)
			pixels[idx+1] = clampByte(outG * 255)
			pixels[idx+2] = clampByte(outR * 255)
			pixels[idx+3] = clampByte(outA * 255)
		}
	}
}

func roundedRectSDF(px, py, halfW, halfH, radius float32) float32 {
	qx := float32(math.Abs(float64(px))) - halfW + radius
	qy := float32(math.Abs(float64(py))) - halfH + radius
	ox := max(qx, 0)
	oy := max(qy, 0)
	outside := float32(math.Hypot(float64(ox), float64(oy)))
	inside := min(max(qx, qy), 0)
	return outside + inside - radius
}

func boxBlurH(src, dst []float32, w, h, r int) {
	inv := 1 / float32(2*r+1)
	for y := 0; y < h; y++ {
		row := y * w
		var sum float32
		for k := -r; k <= r; k++ {
			if k >= 0 && k < w {
				sum += src[row+k]
			}
		}
		for x := 0; x < w; x++ {
			dst[row+x] = sum * inv
			if x-r >= 0 {
				sum -= src[row+x-r]
			}
			if x+r+1 < w {
				sum += src[row+x+r+1]
			}
		}
	}
}

func boxBlurV(src, dst []float32, w, h, r int) {
	inv := 1 / float32(2*r+1)
	for x := 0; x < w; x++ {
		var sum float32
		for k := -r; k <= r; k++ {
			if k >= 0 && k < h {
				sum += src[k*w+x]
			}
		}
		for y := 0; y < h; y++ {
			dst[y*w+x] = sum * inv
			if y-r >= 0 {
				sum -= src[(y-r)*w+x]
			}
			if y+r+1 < h {
				sum += src[(y+r+1)*w+x]
			}
		}
	}
}

func clampByte(v float32) byte {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(math.Round(float64(v)))
}

func (c *Controller) toolbarHint(button ui.Element, label string, theme *ui.Theme) {
	if !c.Toolbar {
		return
	}
	if c.Window == nil {
		hint.Attach(button, label)
		return
	}
	if c.tooltip == nil {
		var err error
		c.tooltip, err = newToolbarTooltip(c.Window.NativeHandle(), theme)
		if err != nil {
			c.Panel.Error = err.Error()
			return
		}
	}
	id := button.ID()

	var hovered, pressed bool
	syncHint := func() {
		if c.Toolbar && c.tooltip != nil {
			c.tooltip.recordFrameItem(id, label, hovered, button.FocusVisible(), pressed)
			c.tooltip.sync(theme)
		}
	}
	button.OnHover(func(in bool) { hovered = in; syncHint() }).OnPress(func(down bool) { pressed = down; syncHint() }).OnFocus(func(bool) { syncHint() })
	button.DrawOver(func(_ *ui.Painter, rect ui.Rect) {
		if c.Toolbar && c.tooltip != nil {
			c.tooltip.recordRect(id, rect)
		}
	})
}
