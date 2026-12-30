//! Read-only UIA selection retrieval. Supports both one-shot stdin/stdout and
//! `--session` line-delimited mode so the Host can reuse a warm COM/UIA client
//! while still keeping external providers isolated inside a killable Job Object.
#![cfg_attr(target_os = "windows", windows_subsystem = "windows")]
use serde::{Deserialize, Serialize};
use std::io::{BufRead, BufReader, Read, Write};
use std::sync::mpsc::{sync_channel, SyncSender};
use std::time::{Duration, Instant};
use windows::Win32::{
    Foundation::{E_NOTIMPL, HWND, POINT},
    System::{Com::*, Ole::*, Variant::{VARIANT, VT_ARRAY, VT_BSTR, VT_DISPATCH, VT_I4, VT_R8, VT_UNKNOWN, VariantClear}},
    UI::{Accessibility::*, WindowsAndMessaging::*},
};
use windows_core::Interface;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Request {
    window: u64,
    pid: u32,
    #[serde(default)]
    point: Option<[f64; 2]>,
    #[serde(default)]
    origin: Option<[f64; 2]>,
    #[serde(default)]
    drag: bool,
    #[serde(default)]
    manual: bool,
    #[serde(default)]
    select_all: bool,
    #[serde(default)]
    text_cursor: bool,
    #[serde(default)]
    standard_cursor: bool,
    #[serde(default)]
    cursor_sampled: bool,
    #[serde(default)]
    wake: bool,
}
#[derive(Serialize)]
struct Reply {
    status: &'static str,
    #[serde(skip_serializing_if = "Option::is_none")]
    text: Option<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    rectangles: Vec<[f64; 4]>,
}

// Candidate failures are combined separately from COM calls so a provider's
// empty focus can be tested independently of the pointer's actual target.
#[derive(Default)]
struct CandidateFailures(Option<&'static str>);
impl CandidateFailures {
    fn record(&mut self, primary: bool, status: &'static str) {
        if status == "non_text" {
            self.0 = Some("non_text");
            return;
        }
        if self.0 == Some("non_text") {
            return;
        }
        if primary || self.0.is_none() {
            self.0 = Some(status);
        }
    }
    fn status(&self) -> &'static str { self.0.unwrap_or("unsupported") }
}
impl Reply {
    fn status(status: &'static str) -> Self {
        Self { status, text: None, rectangles: vec![] }
    }
}
struct Apartment;
impl Drop for Apartment {
    fn drop(&mut self) { unsafe { CoUninitialize() } }
}
struct Array(*mut SAFEARRAY);
impl Drop for Array {
    fn drop(&mut self) { unsafe { let _ = SafeArrayDestroy(self.0); } }
}

#[windows_core::implement(IUIAutomationStructureChangedEventHandler)]
struct StructureChanged(SyncSender<()>);
impl IUIAutomationStructureChangedEventHandler_Impl for StructureChanged_Impl {
    fn HandleStructureChangedEvent(&self, _: windows_core::Ref<IUIAutomationElement>, _: StructureChangeType, _: *const SAFEARRAY) -> windows_core::Result<()> {
        let _ = self.0.try_send(());
        Ok(())
    }
}
struct Subscription {
    automation: IUIAutomation,
    root: IUIAutomationElement,
    handler: IUIAutomationStructureChangedEventHandler,
}
impl Drop for Subscription {
    fn drop(&mut self) {
        unsafe { let _ = self.automation.RemoveStructureChangedEventHandler(&self.root, &self.handler); }
    }
}

fn source_current(request: &Request) -> bool {
    unsafe {
        let window = HWND(request.window as *mut _);
        let mut pid = 0;
        request.pid != 0 && request.window != 0 && IsWindow(Some(window)).as_bool()
            && GetForegroundWindow() == window
            && GetWindowThreadProcessId(window, Some(&mut pid)) != 0 && pid == request.pid
    }
}

// Chromium and Electron windows keep their accessibility tree dormant until a
// client queries WM_GETOBJECT (OBJID_CLIENT). Probing the pointer/root window
// during mouse-down wakes the document while the user is still dragging.
fn wake_chromium_accessibility(window: HWND, point: Option<[f64; 2]>) {
    unsafe {
        let mut targets = [HWND::default(); 2];
        let mut count = 0usize;
        if let Some([x, y]) = point {
            if x.is_finite() && y.is_finite() {
                let hit = WindowFromPoint(POINT { x: x as i32, y: y as i32 });
                if !hit.is_invalid() && GetAncestor(hit, GA_ROOT) == window {
                    targets[count] = hit;
                    count += 1;
                }
            }
        }
        if !window.is_invalid() && (count == 0 || targets[0] != window) {
            targets[count] = window;
            count += 1;
        }
        for target in &targets[..count] {
            let mut class_buf = [0u16; 128];
            let len = GetClassNameW(*target, &mut class_buf);
            if len <= 0 { continue }
            let class_name = String::from_utf16_lossy(&class_buf[..len as usize]);
            if !class_name.to_ascii_lowercase().starts_with("chrome_") { continue }
            let mut accessible: Option<IAccessible> = None;
            let _ = AccessibleObjectFromWindow(
                *target,
                OBJID_CLIENT.0 as u32,
                &IAccessible::IID,
                (&mut accessible as *mut Option<IAccessible>).cast(),
            );
            break;
        }
    }
}

// UIA TextPattern providers emit U+FFFC for inline objects (icons, emojis) and
// Chromium wraps the marker in line breaks. Strip the marker and at most one
// adjacent line break on each side while preserving genuine paragraph breaks.
fn clean_object_replacement_chars(input: &str) -> String {
    if !input.contains('\u{FFFC}') {
        return input.to_string();
    }
    let chars: Vec<char> = input.chars().collect();
    let mut cleaned = String::with_capacity(input.len());
    let mut i = 0;
    while i < chars.len() {
        if chars[i] != '\u{FFFC}' {
            cleaned.push(chars[i]);
            i += 1;
            continue;
        }
        if cleaned.ends_with('\n') {
            cleaned.pop();
            if cleaned.ends_with('\r') {
                cleaned.pop();
            }
        } else if cleaned.ends_with('\r') {
            cleaned.pop();
        }
        i += 1;
        if i < chars.len() && chars[i] == '\r' {
            i += 1;
            if i < chars.len() && chars[i] == '\n' {
                i += 1;
            }
        } else if i < chars.len() && chars[i] == '\n' {
            i += 1;
        }
    }
    cleaned
}

// Some providers register only TextPattern2 (10024) without TextPattern (10014).
// IUIAutomationTextPattern2 inherits from IUIAutomationTextPattern, so both can
// be consumed through the same interface.
unsafe fn get_text_pattern(element: &IUIAutomationElement) -> Option<IUIAutomationTextPattern> {
    if let Ok(pattern) = unsafe { element.GetCurrentPatternAs::<IUIAutomationTextPattern>(UIA_TextPatternId) } {
        return Some(pattern);
    }
    if let Ok(pattern2) = unsafe { element.GetCurrentPatternAs::<IUIAutomationTextPattern2>(UIA_TextPattern2Id) } {
        if let Ok(pattern) = pattern2.cast::<IUIAutomationTextPattern>() {
            return Some(pattern);
        }
    }
    None
}

// UIA returns physical screen coordinates. Reject malformed or huge arrays
// before copying them, and release even when a provider returns invalid data.
fn rectangles(range: &IUIAutomationTextRange) -> Result<Vec<[f64; 4]>, &'static str> {
    unsafe {
        let array = Array(range.GetBoundingRectangles().map_err(|_| "unavailable")?);
        if array.0.is_null() { return Ok(vec![]) }
        if SafeArrayGetDim(array.0) != 1 || SafeArrayGetVartype(array.0).map_err(|_| "unavailable")? != VT_R8 {
            return Err("unavailable");
        }
        let first = SafeArrayGetLBound(array.0, 1).map_err(|_| "unavailable")?;
        let last = SafeArrayGetUBound(array.0, 1).map_err(|_| "unavailable")?;
        let count = i64::from(last) - i64::from(first) + 1;
        if !(0..=4096).contains(&count) || count % 4 != 0 { return Err("too_large") }
        let mut data = Vec::with_capacity(count as usize);
        for offset in 0..count as i32 {
            let index = first + offset;
            let mut value = 0f64;
            SafeArrayGetElement(array.0, &index, (&mut value as *mut f64).cast()).map_err(|_| "unavailable")?;
            if !value.is_finite() || value.abs() > 10_000_000.0 { return Err("unavailable") }
            data.push(value);
        }
        Ok(data.chunks_exact(4).filter(|r| r[2] > 0.0 && r[3] > 0.0).map(|r| [r[0], r[1], r[2], r[3]]).collect())
    }
}

// Some WebView text providers expose a selection before its line rectangles.
// Hit-test the visible text control and compare text endpoints in that case.
// RangeFromPoint alone returns the nearest character even outside the control,
// so bounds, visibility and the already-verified foreground ancestry are required.
fn point_in_selection(element: &IUIAutomationElement, pattern: &IUIAutomationTextPattern, ranges: &IUIAutomationTextRangeArray, point: [f64; 2]) -> bool {
    let [x, y] = point;
    if !x.is_finite() || !y.is_finite() { return false }
    unsafe {
        if element.CurrentIsOffscreen().map_or(true, |value| value.as_bool()) { return false }
        let Ok(bounds) = element.CurrentBoundingRectangle() else { return false };
        if x < f64::from(bounds.left) || x >= f64::from(bounds.right) || y < f64::from(bounds.top) || y >= f64::from(bounds.bottom) { return false }
        let Ok(hit) = pattern.RangeFromPoint(POINT { x: x as i32, y: y as i32 }) else { return false };
        let Ok(count) = ranges.Length() else { return false };
        (0..count).any(|index| {
            let Ok(range) = ranges.GetElement(index) else { return false };
            matches!(hit.CompareEndpoints(TextPatternRangeEndpoint_Start, &range, TextPatternRangeEndpoint_Start), Ok(value) if value >= 0)
                && matches!(hit.CompareEndpoints(TextPatternRangeEndpoint_Start, &range, TextPatternRangeEndpoint_End), Ok(value) if value <= 0)
        })
    }
}

fn pointer_near_selection(point: [f64; 2], origin: Option<[f64; 2]>, boxes: &[[f64; 4]]) -> bool {
    let near = |[px, py]: [f64; 2]| {
        px.is_finite() && py.is_finite() && boxes.iter().any(|r| {
            // Allow a horizontal margin for drags starting/ending in paragraph
            // padding or line margins, and a modest vertical margin for tall
            // line-height boxes, without matching an unrelated distant selection.
            let pad_x = 48.0;
            let pad_y = (r[3] * 0.75).clamp(24.0, 48.0);
            px >= r[0] - pad_x && py >= r[1] - pad_y && px <= r[0] + r[2] + pad_x && py <= r[1] + r[3] + pad_y
        })
    };
    if near(point) || origin.is_some_and(near) {
        return true;
    }
    // A drag can start in left/right padding and end in trailing blank space
    // while sweeping cleanly across the selected text box. Check whether the
    // drag segment intersects any expanded line box (never for single clicks).
    let Some([ox, oy]) = origin else { return false };
    let [px, py] = point;
    if !ox.is_finite() || !oy.is_finite() || !px.is_finite() || !py.is_finite() {
        return false;
    }
    let dx = px - ox;
    let dy = py - oy;
    if dx * dx + dy * dy < 64.0 {
        return false;
    }
    boxes.iter().any(|r| segment_intersects_rect([ox, oy], [px, py], [r[0] - 8.0, r[1] - 8.0, r[0] + r[2] + 8.0, r[1] + r[3] + 8.0]))
}

// Liang-Barsky clip test for a drag segment against an axis-aligned rectangle.
fn segment_intersects_rect(a: [f64; 2], b: [f64; 2], rect: [f64; 4]) -> bool {
    let dx = b[0] - a[0];
    let dy = b[1] - a[1];
    let mut t0 = 0.0f64;
    let mut t1 = 1.0f64;
    for (p, q) in [
        (-dx, a[0] - rect[0]),
        (dx, rect[2] - a[0]),
        (-dy, a[1] - rect[1]),
        (dy, rect[3] - a[1]),
    ] {
        if p == 0.0 {
            if q < 0.0 {
                return false;
            }
        } else {
            let r = q / p;
            if p < 0.0 {
                if r > t1 { return false }
                if r > t0 { t0 = r }
            } else {
                if r < t0 { return false }
                if r < t1 { t1 = r }
            }
        }
    }
    t0 <= t1
}

// Some renderers only build selectable lines after a text capability query.
// Request the capability on press, without reading any text or selection.
fn wake_text_provider(hit: &IUIAutomationElement) {
    unsafe {
        let Ok(kind) = hit.CurrentControlType() else { return };
        if !is_text_container(kind)
            || !hit.CurrentIsPassword().is_ok_and(|password| !password.as_bool())
        {
            return;
        }
        if get_text_pattern(hit).is_none() && kind == UIA_GroupControlTypeId {
            // A paragraph may belong to a parent document's text provider.
            let _ = hit.GetCurrentPattern(UIA_TextChildPatternId);
        }
    }
}

fn retrieve_with(automation: &IUIAutomation, request: &Request) -> Result<Reply, &'static str> {
    if request.wake {
        let window = HWND(request.window as *mut _);
        if request.window != 0 && unsafe { IsWindow(Some(window)).as_bool() } {
            wake_chromium_accessibility(window, request.point);
            if source_current(request) && let Some([x, y]) = request.point {
                let pt = POINT { x: x as i32, y: y as i32 };
                unsafe {
                    if GetAncestor(WindowFromPoint(pt), GA_ROOT) == window
                        && let Ok(hit) = automation.ElementFromPoint(pt)
                    {
                        wake_text_provider(&hit);
                    }
                }
            }
        }
        return Ok(Reply::status("woken"));
    }
    if !source_current(request) { return Err("stale") }
    unsafe {
        let window = HWND(request.window as *mut _);
        let root = automation.ElementFromHandle(window).map_err(|_| "stale")?;
        // Most providers are already ready. Registering a subtree subscription
        // before every read adds cross-process work even to the successful path.
        let mut context = SelectionContext::collect(request, automation, &root)?;
        let mut result = context.read(request, automation);
        // A dormant Chromium document can initially look unsupported. Give
        // automatic gestures the same read-only retry as manual requests.
        if matches!(result, Err("unsupported")) && !context.content_ready() {
            wake_chromium_accessibility(window, request.origin.or(request.point));
            let (sender, changes) = sync_channel(1);
            let handler: IUIAutomationStructureChangedEventHandler = StructureChanged(sender).into();
            if automation.AddStructureChangedEventHandler(&root, TreeScope_Subtree, None, &handler).is_ok() {
                let _subscription = Subscription { automation: automation.clone(), root: root.clone(), handler };
                let deadline = Instant::now() + Duration::from_millis(600);
                loop {
                    context = SelectionContext::collect(request, automation, &root)?;
                    result = context.read(request, automation);
                    if !matches!(result, Err("unsupported")) || context.content_ready() { break }
                    if changes.recv_timeout(deadline.saturating_duration_since(Instant::now())).is_err() { break }
                }
            }
        }
        if context.allows_copy(request, &result) {
            return context.finish(request, automation, Reply::status("copyable"));
        }
        result
    }
}

fn is_uia_object_selection_item(kind: UIA_CONTROLTYPE_ID) -> bool {
    kind == UIA_TreeItemControlTypeId || kind == UIA_TabItemControlTypeId || kind == UIA_DataItemControlTypeId
}

fn is_interactive_non_text_control(kind: UIA_CONTROLTYPE_ID) -> bool {
    kind == UIA_ScrollBarControlTypeId
        || kind == UIA_ThumbControlTypeId
        || kind == UIA_SliderControlTypeId
        || kind == UIA_TitleBarControlTypeId
        || kind == UIA_TabItemControlTypeId
        || kind == UIA_ButtonControlTypeId
        || kind == UIA_SplitButtonControlTypeId
        || kind == UIA_HeaderControlTypeId
        || kind == UIA_HeaderItemControlTypeId
        || kind == UIA_MenuBarControlTypeId
        || kind == UIA_MenuControlTypeId
        || kind == UIA_MenuItemControlTypeId
        || kind == UIA_ToolBarControlTypeId
        || kind == UIA_StatusBarControlTypeId
        || kind == UIA_ComboBoxControlTypeId
        || kind == UIA_CheckBoxControlTypeId
        || kind == UIA_RadioButtonControlTypeId
        || kind == UIA_TreeControlTypeId
        || kind == UIA_TreeItemControlTypeId
}

fn is_text_container(kind: UIA_CONTROLTYPE_ID) -> bool {
    kind == UIA_DocumentControlTypeId
        || kind == UIA_TextControlTypeId
        || kind == UIA_GroupControlTypeId
}

fn is_automatic_copy_text_control(kind: UIA_CONTROLTYPE_ID) -> bool {
    kind == UIA_EditControlTypeId || is_text_container(kind)
}

// Automatic clipboard fallback follows selection-hook's proven gates:
// - Manual shortcut requests can ask the verified foreground app to copy when
//   read-only APIs report unsupported or empty (unless an object selection was
//   detected).
// - Automatic Ctrl+A never synthesizes a copy chord (it commonly selects all
//   files/items/nodes in non-text views).
// - Drags/clicks touching scrollbars, sliders, buttons, headers, menus, tabs
//   or tree items never synthesize a copy chord.
// - Pointer gestures require an I-beam cursor at press or release, or a
//   standard arrow/hand cursor over a text/document/group control.
// - Keyboard Shift+navigation requires focus on an edit/document/text control.
fn automatic_copy_allowed(
    request: &Request,
    result: &Result<Reply, &'static str>,
    has_interactive_control: bool,
    primary_control: Option<UIA_CONTROLTYPE_ID>,
    has_text_control: bool,
) -> bool {
    if request.manual {
        return matches!(result, Err("unsupported" | "empty"));
    }
    if !matches!(result, Err("unsupported")) || request.select_all || has_interactive_control {
        return false;
    }
    if request.point.is_none() {
        return primary_control.is_some_and(|kind| {
            kind == UIA_EditControlTypeId || kind == UIA_DocumentControlTypeId || kind == UIA_TextControlTypeId
        });
    }
    if request.text_cursor {
        return true;
    }
    let standard_or_unsampled = if request.cursor_sampled { request.standard_cursor } else { true };
    standard_or_unsampled
        && (primary_control.is_some_and(is_automatic_copy_text_control) || has_text_control)
}

unsafe fn classify_msaa_role(accessible: &IAccessible, child: &VARIANT) -> &'static str {
    let Ok(mut role) = (unsafe { accessible.get_accRole(child) }) else {
        return "unsupported";
    };
    let verdict = unsafe {
        if role.Anonymous.Anonymous.vt == VT_I4 {
            let val = role.Anonymous.Anonymous.Anonymous.lVal as u32;
            if val != ROLE_SYSTEM_TEXT && (ROLE_SYSTEM_TITLEBAR..=ROLE_SYSTEM_OUTLINEBUTTON).contains(&val) {
                "non_text"
            } else {
                "unsupported"
            }
        } else {
            "unsupported"
        }
    };
    let _ = unsafe { VariantClear(&mut role) };
    verdict
}

// Legacy providers can report an explicit selected string. A Value/Name is
// never a selection. Object selections do not become text by reading labels.
fn read_legacy_selection(request: &Request, path: &[IUIAutomationElement]) -> Result<Reply, &'static str> {
    unsafe {
        if !source_current(request) { return Err("stale") }
        let mut saw_non_text = false;
        for element in path {
            if let Ok(legacy) = element.GetCurrentPatternAs::<IUIAutomationLegacyIAccessiblePattern>(UIA_LegacyIAccessiblePatternId) {
                if let Ok(accessible) = legacy.GetIAccessible() {
                    if let Ok(mut value) = accessible.accSelection() {
                        let vt = value.Anonymous.Anonymous.vt;
                        if vt == VT_BSTR {
                            let raw = value.Anonymous.Anonymous.Anonymous.bstrVal.to_string();
                            let _ = VariantClear(&mut value);
                            let text = clean_object_replacement_chars(&raw);
                            if text.len() > 65536 { return Err("too_large") }
                            if !text.trim().is_empty() && source_current(request) {
                                return Ok(Reply { status: "selected", text: Some(text), rectangles: vec![] });
                            }
                        } else if vt == VT_UNKNOWN || (vt.0 & VT_ARRAY.0) != 0 {
                            saw_non_text = true;
                            let _ = VariantClear(&mut value);
                        } else if vt == VT_I4 {
                            if classify_msaa_role(&accessible, &value) == "non_text" {
                                saw_non_text = true;
                            }
                            let _ = VariantClear(&mut value);
                        } else if vt == VT_DISPATCH {
                            if let Some(dispatch) = value.Anonymous.Anonymous.Anonymous.pdispVal.as_ref() {
                                if let Ok(selected_acc) = dispatch.cast::<IAccessible>() {
                                    let mut child_self = VARIANT::default();
                                    (*child_self.Anonymous.Anonymous).vt = VT_I4;
                                    (*child_self.Anonymous.Anonymous).Anonymous.lVal = CHILDID_SELF as i32;
                                    if classify_msaa_role(&selected_acc, &child_self) == "non_text" {
                                        saw_non_text = true;
                                    }
                                }
                            }
                            let _ = VariantClear(&mut value);
                        } else {
                            let _ = VariantClear(&mut value);
                        }
                    }
                }
            }
        }
        if saw_non_text {
            return Err("non_text");
        }
        Err("unsupported")
    }
}

// Focus and pointer endpoints must independently belong to the exact source
// window. A link can retain focus while selection spans its parent document.
fn selection_path(request: &Request, automation: &IUIAutomation, root: &IUIAutomationElement,
    start: IUIAutomationElement) -> Result<Vec<IUIAutomationElement>, &'static str> {
    unsafe {
        let walker = automation.RawViewWalker().map_err(|_| "unavailable")?;
        let mut element = start;
        let mut path = vec![];
        for _ in 0..64 {
            if element.CurrentIsPassword().map_err(|_| "unavailable")?.as_bool() { return Err("sensitive") }
            let native = element.CurrentNativeWindowHandle().map_err(|_| "unavailable")?;
            if std::env::var_os("WINONE_SELECTION_DIAGNOSTICS").is_some() {
                eprintln!("selection ancestry: type={:?}, native={:?}", element.CurrentControlType(), native);
            }
            if !native.is_invalid() && GetAncestor(native, GA_ROOT) != HWND(request.window as *mut _) { return Err("stale") }
            path.push(element.clone());
            if automation.CompareElements(&element, root).map_err(|_| "stale")?.as_bool() { return Ok(path) }
            let Ok(parent) = walker.GetParentElement(&element) else { break };
            element = parent;
        }
        Err("stale")
    }
}

struct SelectionContext {
    focus: Option<IUIAutomationElement>,
    paths: Vec<Vec<IUIAutomationElement>>,
    pointer_paths: usize,
}

impl SelectionContext {
    fn collect(request: &Request, automation: &IUIAutomation, root: &IUIAutomationElement) -> Result<Self, &'static str> {
      unsafe {
        if !source_current(request) { return Err("stale") }
        let mut focus = None;
        let mut focus_path = None;
        if let Ok(focused) = automation.GetFocusedElement() {
            match selection_path(request, automation, root, focused.clone()) {
                Ok(path) => {
                    focus = Some(focused);
                    focus_path = Some(path);
                }
                Err("sensitive") => return Err("sensitive"),
                Err("stale") if request.point.is_none() => return Err("stale"),
                Err(status) if request.point.is_none() => return Err(status),
                // Right after mouse-up in some Chromium/Electron/Qt windows,
                // UIA focus can lag behind activation or point at a detached
                // transient node while the pointer already targets the real
                // foreground window. Keep verifying pointer ancestry strictly.
                Err(_) => {}
            }
        } else if request.point.is_none() {
            return Err("unavailable");
        }
        let mut paths = vec![];
        let mut visited = vec![];
        if request.point.is_some() {
            for [x, y] in request.origin.iter().chain(request.point.iter()).copied() {
                if !x.is_finite() || !y.is_finite() { continue }
                let Ok(element) = automation.ElementFromPoint(POINT { x: x as i32, y: y as i32 }) else { continue };
                // Mouse down/up and keyboard focus often identify the same
                // input. Walk its ancestry once, not three cross-process times.
                if visited.iter().any(|seen| automation.CompareElements(seen, &element).is_ok_and(|same| same.as_bool())) { continue }
                let path = if let (Some(f), Some(fp)) = (&focus, &focus_path) {
                    if automation.CompareElements(&element, f).map_err(|_| "stale")?.as_bool() {
                        Ok(fp.clone())
                    } else {
                        selection_path(request, automation, root, element.clone())
                    }
                } else {
                    selection_path(request, automation, root, element.clone())
                };
                match path {
                    Ok(path) => { visited.push(element.clone()); paths.push(path); },
                    Err("stale") => {}, // A drag endpoint may be outside the source window.
                    Err(status) => return Err(status),
                }
            }
            if paths.is_empty() { return Err("unrelated") }
        }
        let pointer_paths = paths.len();
        if let (Some(f), Some(fp)) = (&focus, &focus_path) {
            if !visited.iter().any(|seen| automation.CompareElements(seen, f).is_ok_and(|same| same.as_bool())) {
                paths.push(fp.clone());
            }
        }
        Ok(Self { focus, paths, pointer_paths })
      }
    }

    fn content_ready(&self) -> bool {
      unsafe {
        // A virtual content node or an actual value/selection capability means
        // the provider has materialized its content. A native window proxy alone
        // may still be awaiting its first accessibility structure event.
        self.paths.iter().flatten().any(|element|
            element.CurrentNativeWindowHandle().is_ok_and(|window| window.is_invalid())
                || element.GetCurrentPattern(UIA_ValuePatternId).is_ok()
                || element.GetCurrentPattern(UIA_SelectionPatternId).is_ok()
                || get_text_pattern(element).is_some())
      }
    }

    fn allows_copy(&self, request: &Request, result: &Result<Reply, &'static str>) -> bool {
        unsafe {
            let endpoint_paths = if request.point.is_some() {
                &self.paths[..self.pointer_paths]
            } else {
                &self.paths[..]
            };
            let has_interactive = endpoint_paths.iter().any(|path| {
                path.iter().take(4).any(|el| {
                    el.CurrentControlType().is_ok_and(is_interactive_non_text_control)
                })
            });
            let primary_control = self
                .paths
                .first()
                .and_then(|path| path.first())
                .and_then(|el| el.CurrentControlType().ok());
            let has_text_control = endpoint_paths.iter().any(|path| {
                path.iter().take(3).any(|el| {
                    el.CurrentControlType().is_ok_and(is_automatic_copy_text_control)
                })
            });
            automatic_copy_allowed(request, result, has_interactive, primary_control, has_text_control)
        }
    }

    fn finish(&self, request: &Request, automation: &IUIAutomation, reply: Reply) -> Result<Reply, &'static str> {
        unsafe {
            if !source_current(request) { return Err("stale") }
            if let Ok(focus) = automation.GetFocusedElement() {
                if focus.CurrentIsPassword().map_err(|_| "unavailable")?.as_bool() { return Err("sensitive") }
                if let Some(original) = &self.focus {
                    if !automation.CompareElements(original, &focus).map_err(|_| "stale")?.as_bool() {
                        // A focus change inside the same verified foreground window
                        // happens normally when clicking/dragging across text;
                        // only reject if the new focus left this window or is
                        // sensitive. Keyboard reads still require stable focus.
                        if request.point.is_none() {
                            return Err("stale");
                        }
                        let root = automation.ElementFromHandle(HWND(request.window as *mut _)).map_err(|_| "stale")?;
                        selection_path(request, automation, &root, focus)?;
                    }
                }
            } else if request.point.is_none() {
                return Err("stale");
            }
            Ok(reply)
        }
    }

    fn read(&self, request: &Request, automation: &IUIAutomation) -> Result<Reply, &'static str> {
        let mut failures = CandidateFailures::default();
        for (index, path) in self.paths.iter().enumerate() {
            let result = match read_path_selection(request, path) {
                Err("unsupported") => read_legacy_selection(request, path),
                other => other,
            };
            match result {
                Ok(reply) => return self.finish(request, automation, reply),
                Err(status @ ("sensitive" | "too_large" | "stale")) => return Err(status),
                Err(status) => {
                    failures.record(index == 0, status);
                }
            }
            if !source_current(request) { return Err("stale") }
        }
        Err(failures.status())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    // Run from test-selection-reader.ps1 on a private desktop. Exercise real
    // cross-process UIA ranges without requiring a switch to the input desktop.
    #[test]
    #[ignore = "requires the isolated selection document probe"]
    fn nested_group_owns_selection_inside_empty_document() {
        use std::process::{Command, Stdio};
        let exe = std::env::var_os("WINONE_SELECTION_DOCUMENT_PROBE").unwrap();
        let mut child = Command::new(exe).arg("--document")
            .stdin(Stdio::piped()).stdout(Stdio::piped()).spawn().unwrap();
        let mut lines = BufReader::new(child.stdout.take().unwrap()).lines();
        let (_apartment, automation) = init_automation().unwrap();
        for scenario in ["cold", "empty", "null", "full", "caret", "copy-only", "edit", "button", "password"] {
            let request: Request = serde_json::from_str(&lines.next().unwrap().unwrap()).unwrap();
            assert_eq!(request.pid, child.id());
            let path = unsafe {
                let root = automation.ElementFromHandle(HWND(request.window as *mut _)).unwrap();
                let id = VARIANT::from("Paragraph");
                let condition = automation.CreatePropertyCondition(UIA_AutomationIdPropertyId, &id).unwrap();
                let paragraph = root.FindFirst(TreeScope_Descendants, &condition).unwrap();
                if scenario == "cold" {
                    wake_text_provider(&paragraph);
                }
                selection_path(&request, &automation, &root, paragraph)
            };
            if scenario == "password" {
                assert_eq!(path.err(), Some("sensitive"));
                writeln!(child.stdin.as_mut().unwrap(), "next").unwrap();
                continue;
            }
            let path = path.unwrap();
            let result = read_path_selection(&request, &path);
            let context = SelectionContext { focus: None, paths: vec![path], pointer_paths: 1 };
            assert_eq!(context.allows_copy(&request, &result), scenario == "copy-only", "{scenario}");
            match scenario {
                "cold" | "empty" | "null" | "full" => {
                    let reply = result.unwrap();
                    let expected = if scenario == "full" { "Before 选中的文字 after" } else { "选中的文字" };
                    assert_eq!(reply.text.as_deref(), Some(expected), "{scenario}");
                    assert!(!reply.rectangles.is_empty());
                }
                "caret" | "edit" => assert_eq!(result.err(), Some("empty")),
                "copy-only" => {
                    for other in [Request { drag: false, ..request }, Request { text_cursor: false, standard_cursor: true, ..request }] {
                        let read = read_path_selection(&other, &context.paths[0]);
                        assert!(!context.allows_copy(&other, &read));
                    }
                }
                "button" => assert!(result.is_err()),
                _ => unreachable!(),
            }
            writeln!(child.stdin.as_mut().unwrap(), "next").unwrap();
        }
        assert!(child.wait().unwrap().success());
    }

    #[test]
    fn empty_focus_does_not_suppress_an_unsupported_pointer_target() {
        let mut failures = CandidateFailures::default();
        failures.record(true, "unsupported");
        failures.record(false, "empty");
        assert_eq!(failures.status(), "unsupported");
    }

    #[test]
    fn unrelated_focus_does_not_suppress_an_unsupported_pointer_target() {
        let mut failures = CandidateFailures::default();
        failures.record(true, "unsupported");
        failures.record(false, "unrelated");
        assert_eq!(failures.status(), "unsupported");
    }

    #[test]
    fn explicit_empty_target_is_not_permission_to_copy_another_control() {
        let mut failures = CandidateFailures::default();
        failures.record(true, "empty");
        failures.record(false, "unsupported");
        assert_eq!(failures.status(), "empty");
    }

    #[test]
    fn copy_depends_on_selection_capability_and_explicit_intent() {
        let auto_ibeam = Request {
            window: 1,
            pid: 2,
            point: Some([20.0, 20.0]),
            origin: Some([10.0, 20.0]),
            drag: true,
            manual: false,
            select_all: false,
            text_cursor: true,
            standard_cursor: true,
            cursor_sampled: true,
            wake: false,
        };
        let manual_req = Request { manual: true, point: None, origin: None, ..auto_ibeam };
        for (status, automatic, manual) in [
            ("unsupported", true, true),
            ("empty", false, true),
            ("non_text", false, false),
            ("sensitive", false, false),
            ("stale", false, false),
            ("unrelated", false, false),
            ("unavailable", false, false),
            ("too_large", false, false),
        ] {
            assert_eq!(
                automatic_copy_allowed(&auto_ibeam, &Err(status), false, Some(UIA_PaneControlTypeId), false),
                automatic,
                "automatic {status}"
            );
            assert_eq!(
                automatic_copy_allowed(&manual_req, &Err(status), true, Some(UIA_ButtonControlTypeId), false),
                manual,
                "manual {status}"
            );
        }
        let selected = Ok(Reply { status: "selected", text: Some("exact selection".into()), rectangles: vec![] });
        assert!(!automatic_copy_allowed(&auto_ibeam, &selected, false, Some(UIA_EditControlTypeId), true));
        assert!(!automatic_copy_allowed(&manual_req, &selected, false, Some(UIA_EditControlTypeId), true));

        // Non-text drags (scrollbars, buttons, custom resize cursors, Ctrl+A) never copy automatically.
        let non_ibeam_pane = Request { text_cursor: false, standard_cursor: true, ..auto_ibeam };
        assert!(!automatic_copy_allowed(&non_ibeam_pane, &Err("unsupported"), false, Some(UIA_PaneControlTypeId), false));
        assert!(automatic_copy_allowed(&non_ibeam_pane, &Err("unsupported"), false, Some(UIA_GroupControlTypeId), true));
        assert!(!automatic_copy_allowed(&auto_ibeam, &Err("unsupported"), true, Some(UIA_ScrollBarControlTypeId), false));

        let resize_cursor = Request { text_cursor: false, standard_cursor: false, ..auto_ibeam };
        assert!(!automatic_copy_allowed(&resize_cursor, &Err("unsupported"), false, Some(UIA_DocumentControlTypeId), true));

        let ctrl_a = Request { point: None, origin: None, select_all: true, text_cursor: false, ..auto_ibeam };
        assert!(!automatic_copy_allowed(&ctrl_a, &Err("unsupported"), false, Some(UIA_EditControlTypeId), true));

        let shift_arrow = Request { point: None, origin: None, select_all: false, text_cursor: false, ..auto_ibeam };
        assert!(automatic_copy_allowed(&shift_arrow, &Err("unsupported"), false, Some(UIA_EditControlTypeId), true));
        assert!(!automatic_copy_allowed(&shift_arrow, &Err("unsupported"), false, Some(UIA_ListItemControlTypeId), false));
    }

    #[test]
    fn non_text_object_selection_dominates_candidate_failures() {
        let mut failures = CandidateFailures::default();
        failures.record(true, "unsupported");
        failures.record(false, "non_text");
        assert_eq!(failures.status(), "non_text");
    }

    #[test]
    fn older_reader_requests_remain_automatic() {
        let request: Request = serde_json::from_str(r#"{"window":123,"pid":456,"point":[10,20]}"#).unwrap();
        assert!(!request.manual);
        assert!(!request.select_all);
        assert!(!request.drag);
        assert!(!request.text_cursor);
        assert!(!request.cursor_sampled);
        assert!(!request.wake);
        let request: Request = serde_json::from_str(r#"{"window":123,"pid":456,"manual":true}"#).unwrap();
        assert!(request.manual);
        let wake: Request = serde_json::from_str(r#"{"window":123,"pid":456,"wake":true}"#).unwrap();
        assert!(wake.wake);
    }

    #[test]
    fn object_replacement_chars_and_wrapping_breaks_are_cleaned() {
        assert_eq!(clean_object_replacement_chars("plain\ntext"), "plain\ntext");
        assert_eq!(clean_object_replacement_chars("before\r\n\u{FFFC}\r\nafter"), "beforeafter");
        assert_eq!(clean_object_replacement_chars("a\n\n\u{FFFC}\nb"), "a\nb");
        assert_eq!(clean_object_replacement_chars("\u{FFFC}"), "");
    }

    #[test]
    fn drag_crossing_selected_line_from_padding_matches_selection() {
        let boxes = [[100.0, 200.0, 120.0, 20.0]];
        // Started in left margin, ended in right trailing blank space.
        assert!(pointer_near_selection([300.0, 210.0], Some([40.0, 210.0]), &boxes));
        // Point far away without dragging across the box remains unrelated.
        assert!(!pointer_near_selection([500.0, 400.0], Some([480.0, 400.0]), &boxes));
        assert!(!pointer_near_selection([500.0, 400.0], None, &boxes));
    }
}

fn read_path_selection(request: &Request, path: &[IUIAutomationElement]) -> Result<Reply, &'static str> {
    // Prefer the full document so a link cannot truncate a multi-paragraph
    // selection. Virtual documents can instead publish ranges on a nested
    // group. Check those from the widest to the narrowest, never past an Edit.
    let Some((scope, kind)) = path.iter().enumerate().find_map(|(i, element)| {
        let kind = unsafe { element.CurrentControlType() }.ok()?;
        (kind == UIA_EditControlTypeId || kind == UIA_DocumentControlTypeId).then_some((i, kind))
    }) else {
        return read_text_controls(request, path.iter());
    };
    let result = read_text_controls(request, path[scope..].iter());
    if scope == 0 || kind == UIA_EditControlTypeId || !matches!(result, Err("empty" | "unsupported" | "unavailable")) {
        return result;
    }
    match read_text_controls(request, path[..scope].iter().rev()) {
        Err("unsupported") => result,
        nested => nested,
    }
}

fn read_text_controls<'a>(request: &Request, elements: impl Iterator<Item = &'a IUIAutomationElement>) -> Result<Reply, &'static str> {
    unsafe {
        let diagnostics = std::env::var_os("WINONE_SELECTION_DIAGNOSTICS").is_some();
        let mut empty_range = false;
        for element in elements {
            let kind = element.CurrentControlType().map_err(|_| "unavailable")?;
            let pattern = get_text_pattern(element);
            if diagnostics {
                // Opt-in diagnostics include control metadata only, never text,
                // element names, field values or clipboard contents.
                eprintln!("selection control: pid={:?}, type={:?}, textPattern={}", element.CurrentProcessId(), element.CurrentControlType(), pattern.is_some());
            }
            if let Some(pattern) = pattern {
                // Capability flags can lag a freshly mounted selection. Ask
                // for explicit ranges first. S_OK + null is a legal absence
                // of ranges, surfaced as Error::empty by windows-rs.
                let ranges = match pattern.GetSelection() {
                    Ok(ranges) => Some(ranges),
                    Err(e) if e.code().is_ok() => None,
                    Err(e) if e.code() == E_NOTIMPL || e.code().0 as u32 == UIA_E_NOTSUPPORTED => {
                        if kind == UIA_EditControlTypeId { return Err("unsupported") }
                        continue;
                    }
                    Err(_) => return Err("unavailable"),
                };
                let count = ranges.as_ref().map(|r| r.Length()).transpose().map_err(|_| "unavailable")?.unwrap_or(0);
                if !(0..=32).contains(&count) { return Err("too_large") }
                let Some(ranges) = ranges.filter(|_| count != 0) else {
                    if pattern.SupportedTextSelection().is_ok_and(|value| value == SupportedTextSelection_None) {
                        if kind == UIA_EditControlTypeId { return Err("unsupported") }
                        continue;
                    }
                    // A virtual document can advertise selection support yet
                    // return no ranges at all. Only a text drag can then use
                    // the legacy / guarded copy path. A caret is a real range.
                    if kind == UIA_DocumentControlTypeId {
                        let drag = request.drag && request.text_cursor && request.origin.is_some() && request.point.is_some();
                        return Err(if drag { "unsupported" } else { "empty" });
                    }
                    if kind == UIA_EditControlTypeId { return Err("empty") }
                    continue;
                };
                let mut text = String::new();
                let mut boxes = vec![];
                for index in 0..count {
                    let range = ranges.GetElement(index).map_err(|_| "unavailable")?;
                    let enclosing = range.GetEnclosingElement().map_err(|_| "unavailable")?;
                    if enclosing.CurrentIsPassword().map_err(|_| "unavailable")?.as_bool() { return Err("sensitive") }
                    let raw = range.GetText(65537).map_err(|_| "unavailable")?.to_string();
                    let part = clean_object_replacement_chars(&raw);
                    if part.trim().is_empty() { continue }
                    if !text.is_empty() { text.push('\n') }
                    text.push_str(&part);
                    if text.len() > 65536 { return Err("too_large") }
                    // Geometry is optional metadata, not the selection itself.
                    // Some PDF/WebView providers return text but no rectangles;
                    // the bounded hit-test below still verifies a pointer read.
                    match rectangles(&range) {
                        Ok(rects) => boxes.extend(rects),
                        Err("too_large") => return Err("too_large"),
                        Err(_) => {},
                    }
                    if boxes.len() > 4096 { return Err("too_large") }
                }
                if text.trim().is_empty() {
                    if kind == UIA_EditControlTypeId || kind == UIA_DocumentControlTypeId { return Err("empty") }
                    empty_range = true;
                    continue;
                }
                if let Some([x, y]) = request.point {
                    if diagnostics { eprintln!("selection geometry: point={:?}, origin={:?}, boxes={:?}", request.point, request.origin, boxes); }
                    // A text drag often starts or ends outside the tight glyph
                    // box. Match nearby endpoints, a drag segment crossing the
                    // selection box, or bounded hit-testing when rects are absent.
                    let matches_range = pointer_near_selection([x, y], request.origin, &boxes)
                        || boxes.is_empty() && (point_in_selection(element, &pattern, &ranges, [x, y])
                            || request.origin.is_some_and(|point| point_in_selection(element, &pattern, &ranges, point)));
                    if !matches_range {
                        return Err("unrelated");
                    }
                }
                return Ok(Reply { status: "selected", text: Some(text), rectangles: boxes });
            }
            if kind == UIA_EditControlTypeId { return Err("unsupported") }
            // Object selection items (Explorer files, tree nodes, tabs, data grids)
            // without a TextPattern represent selected UI objects rather than text.
            if is_uia_object_selection_item(kind) {
                if let Ok(item) = element.GetCurrentPatternAs::<IUIAutomationSelectionItemPattern>(UIA_SelectionItemPatternId) {
                    if item.CurrentIsSelected().is_ok_and(|selected| selected.as_bool()) {
                        return Err("non_text");
                    }
                }
            }
        }
        Err(if empty_range { "empty" } else { "unsupported" })
    }
}

fn init_automation() -> Result<(Apartment, IUIAutomation), &'static str> {
    unsafe {
        CoInitializeEx(None, COINIT_MULTITHREADED).ok().map_err(|_| "unavailable")?;
        let apartment = Apartment;
        let automation: IUIAutomation = CoCreateInstance(&CUIAutomation, None, CLSCTX_INPROC_SERVER).map_err(|_| "unavailable")?;
        // Touch the UIA proxy once so the first user selection does not pay COM
        // proxy marshalling initialization inside the gesture latency budget.
        let _ = automation.GetFocusedElement();
        Ok((apartment, automation))
    }
}

fn run_session() {
    let (_apartment, automation) = match init_automation() {
        Ok(pair) => pair,
        Err(status) => {
            let mut stdout = std::io::stdout().lock();
            let _ = serde_json::to_writer(&mut stdout, &Reply::status(status));
            let _ = stdout.write_all(b"\n");
            let _ = stdout.flush();
            std::process::exit(1);
        }
    };
    let stdin = std::io::stdin();
    let mut reader = BufReader::new(stdin.lock());
    let mut line = String::new();
    let mut stdout = std::io::stdout().lock();
    loop {
        line.clear();
        match reader.read_line(&mut line) {
            Ok(0) => break,
            Ok(_) => {
                let trimmed = line.trim();
                if trimmed.is_empty() {
                    continue;
                }
                let reply = if trimmed.len() <= 4096 {
                    match serde_json::from_str::<Request>(trimmed) {
                        Ok(request) => retrieve_with(&automation, &request).unwrap_or_else(Reply::status),
                        Err(_) => Reply::status("invalid"),
                    }
                } else {
                    Reply::status("invalid")
                };
                if serde_json::to_writer(&mut stdout, &reply).is_err()
                    || stdout.write_all(b"\n").is_err()
                    || stdout.flush().is_err()
                {
                    break;
                }
            }
            Err(_) => break,
        }
    }
}

fn main() {
    if std::env::args().any(|arg| arg == "--session") {
        run_session();
        return;
    }
    let mut data = vec![];
    let input = std::io::stdin().take(4097).read_to_end(&mut data);
    let reply = if input.is_ok() && data.len() <= 4096 {
        match serde_json::from_slice::<Request>(&data) {
            Ok(request) => match init_automation() {
                Ok((_apartment, automation)) => retrieve_with(&automation, &request).unwrap_or_else(Reply::status),
                Err(status) => Reply::status(status),
            },
            Err(_) => Reply::status("invalid"),
        }
    } else { Reply::status("invalid") };
    // Diagnostics never print selected text. JSON is the sole private pipe output.
    if serde_json::to_writer(std::io::stdout().lock(), &reply).is_err() { std::process::exit(1) }
    let _ = std::io::stdout().flush();
}
