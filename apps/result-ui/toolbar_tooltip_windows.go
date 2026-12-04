package resultui

import (
	"errors"
	"math"
	"sync"
	"syscall"
	"time"
	"unsafe"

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

	pixelFormat32bppPARGB          = 0x000E200B
	textRenderingHintAntiAliasGrid = 3
	stringFormatFlagsLineLimit     = 0x00002000
	stringAlignmentNear            = 0
	stringAlignmentCenter          = 1
	stringTrimmingEllipsisWord     = 4
)

var (
	tooltipGDI32   = windows.NewLazySystemDLL("gdi32.dll")
	tooltipGDIPlus = windows.NewLazySystemDLL("gdiplus.dll")

	procRegisterClassExW  = frameUser.NewProc("RegisterClassExW")
	procDefWindowProcW    = frameUser.NewProc("DefWindowProcW")
	procCreateWindowExW   = frameUser.NewProc("CreateWindowExW")
	procDestroyWindow     = frameUser.NewProc("DestroyWindow")
	procShowWindow        = frameUser.NewProc("ShowWindow")
	procUpdateLayeredWnd  = frameUser.NewProc("UpdateLayeredWindow")
	procClientToScreen    = frameUser.NewProc("ClientToScreen")
	procMonitorFromRect   = frameUser.NewProc("MonitorFromRect")
	procGetMonitorInfoW   = frameUser.NewProc("GetMonitorInfoW")
	procGetDC             = frameUser.NewProc("GetDC")
	procReleaseDC         = frameUser.NewProc("ReleaseDC")
	procCreateCompatibleDC = tooltipGDI32.NewProc("CreateCompatibleDC")
	procDeleteDC          = tooltipGDI32.NewProc("DeleteDC")
	procCreateDIBSection  = tooltipGDI32.NewProc("CreateDIBSection")
	procSelectObject      = tooltipGDI32.NewProc("SelectObject")
	procDeleteObject      = tooltipGDI32.NewProc("DeleteObject")

	procGdiplusStartup              = tooltipGDIPlus.NewProc("GdiplusStartup")
	procGdipCreateBitmapFromScan0   = tooltipGDIPlus.NewProc("GdipCreateBitmapFromScan0")
	procGdipDisposeImage            = tooltipGDIPlus.NewProc("GdipDisposeImage")
	procGdipGetImageGraphicsContext = tooltipGDIPlus.NewProc("GdipGetImageGraphicsContext")
	procGdipDeleteGraphics          = tooltipGDIPlus.NewProc("GdipDeleteGraphics")
	procGdipSetTextRenderingHint    = tooltipGDIPlus.NewProc("GdipSetTextRenderingHint")
	procGdipCreateFontFromLogfontW  = tooltipGDIPlus.NewProc("GdipCreateFontFromLogfontW")
	procGdipDeleteFont              = tooltipGDIPlus.NewProc("GdipDeleteFont")
	procGdipTypographicFormat       = tooltipGDIPlus.NewProc("GdipStringFormatGetGenericTypographic")
	procGdipCloneStringFormat       = tooltipGDIPlus.NewProc("GdipCloneStringFormat")
	procGdipSetStringFormatFlags    = tooltipGDIPlus.NewProc("GdipSetStringFormatFlags")
	procGdipSetStringFormatAlign    = tooltipGDIPlus.NewProc("GdipSetStringFormatAlign")
	procGdipSetStringFormatLineAlign = tooltipGDIPlus.NewProc("GdipSetStringFormatLineAlign")
	procGdipSetStringFormatTrimming = tooltipGDIPlus.NewProc("GdipSetStringFormatTrimming")
	procGdipDeleteStringFormat      = tooltipGDIPlus.NewProc("GdipDeleteStringFormat")
	procGdipMeasureString           = tooltipGDIPlus.NewProc("GdipMeasureString")
	procGdipDrawString              = tooltipGDIPlus.NewProc("GdipDrawString")
	procGdipCreateSolidFill         = tooltipGDIPlus.NewProc("GdipCreateSolidFill")
	procGdipDeleteBrush             = tooltipGDIPlus.NewProc("GdipDeleteBrush")
)

var (
	hintClassOnce    sync.Once
	hintClassErr     error
	hintWndProcPtr   uintptr
	gdipStartupOnce  sync.Once
	gdipStartupErr   error
	gdipStartupToken uintptr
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

type logfontW struct {
	height, width, escapement, orientation, weight                                     int32
	italic, underline, strikeout, charset, outPrecision, clipPrecision, quality, pitch byte
	face                                                                               [32]uint16
}

type gpRectF struct{ X, Y, W, H float32 }

type gdiplusStartupInput struct {
	version                uint32
	debugEventCallback     uintptr
	suppressBgThread       int32
	suppressExternalCodecs int32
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

	rects      map[uint64]ui.Rect
	frameItems []toolbarItemState
	state      hintStateMachine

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

func ensureGdiplus() error {
	gdipStartupOnce.Do(func() {
		in := gdiplusStartupInput{version: 1}
		status, _, err := procGdiplusStartup.Call(
			uintptr(unsafe.Pointer(&gdipStartupToken)),
			uintptr(unsafe.Pointer(&in)),
			0,
		)
		if status != 0 {
			if err != nil && err != syscall.Errno(0) {
				gdipStartupErr = err
			} else {
				gdipStartupErr = errors.New("无法初始化 GDI+")
			}
		}
	})
	return gdipStartupErr
}

// A native layered popup owns its own window so it can render soft shadows and
// extend beyond the 44-DIP selection toolbar without taking focus.
func newToolbarTooltip(owner uintptr, t *ui.Theme) (*toolbarTooltip, error) {
	if err := ensureHintPopupClass(); err != nil {
		return nil, err
	}
	if err := ensureGdiplus(); err != nil {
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
	t.frameItems = append(t.frameItems, toolbarItemState{
		id:      id,
		label:   label,
		hovered: hovered,
		focused: focused,
		pressed: pressed,
	})
}

func (t *toolbarTooltip) sync(c *ui.Context, theme *ui.Theme) {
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
	t.frameItems = t.frameItems[:0]

	if wait > 0 && c != nil {
		c.After(wait)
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
				c.After(16 * time.Millisecond)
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
	if t.hbmp != 0 {
		procDeleteObject.Call(t.hbmp)
		t.hbmp = 0
	}
	if t.memDC != 0 {
		procDeleteDC.Call(t.memDC)
		t.memDC = 0
	}
}

func (t *toolbarTooltip) close() {
	if t == nil {
		return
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
	if err = ensureGdiplus(); err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}
	spec := hint.Spec()
	bgCol, fgCol, borderCol := hint.Colors(dark)
	if highContrast {
		borderCol = fgCol.Alpha(0.75)
	}
	_, shadowOffY, shadowBlur, _, shadowCol := hint.Shadow(dark)

	fontSizePx := spec.FontSize * scale * fontScale
	padX := float32(math.Round(float64(spec.PaddingX * scale)))
	padY := float32(math.Round(float64(spec.PaddingY * scale)))
	radius := spec.Radius * scale
	maxTextW := spec.MaxWidth*scale - 2*padX
	if maxTextW < 80*scale {
		maxTextW = 80 * scale
	}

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
	defer func() {
		if cleanupDC && memDC != 0 {
			procDeleteDC.Call(memDC)
		}
	}()

	gpFont, err := createHintFont(memDC, fontSizePx)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}
	defer procGdipDeleteFont.Call(gpFont)

	gpFmt, err := createHintStringFormat()
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}
	defer procGdipDeleteStringFormat.Call(gpFmt)

	utf16Text, err := windows.UTF16FromString(text)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}
	// GdipMeasureString / GdipDrawString take UTF-16 length excluding trailing NUL.
	textLen := int32(len(utf16Text) - 1)
	if textLen < 0 {
		textLen = 0
	}

	// Measure with a temporary 1x1 PARGB bitmap graphics context.
	var tmpBits [4]byte
	var tmpBmp, tmpGfx uintptr
	if st, _, _ := procGdipCreateBitmapFromScan0.Call(1, 1, 4, pixelFormat32bppPARGB, uintptr(unsafe.Pointer(&tmpBits[0])), uintptr(unsafe.Pointer(&tmpBmp))); st != 0 {
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法创建文本测量位图")
	}
	if st, _, _ := procGdipGetImageGraphicsContext.Call(tmpBmp, uintptr(unsafe.Pointer(&tmpGfx))); st != 0 {
		procGdipDisposeImage.Call(tmpBmp)
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法创建文本测量上下文")
	}
	procGdipSetTextRenderingHint.Call(tmpGfx, textRenderingHintAntiAliasGrid)
	layoutRect := gpRectF{X: 0, Y: 0, W: maxTextW, H: 10000}
	var measured gpRectF
	var codepoints, lines int32
	procGdipMeasureString.Call(
		tmpGfx,
		uintptr(unsafe.Pointer(&utf16Text[0])),
		uintptr(textLen),
		gpFont,
		uintptr(unsafe.Pointer(&layoutRect)),
		gpFmt,
		uintptr(unsafe.Pointer(&measured)),
		uintptr(unsafe.Pointer(&codepoints)),
		uintptr(unsafe.Pointer(&lines)),
	)
	procGdipDeleteGraphics.Call(tmpGfx)
	procGdipDisposeImage.Call(tmpBmp)

	textW := float32(math.Ceil(float64(measured.W)))
	if textW < 1 {
		textW = 1
	}
	minLineH := float32(math.Ceil(float64(fontSizePx * spec.LineHeight)))
	textH := float32(math.Ceil(float64(measured.H)))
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
	defer func() {
		if cleanupBmp && hbmp != 0 {
			procDeleteObject.Call(hbmp)
		}
	}()
	procSelectObject.Call(memDC, hbmp)

	pixels := unsafe.Slice((*byte)(bitsPtr), int(winW)*int(winH)*4)
	paintHintSurface(pixels, int(winW), int(winH), int(shadowPad), int(pillW), int(pillH),
		radius, spec.BorderWidth*scale, boxRadius, shadowOffYPx, bgCol, borderCol, shadowCol)

	var gpBmp, gpGfx, gpBrush uintptr
	if st, _, _ := procGdipCreateBitmapFromScan0.Call(
		uintptr(winW), uintptr(winH), uintptr(winW*4), pixelFormat32bppPARGB, uintptr(bitsPtr), uintptr(unsafe.Pointer(&gpBmp)),
	); st != 0 {
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法绑定工具提示位图")
	}
	defer procGdipDisposeImage.Call(gpBmp)
	if st, _, _ := procGdipGetImageGraphicsContext.Call(gpBmp, uintptr(unsafe.Pointer(&gpGfx))); st != 0 {
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法创建工具提示图形上下文")
	}
	defer procGdipDeleteGraphics.Call(gpGfx)
	procGdipSetTextRenderingHint.Call(gpGfx, textRenderingHintAntiAliasGrid)

	argb := uint32(fgCol.A)<<24 | uint32(fgCol.R)<<16 | uint32(fgCol.G)<<8 | uint32(fgCol.B)
	if st, _, _ := procGdipCreateSolidFill.Call(uintptr(argb), uintptr(unsafe.Pointer(&gpBrush))); st != 0 {
		return 0, 0, 0, 0, 0, 0, 0, errors.New("无法创建文本画刷")
	}
	defer procGdipDeleteBrush.Call(gpBrush)

	drawRect := gpRectF{
		X: float32(shadowPad) + padX,
		Y: float32(shadowPad) + (float32(pillH)-measured.H)/2,
		W: textW + 2,
		H: measured.H + 2,
	}
	procGdipDrawString.Call(
		gpGfx,
		uintptr(unsafe.Pointer(&utf16Text[0])),
		uintptr(textLen),
		gpFont,
		uintptr(unsafe.Pointer(&drawRect)),
		gpFmt,
		gpBrush,
	)

	cleanupDC = false
	cleanupBmp = false
	return memDC, hbmp, winW, winH, pillW, pillH, shadowPad, nil
}

func createHintFont(hdc uintptr, sizePx float32) (uintptr, error) {
	lf := logfontW{
		height:  -int32(math.Round(float64(sizePx))),
		weight:  int32(hint.Spec().FontWeight),
		charset: 1,
		quality: 5,
	}
	for _, face := range []string{hint.Spec().FontFamily, "Segoe UI"} {
		u16, err := windows.UTF16FromString(face)
		if err != nil {
			continue
		}
		copy(lf.face[:], u16)
		var font uintptr
		if st, _, _ := procGdipCreateFontFromLogfontW.Call(hdc, uintptr(unsafe.Pointer(&lf)), uintptr(unsafe.Pointer(&font))); st == 0 && font != 0 {
			return font, nil
		}
	}
	return 0, errors.New("无法创建工具提示字体")
}

func createHintStringFormat() (uintptr, error) {
	var base, cloned uintptr
	if st, _, _ := procGdipTypographicFormat.Call(uintptr(unsafe.Pointer(&base))); st != 0 || base == 0 {
		return 0, errors.New("无法获取排版格式")
	}
	if st, _, _ := procGdipCloneStringFormat.Call(base, uintptr(unsafe.Pointer(&cloned))); st != 0 || cloned == 0 {
		return 0, errors.New("无法复制排版格式")
	}
	procGdipSetStringFormatFlags.Call(cloned, stringFormatFlagsLineLimit)
	procGdipSetStringFormatAlign.Call(cloned, stringAlignmentNear)
	procGdipSetStringFormatLineAlign.Call(cloned, stringAlignmentNear)
	procGdipSetStringFormatTrimming.Call(cloned, stringTrimmingEllipsisWord)
	return cloned, nil
}

// paintHintSurface renders an antialiased rounded pill with a scaled border
// and a 3-pass Gaussian-approximated soft elevation shadow in premultiplied BGRA.
func paintHintSurface(pixels []byte, w, h, pad, pillW, pillH int, radius, borderWidth float32, blurR, shadowOffY int, bg, border, shadow ui.Color) {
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

func (c *Controller) toolbarHint(context *ui.Context, button ui.Element, label string, theme *ui.Theme) {
	if !c.Toolbar {
		return
	}
	if c.Window == nil {
		hint.Attach(context, button, label)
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
	c.tooltip.recordFrameItem(id, label, button.Hovered(), button.FocusVisible(), button.Pressed())
	button.DrawOver(func(_ *ui.Painter, rect ui.Rect) {
		if c.Toolbar && c.tooltip != nil {
			c.tooltip.recordRect(id, rect)
		}
	})
}
