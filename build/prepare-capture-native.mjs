// Verify the pinned source before making an isolated build copy. Adaptations
// add explicit host callbacks; no upstream drawing algorithm is reimplemented.
import fs from 'node:fs/promises';
import path from 'node:path';
import {createHash} from 'node:crypto';
import {fileURLToPath} from 'node:url';
import {execFileSync} from 'node:child_process';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const [sourceArg, outputArg] = process.argv.slice(2);
if (!sourceArg || !outputArg) throw Error('Usage: prepare-capture-native.mjs <pinned-source> <isolated-output>');
const source = path.resolve(sourceArg), output = path.resolve(outputArg);
const temporaryRoot = path.join(root, '_temp') + path.sep;
if (!output.toLowerCase().startsWith(temporaryRoot.toLowerCase()) || output === source)
    throw Error('Native capture adaptations require a repository _temp directory');
execFileSync('git', ['-C', root, 'check-ignore', '--quiet', '--no-index', path.join(path.relative(root, output), 'probe')]);
const lock = JSON.parse(await fs.readFile(path.join(root, 'third_party/tools3000/source.json'), 'utf8'));
const prepared = new Map();
for (const file of lock.files) {
    const relative = file.path;
    if (path.isAbsolute(relative) || relative.split('/').includes('..')) throw Error('Invalid upstream source path');
    const data = await fs.readFile(path.join(source, relative));
    if (createHash('sha256').update(data).digest('hex') !== file.sha256) throw Error('Upstream source differs: ' + relative);
    prepared.set(relative, data);
}

async function adapt(relative, edits) {
    let text = prepared.get(relative).toString('utf8').replace(/\r\n/g, '\n');
    for (const [before, after] of edits) {
        if (text.split(before).length !== 2) throw Error('Upstream adaptation anchor changed: ' + relative + ': ' + before.slice(0, 90));
        text = text.replace(before, after);
    }
    prepared.set(relative, Buffer.from(text, 'utf8'));
}
await adapt('src/capture/CursorOverlay.cpp', [
    ['    if (pixelBytes == 4) pixel[3] = 255;', '    if (pixelBytes == 4) pixel[3] = static_cast<std::uint8_t>(alpha + (pixel[3] * inverse + 127) / 255);'],
]);

await adapt('src/ocr/OcrEngine.cpp', [
    ['#include <opencv2/objdetect.hpp>\n#include <opencv2/objdetect/barcode.hpp>', ''],
    ['std::vector<OcrEngineSource> buildDeepOcrEngineSources(', '#if 0 // Only used by the upstream DeepOCR path.\nstd::vector<OcrEngineSource> buildDeepOcrEngineSources('],
    ['std::wstring formatSingleOcrSourceShortName(', '#endif\nstd::wstring formatSingleOcrSourceShortName('],
    ['#include <ZXing/ReadBarcode.h>', '#include <ReadBarcode.h>'],
    ['#include "ocr/OcrEngine.h"', '#include "ocr/OcrEngine.h"\n#include "community_hooks.h"\n#include "barcode.h"'],
    ['bool OcrEngine::isAvailable() const {', 'bool OcrEngine::isAvailable() const {\n    return winone::community::ocrAvailable();\n#if 0'],
    ['bool OcrEngine::initialize() {', '#endif\n}\n\nbool OcrEngine::initialize() {\n    return winone::community::ocrAvailable();\n#if 0'],
    ['    LOG_DEBUG("OcrEngine: deferred WinRT Windows.Media.Ocr probe until first use");\n    return true;\n}', '    return isAvailable();\n#endif\n}'],
    ['std::vector<OcrResult> OcrEngine::extractText(const cv::Mat& image, const std::string& scriptModeOverride) {',
     'std::vector<OcrResult> OcrEngine::extractText(const cv::Mat& image, const std::string& scriptModeOverride) {\n    (void)scriptModeOverride;\n    return winone::community::ocr(image);\n#if 0'],
    ['OcrPageExtraction OcrEngine::extractPage(const cv::Mat& image, const std::string& scriptModeOverride) {',
     '#endif\n}\n\nOcrPageExtraction OcrEngine::extractPage(const cv::Mat& image, const std::string& scriptModeOverride) {\n    (void)scriptModeOverride;\n    OcrPageExtraction nativePage;\n    auto codes = std::async(std::launch::async, [&image] { return winone::capture::readBarcodes(image, true); });\n    nativePage.lines = winone::community::ocr(image);\n    try { nativePage.qrCodes = codes.get(); } catch (const std::exception&) {}\n    nativePage.activeEngine = "rapidocrlite";\n    return nativePage;\n#if 0'],
    ['std::string OcrEngine::recognizeToText(', '#endif\n}\n\nstd::string OcrEngine::recognizeToText('],
]);

// Keep the upstream multi-pass search and final downscaled quiet zone. Use
// WinOne's decoder for that last pass too, avoiding objdetect's DNN runtime.
{
    const file = 'src/ocr/OcrEngine.cpp';
    const text = prepared.get(file).toString('utf8');
    const helper = text.indexOf('        auto appendOpenCvDecoded =');
    const zxing = text.indexOf('        auto runZxingPass =', helper);
    const fallback = text.indexOf('            const cv::Point2f fbOffset(', zxing);
    const end = text.indexOf('        const auto elapsedMs =', fallback);
    if (helper < 0 || zxing < 0 || fallback < 0 || end < 0) throw Error('Barcode fallback changed');
    prepared.set(file, Buffer.from(text.slice(0, helper) + text.slice(zxing, fallback) + `            if (runZxingPass(fbPadded, fbInvScale, fbPad, {0.0f, 0.0f},
                             ZXing::Binarizer::GlobalHistogram, ZXing::BarcodeFormat::Any)) {
                hitLayer = "L3-zxing";
            }
        }

` + text.slice(end)));
}
// Pin language menus read the active shared OCR's state, without constructing
// four unused OpenCV networks merely to ask which model generation is present.
for (const relative of ['src/capture/PinWindowInput.cpp', 'src/capture/PinWindowOcr.cpp',
    'src/capture/PinWindowRender.cpp', 'src/capture/PinWindowTranslate.cpp',
    'src/capture/PinWindowContextMenuActions.cpp', 'src/capture/TransientResultOverlay.cpp',
    'src/ocr/OcrResultWindowWorkbench.cpp']) {
    let text = prepared.get(relative).toString('utf8');
    text = text.replace('#include "ocr/DeepOcrEngine.h"', '#include "ocr_model_state.h"');
    text = text.replace(/(?:tools3000::ocr::)?DeepOcrEngine::instance\(\)/g, 'winone::community::ocrModelState()');
    // Model deployment belongs to the WinOne installer. These upstream
    // windows can re-run recognition, but cannot fetch a second engine.
    if (text.includes('engine.startModelDownload(')) {
        const start = text.indexOf('    if (!st.downloading) {', text.indexOf('::triggerDeepOcrUpgrade() {'));
        const end = text.indexOf('    m_waitingDeepOcrUpgrade = true;', start);
        if (start < 0 || end < 0) throw Error('OCR upgrade action changed: ' + relative);
        const close = text.indexOf('\n}', end);
        text = text.slice(0, start) + (relative.includes('Workbench') ? '    return false;' : '') + text.slice(close);
    }
    prepared.set(relative, Buffer.from(text));
}
// Forward the actual start of the shared OCR job. The bundled engine does
// not report DeepOCR's model-download, CPU or script-refinement stages.
{
    const file = 'src/capture/PinMemoryGovernor.cpp';
    const text = prepared.get(file).toString('utf8');
    const start = text.indexOf('                struct StageGuard {');
    const end = text.indexOf('                if (customExtractorCopy)', start);
    if (start < 0 || end < 0) throw Error('Pin OCR scheduler changed');
    prepared.set(file, Buffer.from(text.slice(0, start)
        + '                if (currentJob.onStage) currentJob.onStage(tools3000::ocr::OcrRecognitionStage::DeepMultiLineRecognizing, 0, {});\n'
        + text.slice(end)));
}
await adapt('src/capture/PinWindowOcr.cpp', [
    ['        tools3000::ocr::formatOcrStageFeedback(stage, count, detail, zh, msgW, badgeW);',
     '        msgW = zh ? L"正在识别…" : L"Recognizing…";'],
]);
await adapt('src/ocr/OcrEngine.cpp', [
    ['#include "ocr/DeepOcrEngine.h"', '// Recognition and lifetime are owned by WinOne.'],
    ['    DeepOcrEngine::instance().shutdown();', '    // Shared OCR is shut down by the Host, not by a pin window.'],
]);

await adapt('src/core/translate/TranslationService.cpp', [
    ['#include "core/translate/TranslationService.h"', '#include "core/translate/TranslationService.h"\n#include "community_hooks.h"'],
    ['    return translateBatchWithSettings(request, loadSettings(), cancelFlag);', '    return winone::community::translate(request, cancelFlag);'],
]);
{
    const relative='src/core/translate/TranslationService.cpp';
    let text=prepared.get(relative).toString('utf8');
    const begin=text.indexOf('TranslationBatchResult TranslationService::translateBatchWithSettings(');
    const body=text.indexOf('{',begin),end=text.indexOf('\n}\n',body);
    if(begin<0||body<0||end<0)throw Error('Community configured translation entry changed');
    // Pins snapshot upstream settings and enter this overload directly. Both
    // public translation entrypoints must use WinOne's selected provider;
    // upstream default providers must never form a second runtime path.
    text=text.slice(0,body)+`{
    (void)settings;
    return winone::community::translate(request, cancelFlag);
}`+text.slice(end+2);
    prepared.set(relative,Buffer.from(text));
}

{
    const snow = path.join(root, 'dist/resources/sources/snowair-ef40880/Native/Src');
    const readSnow = async (file, digest) => {
        const data = await fs.readFile(path.join(snow, file));
        if (createHash('sha256').update(data).digest('hex') !== digest) throw Error('SnowAir capture source differs: ' + file);
        return data.toString('utf8').replaceAll('\r\n','\n');
    };
    const header = await readSnow('Win/ScreenCapture.h','bd70cf3c030c470fee4b7fb938613028056208e81031cc21cdea8455ba87f265');
    const grab = await readSnow('Win/ScreenCapture.cpp','63fc6e833e01f45420ab5206d1758473b02faf9fef439c4d83e4951117d0bced');
    const util = await readSnow('Util.cpp','0736f64cf02759305154e627c35ba6b70214c1828bba553f0ce70fb1497e74b1');
    const gdi = util.slice(util.indexOf('std::vector<BYTE> Util::captureScreen('),util.indexOf('std::vector<BYTE> Util::scaleBGRA('))
        .replace('Util::captureScreen','captureScreen').replace(/RunLog::warn\(wfmt\([\s\S]*?\)\);/, 'OutputDebugStringW(L"WinOne: GDI capture failed");');
    const adapted = `#include "snow_display.h"
#include "core/logger/Logger.h"
#include "core/utils/WinUtils.h"
namespace RunLog {
static void info(const std::wstring& message) { LOG_INFO("{}", tools3000::core::WinUtils::wstringToUtf8(message)); }
static void warn(const std::wstring& message) { LOG_WARN("{}", tools3000::core::WinUtils::wstringToUtf8(message)); }
}
namespace Util { ${gdi} }
` + grab.slice(grab.indexOf('#include <d3d11.h>')).replace(/\/\/ -+ 诊断[\s\S]*?void trace\(const std::wstring& text\)[\s\S]*?\n\}\n/,
        'void trace(const std::wstring& text) { RunLog::warn(text); }\n').replace('if (viaDxgi + viaGdi == 0)', 'if (failed || viaDxgi + viaGdi == 0)');
    if (adapted.includes('SNOWAIR_HDR_LOG') || adapted.includes('wfmt(')) throw Error('SnowAir platform adapter changed');
    prepared.set('winone/snow_display.h',Buffer.from(header));
    prepared.set('src/capture/WinOneDisplay.cpp',Buffer.from(adapted));
}
// ScrollCapturePan now owns reverse stitching, deduplication and spill storage.
await adapt('src/capture/MarkupEngine.h', [
    ['    void pushUndoSnapshot();', `    void pushUndoSnapshot();
    void winoneApplyGroup(const MarkupSnapshot& snapshot) {
        pushUndoSnapshot();
        restoreSnapshot(snapshot);
        m_filterRoiCache.clear();
    }`],
]);
await adapt('src/capture/CaptureOverlay.h', [
    ['    bool isOverlayVisible() const {', `    // Host callbacks are called on the existing upstream UI thread.
    using WinOneDelivery = std::function<bool(const CaptureRegion&, const cv::Mat&, const CaptureCompletion&)>;
    void setWinOneDelivery(WinOneDelivery callback) { m_winoneDelivery = std::move(callback); }
    void setWinOneCanvasOwner(std::function<bool()> callback) { m_winoneCanvasOwner = std::move(callback); }
    HWND winoneWindow() const { return m_hwnd; }
    void winonePrepareFileDialog() {
        stopFocusRetryTimer();
        m_input.winoneCancelHoverTimers(m_hwnd);
        if (isOwnedOverlayHwnd(GetCapture())) ReleaseCapture();
    }
    void winoneShowCanvas(bool show) {
        if (!show) stopFocusRetryTimer();
        showOrHideSecondaryWindows(show);
        ShowWindow(m_hwnd, show ? SW_SHOW : SW_HIDE);
    }
    CaptureState& winoneState() { return m_state; }
    void winoneInvalidate() { m_renderer.markMarkupDirty(); m_renderer.invalidate(); }
    bool winoneRefreshPixels() { return m_renderer.updateScreenBitmap(m_state.frozenScreen); }
    bool winoneRefreshPixelsFrom(const cv::Mat& image) { return m_renderer.updateScreenBitmap(image); }
    bool winoneResizeRenderSurface(UINT width, UINT height, float scale) {
        Microsoft::WRL::ComPtr<ID2D1HwndRenderTarget> target;
        auto* surface = m_renderer.getRenderTarget();
        if (!surface || FAILED(surface->QueryInterface(IID_PPV_ARGS(&target)))) return false;
        return target && SUCCEEDED(target->Resize(D2D1::SizeU(width, height))) && m_renderer.updateDpiScale(scale);
    }
    bool isOverlayVisible() const {`],
    ['    CaptureState m_state;', '    WinOneDelivery m_winoneDelivery;\n    std::function<bool()> m_winoneCanvasOwner;\n    CaptureState m_state;'],
    ['    void setWinOneDelivery(WinOneDelivery callback) { m_winoneDelivery = std::move(callback); }',
     '    void setWinOneDelivery(WinOneDelivery callback) { m_winoneDelivery = std::move(callback); }\n    void setWinOneRecording(std::function<bool(const CaptureRegion&, const RecordSetupOptions&)> callback) { m_winoneRecording = std::move(callback); }'],
    ['    WinOneDelivery m_winoneDelivery;', '    WinOneDelivery m_winoneDelivery;\n    std::function<bool(const CaptureRegion&, const RecordSetupOptions&)> m_winoneRecording;'],
]);

await adapt('src/capture/CaptureState.h', [
    ['#include <d2d1.h>', '#include <d2d1.h>\n#include <dwrite.h>'],
    ['enum class ToolbarCommand {', 'enum class ToolbarCommand {\n    WinOneRecordCodec, WinOneCollect, WinOneGifQuality, WinOneGifSeconds, WinOneRecordCursor, WinOneRecordDestination, WinOneMove, WinOneRegion, WinOneCover, WinOneCustomize, WinOneRecordGif, WinOneSaveAs, WinOneRetake,'],
    ['    None = 0,\n    RecordFormat,', '    None = 0,\n    WinOneToolbar, WinOneCodec, WinOneQuality, WinOneSeconds,\n    RecordFormat,'],
    ['    cv::Mat frozenScreen;', `    // A translated view is separate from original pixels and editable marks.
    cv::Mat winoneTranslated;
    bool winoneShowTranslated = false;
    bool winoneRegionTool = false;
    bool winoneMoveTool = false;
    bool winoneLiveCapture = false;
    bool winoneMerged = false;
    std::function<void()> winoneScan;
    std::function<void(std::string)> winoneAction;
    std::string winoneStamp;
    float winoneStampOpacity = .22f, winoneStampAngle = -30.f;
    bool winoneCollecting = false;
    std::function<void()> winoneCollect;
    std::function<bool(HWND,UINT,WPARAM,LPARAM)> winoneCollectionInput;
    std::function<void(ID2D1RenderTarget*,IDWriteTextFormat*,ID2D1Brush*,ID2D1Brush*)> winoneCollectionDraw;
    float winoneProgress = -1.f;
    std::wstring winoneProgressText;
    std::function<void(uint32_t)> winoneEditNumber;
    std::function<void(int)> winoneCustomize;
    std::function<bool(bool)> winonePrepareRecording;
    std::function<void()> winoneChooseDestination;
    bool winoneCoverTool = false;
    bool winoneRecordCursor = true;
    bool winoneScrollReady = false;
    int winoneToolbarFirstRow = 0, winoneToolbarVisibleRows = 13;
    int winoneGifQuality = 85, winoneGifSeconds = 120;
    std::function<void()> winoneRetake;
    std::function<void(const CaptureRegion&)> winoneScroll;
    std::function<void()> winoneSelected;
    std::function<bool()> winoneBeforeOutput;
    std::function<std::wstring()> winoneSaveAs;
    cv::Mat frozenScreen;`],
]);

await adapt('src/capture/CaptureOverlayMultiMonitor.cpp', [
    ["#include \"capture/CaptureOverlay.h\"", "#include \"capture/CaptureOverlay.h\"\n#include \"snow_display.h\""],
    ['    HDC hdcScreen = GetDC(nullptr);', `    ::ScreenCapture::dropCachedFrames();
    auto displayPixels = ::ScreenCapture::capture(x, y, w, h);
    if (displayPixels.size() == static_cast<size_t>(w) * h * 4) {
        m_state.frozenScreen = cv::Mat(h, w, CV_8UC4, displayPixels.data()).clone();
        return true;
    }
    HDC hdcScreen = GetDC(nullptr);`],
    ['bool CaptureOverlay::freezeScreen() {\n    releaseFrozenSurface();', `bool CaptureOverlay::freezeScreen() {
    releaseFrozenSurface();
    // Only the separately built private-desktop probe exports this provider.
    using Fixture = bool(*)(void*);
    if (auto fixture = reinterpret_cast<Fixture>(GetProcAddress(GetModuleHandleW(nullptr), "WinOneNativeCaptureFixture")))
        return fixture(&m_state.frozenScreen);`],
]);
// Restored desktop frames belong to the normal selection canvas. A modeless
// pin is sized to the work area and would turn a full desktop into a long image.
await adapt('src/capture/CaptureOverlay.h', [
    ['RecordScopeMode initialRecordScope = RecordScopeMode::Region);',
     'RecordScopeMode initialRecordScope = RecordScopeMode::Region, const cv::Mat& restoredScreen = {});'],
]);
await adapt('src/capture/CaptureOverlay.cpp', [
    ['RecordScopeMode initialRecordScope) {', 'RecordScopeMode initialRecordScope, const cv::Mat& restoredScreen) {'],
    // The nested file dialog loop still dispatches queued input, including
    // messages for secondary viewports. Keep painting and Host timers alive.
    ['            if (msg == WM_ERASEBKGND) return 1;', `            if (msg == WM_ERASEBKGND) return 1;
            if (self->m_state.hoverMenu.modalDialogActive &&
                ((msg >= WM_KEYFIRST && msg <= WM_KEYLAST) ||
                 (msg >= WM_MOUSEFIRST && msg <= WM_MOUSELAST) ||
                 msg == WM_CLOSE || msg == WM_ACCESSIBILITY_INVOKE_TOOLBAR)) return 0;`],
    ['if (self->m_state.state.load() == OverlayState::Idle || self->m_state.hoverMenu.modalDialogActive ||',
     'if (!self->isOverlayVisible() || self->m_state.state.load() == OverlayState::Idle || self->m_state.hoverMenu.modalDialogActive ||'],
    ['const auto freezeStarted = std::chrono::steady_clock::now();\n    if (!freezeScreen()) {',
     `const auto freezeStarted = std::chrono::steady_clock::now();
    if (!restoredScreen.empty()) {
        releaseFrozenSurface();
        m_state.frozenScreen = restoredScreen;
    } else if (!freezeScreen()) {`],
    ['    m_state.isMarkupToolActive = true;\n\n    // 尽量保持在贴图', '    m_state.isMarkupToolActive = false;\n\n    // 尽量保持在贴图'],
    ['void CaptureOverlay::confirmSelection(CaptureCompletion completion) {', `void CaptureOverlay::confirmSelection(CaptureCompletion completion) {
    if (m_state.winoneBeforeOutput && !m_state.winoneBeforeOutput()) return;`],
    ['void CaptureOverlay::shutdown() {', 'void CaptureOverlay::shutdown() {\n    m_input.shutdownDetection();'],

    ['    CaptureRegion region{x1 + offsetX, y1 + offsetY, w, h, collage ? 0.0f : m_state.cornerRadius};', `    CaptureRegion region{x1 + offsetX, y1 + offsetY, w, h, collage ? 0.0f : m_state.cornerRadius};
    // Keep editor completion callbacks intact when Host rejects a delivery.
    // Pin edits are owned by PinWindow and retain its normal completion path.
    auto finishWinOne = [this](bool trimMemory) {
        syncCaptureTextEditingBridge(false);
        m_state.state = OverlayState::Idle;
        ReleaseCapture();
        ShortcutHintOverlay::instance().hide();
        cleanupAfterDelivery(trimMemory);
    };
    if (m_winoneRecording && m_state.mode == OverlayMode::RecordRegion) {
        if (!m_winoneRecording(region, m_state.recordSetup)) return;
        finishWinOne(false);
        return;
    }
    if (m_winoneDelivery && m_state.mode != OverlayMode::RecordRegion && m_winoneCanvasOwner && m_winoneCanvasOwner()) {
        const cv::Mat& shown = m_state.winoneShowTranslated && !m_state.winoneTranslated.empty()
            ? m_state.winoneTranslated : cropped;
        if (!m_winoneDelivery(region, shown, completion)) return;
        finishWinOne(true);
        return;
    }`],
    ['void CaptureOverlay::resetTransientOverlayState() {', 'void CaptureOverlay::resetTransientOverlayState() {\n    m_state.winoneScrollReady = false;\n    m_state.winoneLiveCapture = false;\n    m_state.winoneMoveTool = false;\n    m_state.winoneRegionTool = false;\n    m_state.winoneProgress = -1;\n    m_state.winoneProgressText.clear();\n    m_state.winoneTranslated.release();\n    m_state.winoneShowTranslated = false;'],
    ['            return self->m_input.handleMessage(primaryHwnd, msg, wParam, forwardedLParam);', `            if (self->m_state.winoneCollectionInput && self->m_state.winoneCollectionInput(primaryHwnd,msg,wParam,forwardedLParam)) return 0;
            const bool wasSelecting = self->m_state.state.load() == OverlayState::Selecting;
            const auto result = self->m_input.handleMessage(primaryHwnd, msg, wParam, forwardedLParam);
            if (msg == WM_LBUTTONUP && wasSelecting && self->m_state.state.load() == OverlayState::Selected && self->m_state.winoneSelected)
                self->m_state.winoneSelected();
            return result;`],
]);
{
    const relative = 'src/capture/RecordingIndicator.cpp';
    let text = prepared.get(relative).toString('utf8');
    const begin = text.indexOf('void RecordingIndicator::showCompleted(');
    const end = text.indexOf('\nvoid RecordingIndicator::', begin + 1);
    if (begin < 0 || end < 0) throw Error('Community completion toolbar changed');
    let body = text.slice(begin, end);
    body = body.replace('const HMONITOR monitor = MonitorFromPoint(cursor, MONITOR_DEFAULTTONEAREST);',
        'const HMONITOR monitor = m_hwnd ? MonitorFromWindow(m_hwnd, MONITOR_DEFAULTTONEAREST) : MonitorFromPoint(cursor, MONITOR_DEFAULTTONEAREST);');
    body = body.replace('        x = curRect.left;', `        x = std::clamp(static_cast<int>((curRect.left + curRect.right - width) / 2),
            static_cast<int>(monitorInfo.rcWork.left), static_cast<int>(std::max<LONG>(monitorInfo.rcWork.left, monitorInfo.rcWork.right - width)));`);
    prepared.set(relative, Buffer.from(text.slice(0, begin) + body + text.slice(end)));
}
{
    const relative = 'src/capture/ScrollCaptureOverlayControlBar.cpp';
    let text = prepared.get(relative).toString('utf8');
    const begin = text.indexOf('    const std::array<RECT, 10> candidates = {');
    const end = text.indexOf('\n        chosen = candidates.back();', begin);
    if (begin < 0 || end < 0) throw Error('Community scrolling toolbar placement changed');
    text = text.slice(0, begin) + `    // Keep every candidate centered on the captured picture. Only screen
    // clamping may move it horizontally; avoid covering the capture if possible.
    const int centerX = (m_captureRect.left + m_captureRect.right - barW) / 2;
    const std::array<RECT, 5> candidates = {
        clampToBounds(work, edge, centerX, m_captureRect.bottom + gap),
        clampToBounds(work, edge, centerX, m_captureRect.top - barH - gap),
        clampToBounds(monRect, tightEdge, centerX, m_captureRect.bottom + tightEdge),
        clampToBounds(monRect, tightEdge, centerX, m_captureRect.top - barH - tightEdge),
        clampToBounds(work, edge, centerX, work.bottom - barH - edge)
    };
` + text.slice(end);
    prepared.set(relative, Buffer.from(text));
}
await adapt('src/capture/WindowElementDetector.h', [
    ['    ~WindowElementDetector();', '    ~WindowElementDetector();\n    void shutdown();'],
]);
{
    const file = 'src/core/utils/OutOfProcessFileDialog.cpp';
    const text = prepared.get(file).toString('utf8');
    const first = text.indexOf('    // 严格白名单');
    const last = text.indexOf('    return buf;', first);
    if (first < 0 || last < 0) throw Error('File-dialog host check changed');
    prepared.set(file, Buffer.from(text.slice(0, first) +
        '    if (filenameLower != L"winone.capture.exe" && filenameLower != L"winone.nativecapture.probe.exe") return {};\n' + text.slice(last)));
}
await adapt('src/core/utils/OutOfProcessFileDialog.h', [
    ['    OutOfProcessFileDialog() = delete;', '    OutOfProcessFileDialog() = delete;\n    static bool activateCurrent();'],
]);
await adapt('src/core/utils/OutOfProcessFileDialog.cpp', [
    ['FileDialogResult OutOfProcessFileDialog::show(const FileDialogRequest& request) {', `bool OutOfProcessFileDialog::activateCurrent() {
    return bringWorkerDialogToForeground(g_activeDialogWorkerPid.load(std::memory_order_acquire));
}

FileDialogResult OutOfProcessFileDialog::show(const FileDialogRequest& request) {`],
    // The worker owns the Shell window locally. Inherit only the owner's
    // window band, never its HWND or thread input queue.
    ['struct AnchorCenterPoint {', 'struct AnchorCenterPoint {\n    bool topmost = false;'],
    ['    pt.valid = true;', '    pt.valid = true;\n    pt.topmost = ownerHwnd && (GetWindowLongPtrW(ownerHwnd, GWL_EXSTYLE) & WS_EX_TOPMOST);'],
    ['{"anchorValid", anchor.valid},', '{"anchorValid", anchor.valid},\n        {"anchorTopmost", anchor.topmost},'],
    ['    outAnchor.valid = j.value("anchorValid", false);', '    outAnchor.valid = j.value("anchorValid", false);\n    outAnchor.topmost = j.value("anchorTopmost", false);'],
    ['            WS_EX_TOOLWINDOW,', '            WS_EX_TOOLWINDOW | (pt.topmost ? WS_EX_TOPMOST : 0),'],
    // Keep the frozen canvas above pinned source windows throughout the modal loop.
    [`    //   1. 临时禁用父窗防重入，并若父窗处于 WS_EX_TOPMOST（如全屏截图覆盖层 / 置顶贴图）则临时降级为 NOTOPMOST，
    //      确保系统文件选择框 100% 浮于最前端可见且不被全屏覆盖层死死遮住；`, '    //   1. Disable the owner without changing its window band.'],
    [`    const bool wasTopMost = ownsModalWindow &&
        ((GetWindowLongPtrW(modalOwner, GWL_EXSTYLE) & WS_EX_TOPMOST) != 0);

    if (ownsModalWindow) {
        if (wasEnabled) {
            EnableWindow(modalOwner, FALSE);
        }
        if (wasTopMost) {
            SetWindowPos(modalOwner, HWND_NOTOPMOST, 0, 0, 0, 0,
                         SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_NOOWNERZORDER);
        }
    }`, '    if (wasEnabled) EnableWindow(modalOwner, FALSE);'],
    [`        if (wasTopMost) {
            SetWindowPos(modalOwner, HWND_TOPMOST, 0, 0, 0, 0,
                         SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_NOOWNERZORDER);
        }
        if (wasEnabled) {`, '        if (wasEnabled) {'],
    [`        // 三跳跨进程（GPUI -> Tools3000 -> FileDialogWorker）Z-Order 物理托举：
        // 短暂置顶随即还原 NOTOPMOST，确保系统文件选择框 100% 浮于 GPUI 设置窗正上方绝不藏背！
        SetWindowPos(ctx.found, HWND_TOPMOST, 0, 0, 0, 0,
                     SWP_NOMOVE | SWP_NOSIZE | SWP_SHOWWINDOW);
        SetWindowPos(ctx.found, HWND_NOTOPMOST, 0, 0, 0, 0,
                     SWP_NOMOVE | SWP_NOSIZE | SWP_SHOWWINDOW);
        BringWindowToTop(ctx.found);`, '        BringWindowToTop(ctx.found);'],
    // Assign the upstream kill-on-close job before the worker can create a window.
    ['            FALSE,\n            0,\n            nullptr,', '            FALSE,\n            CREATE_SUSPENDED,\n            nullptr,'],
    ['    AllowSetForegroundWindow(pi.dwProcessId);', `    AllowSetForegroundWindow(pi.dwProcessId);
    if (!hJob || ResumeThread(pi.hThread) == static_cast<DWORD>(-1)) {
        TerminateProcess(pi.hProcess, ERROR_CANCELLED); WaitForSingleObject(pi.hProcess, 5000);
        if (hJob) CloseHandle(hJob);
        CloseHandle(pi.hThread); CloseHandle(pi.hProcess);
        LOG_ERROR("Cannot attach native file-dialog child to its owner"); return {};
    }`],
    // A shutdown interrupts the modal wait. Never reopen the chooser in the
    // capture process on this path, even if the worker is still winding down.
    ['    HWND modalOwner,\n    DWORD maxWaitMs', '    HWND modalOwner,\n    bool& repostQuit,\n    DWORD maxWaitMs'],
    ['    bool repostQuit = false;\n', ''],
    ['    if (repostQuit) {\n        PostQuitMessage', `    if (repostQuit) {
        TerminateProcess(hProcess, ERROR_CANCELLED);
        WaitForSingleObject(hProcess, kWorkerTerminateWaitMs);
        PostQuitMessage`],
    ['    const bool completed = waitForWorkerPumpingModalMessages(', '    bool quitting = false;\n    const bool completed = waitForWorkerPumpingModalMessages('],
    ['request.ownerHwnd, maxWaitMs);', 'request.ownerHwnd, quitting, maxWaitMs);'],
    ['    if (exitCode != 0 || !std::filesystem::exists(outPath, ec)) {', `    if (quitting || exitCode == ERROR_CANCELLED) {
        FileDialogResult cancelled;
        cancelled.cancelled = true;
        cancelled.ranOutOfProcess = true;
        return cancelled;
    }
    if (exitCode != 0 || !std::filesystem::exists(outPath, ec)) {`],
]);
await adapt('src/capture/WindowElementDetector.cpp', [
    ['WindowElementDetector::~WindowElementDetector() {', 'WindowElementDetector::~WindowElementDetector() { shutdown(); }\n\nvoid WindowElementDetector::shutdown() {'],
]);
await adapt('src/capture/CaptureInput.h', [
    ['    void endDetectionSession();', `    void endDetectionSession();
    void shutdownDetection() { m_elementDetector.shutdown(); }
    void winoneCancelHoverTimers(HWND hwnd) { cancelHoverMenuTimers(hwnd); }`],
]);
await adapt('src/core/utils/WinUtils.h', [
    ['    static bool isWindowVisibleOnCurrentDesktop(HWND hwnd);',
     '    static bool isWindowVisibleOnCurrentDesktop(HWND hwnd);\n    static void releaseThreadDesktopManager();'],
]);
{
    const relative = 'src/core/utils/WinUtilsWindowDwm.cpp';
    let text = prepared.get(relative).toString('utf8').replace(/\r\n/g, '\n');
    const first = text.indexOf('    struct ThreadLocalVdm {');
    const last = text.indexOf('    thread_local ThreadLocalVdm tlsVdm;', first);
    if (first < 0 || last < 0) throw Error('Upstream virtual-desktop lifetime anchor changed');
    const declaration = text.slice(first, last + '    thread_local ThreadLocalVdm tlsVdm;'.length);
    text = text.slice(0, first) + text.slice(last + '    thread_local ThreadLocalVdm tlsVdm;'.length);
    const anchor = 'bool WinUtils::isWindowVisibleOnCurrentDesktop(HWND hwnd) {';
    if (text.split(anchor).length !== 2) throw Error('Upstream visibility function changed');
    text = text.replace(anchor, `namespace {\n${declaration}\n}\n
// Release this apartment-bound COM object before CRT/TLS teardown enters the
// loader lock. The same cache and visibility algorithm remain in use.
void WinUtils::releaseThreadDesktopManager() {
    tlsVdm.mgr.Reset();
    if (tlsVdm.ownCom) { CoUninitialize(); tlsVdm.ownCom = false; }
    tlsVdm.attempted = false;
}

${anchor}`);
    prepared.set(relative, Buffer.from(text));
}
await adapt('src/capture/WindowElementDetector.cpp', [
    ['        CoUninitialize();', '        tools3000::core::WinUtils::releaseThreadDesktopManager();\n        CoUninitialize();'],
]);

// Do not report a successful capture of fabricated pixels after a failed OS
// capture. The private test target provides its explicit fixture above instead.
// Failed freezes now cancel directly in CaptureOverlay::startCapture.

await adapt('src/capture/CaptureRendererMarkup.cpp', [
    ['    if (!state.markupBaseReady || state.markup.elementCount() == 0 || !m_renderTarget) return;',
     '    if (!m_renderTarget || (!(state.winoneShowTranslated && !state.winoneTranslated.empty()) && (!state.markupBaseReady || state.markup.elementCount() == 0))) return;'],
    ['        cv::Mat composite = state.markup.getCompositeImage(true, state.isManipulating);',
     '        cv::Mat composite = state.winoneShowTranslated && !state.winoneTranslated.empty() ? state.winoneTranslated : state.markup.getCompositeImage(true, state.isManipulating);'],
]);
// Only the isolated probe reads GDI-compatible pixels and resizes its HWND.
await adapt('src/capture/CaptureOverlayMultiMonitor.cpp', [
    ['multi_monitor_policy::parseOverlayRendererPreference(configuredRenderer);',
     'GetProcAddress(GetModuleHandleW(nullptr), "WinOneNativeRenderedFrame") ? CaptureOverlayRendererPreference::Software : multi_monitor_policy::parseOverlayRendererPreference(configuredRenderer);'],
]);
await adapt('src/capture/CaptureRenderer.cpp', [
    ['            hr = m_d2dFactory->CreateHwndRenderTarget(swProps,',
     '            if (GetProcAddress(GetModuleHandleW(nullptr), "WinOneNativeRenderedFrame")) swProps.usage = D2D1_RENDER_TARGET_USAGE_GDI_COMPATIBLE;\n            hr = m_d2dFactory->CreateHwndRenderTarget(swProps,'],
]);
await adapt('src/capture/CaptureRenderer.h', [
    ['    Microsoft::WRL::ComPtr<IDWriteTextFormat> m_infoTextFormat;',
     '    Microsoft::WRL::ComPtr<IDWriteTextFormat> m_infoTextFormat;\n    Microsoft::WRL::ComPtr<IDWriteTextFormat> m_winoneToolbarTextFormat;'],
]);
await adapt('src/capture/CaptureRenderer.cpp', [
    ['    m_infoTextFormat.Reset();', '    m_infoTextFormat.Reset();\n    m_winoneToolbarTextFormat.Reset();'],
    ['    m_infoTextFormat = std::move(infoFormat);', `    ComPtr<IDWriteTextFormat> toolbarFormat;
    hr = m_dwriteFactory->CreateTextFormat(uiFontFamily, nullptr, DWRITE_FONT_WEIGHT_NORMAL,
        DWRITE_FONT_STYLE_NORMAL, DWRITE_FONT_STRETCH_NORMAL, 14.f * scale, L"zh-CN", toolbarFormat.GetAddressOf());
    if (FAILED(hr) || !toolbarFormat) return false;
    toolbarFormat->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_LEADING);
    toolbarFormat->SetParagraphAlignment(DWRITE_PARAGRAPH_ALIGNMENT_CENTER);
    toolbarFormat->SetWordWrapping(DWRITE_WORD_WRAPPING_NO_WRAP);
    m_winoneToolbarTextFormat = std::move(toolbarFormat);
    m_infoTextFormat = std::move(infoFormat);`],
]);
await adapt('src/capture/CaptureRenderer.h', [
    ["    void renderLogicalScene(CaptureState& state, const MonitorViewportSurface* activeVp);", "    void renderLogicalScene(CaptureState& state, const MonitorViewportSurface* activeVp);\n    void renderWinOneScene(CaptureState& state, const MonitorViewportSurface* activeVp);"],
]);
await adapt('src/capture/CaptureRendererHud.cpp', [
    ["void CaptureRenderer::renderLogicalScene(CaptureState& state, const MonitorViewportSurface* activeVp) {", `void CaptureRenderer::renderLogicalScene(CaptureState& state, const MonitorViewportSurface* activeVp) {
    renderWinOneScene(state, activeVp);
    if (!m_renderTarget) return;
    const auto dx = activeVp ? -static_cast<float>(activeVp->spec.logicalOffsetX) : 0.f;
    const auto dy = activeVp ? -static_cast<float>(activeVp->spec.logicalOffsetY) : 0.f;
    m_renderTarget->SetTransform(D2D1::Matrix3x2F::Translation(dx, dy));
    const auto drawWinOneProgress = [&] {
        if (state.winoneProgress < 0 || state.winoneProgressText.empty() || !m_infoTextFormat) return;
        const auto size = logicalCanvasSize();
        const float width = (std::min)(400.f, size.width - 32.f);
        const float x = (std::max)(16.f, ((std::min)(state.dragStart.x, state.dragEnd.x) + (std::max)(state.dragStart.x, state.dragEnd.x) - width) * .5f);
        const float y = (std::min)(size.height - 68.f, static_cast<float>((std::max)(state.dragStart.y, state.dragEnd.y)) + 12.f);
        m_renderTarget->FillRoundedRectangle(D2D1::RoundedRect(D2D1::RectF(x, y, x + width, y + 48), 6, 6), m_infoBgBrush.Get());
        m_renderTarget->DrawTextW(state.winoneProgressText.c_str(), static_cast<UINT32>(state.winoneProgressText.size()),
            m_infoTextFormat.Get(), D2D1::RectF(x + 12, y + 4, x + width - 12, y + 31), m_infoTextBrush.Get());
        m_renderTarget->FillRectangle(D2D1::RectF(x + 12, y + 36, x + width - 12, y + 40), m_dimBrush.Get());
        m_renderTarget->FillRectangle(D2D1::RectF(x + 12, y + 36, x + 12 + (width - 24) * std::clamp(state.winoneProgress, 0.f, 1.f), y + 40), m_borderBrush.Get());
    };
    drawWinOneProgress();
    if (state.winoneCollectionDraw)
        state.winoneCollectionDraw(m_renderTarget.Get(), m_infoTextFormat.Get(), m_infoTextBrush.Get(), m_infoBgBrush.Get());
    m_renderTarget->SetTransform(D2D1::Matrix3x2F::Identity());
    if (auto readback = reinterpret_cast<void(*)(void*)>(GetProcAddress(GetModuleHandleW(nullptr), "WinOneNativeRenderedFrame")))
        readback(m_renderTarget.Get());
}

void CaptureRenderer::renderWinOneScene(CaptureState& state, const MonitorViewportSurface* activeVp) {`],
]);

await adapt('src/capture/CaptureInputCommands.cpp', [
    ['    switch (button.command) {\n        case ToolbarCommand::SelectTool:', `    switch (button.command) {
        case ToolbarCommand::WinOneScan:
            if (m_state->winoneScan) m_state->winoneScan(); return;
        case ToolbarCommand::WinOnePrevious: if (m_state->winoneAction) m_state->winoneAction("previous"); return;
        case ToolbarCommand::WinOneNext: if (m_state->winoneAction) m_state->winoneAction("next"); return;
        case ToolbarCommand::WinOneHistory: if (m_state->winoneAction) m_state->winoneAction("history"); return;
        case ToolbarCommand::WinOneRepeat: if (m_state->winoneAction) m_state->winoneAction("repeat"); return;
        case ToolbarCommand::WinOneCursor: if (m_state->winoneAction) m_state->winoneAction("cursor"); return;
        case ToolbarCommand::WinOneCollect:
            if (m_state->winoneCollect) m_state->winoneCollect(); return;
        case ToolbarCommand::WinOneMove:
        case ToolbarCommand::WinOneRegion:
            m_state->winoneMoveTool = button.command == ToolbarCommand::WinOneMove;
            m_state->winoneRegionTool = button.command == ToolbarCommand::WinOneRegion;
            m_state->isMarkupToolActive = false;
            if (m_state->activeElement) m_state->activeElement->isActive = false;
            m_state->activeElement = nullptr;
            m_state->toolbarLayoutValid = false;
            m_renderer->invalidate(); return;
        case ToolbarCommand::WinOneCover:
            setCurrentTool(MarkupTool::Rectangle);
            m_state->winoneCoverTool = true;
            winone::capture::markup_preferences::load(*m_state, MarkupTool::Rectangle, true);
            m_renderer->invalidate(); return;
        case ToolbarCommand::WinOneCustomize:
            openDropdownMenu(DropdownType::WinOneToolbar, button.rect); return;
        case ToolbarCommand::WinOneRecordCodec:
            if (m_state->recordSetup.format != RecordFormat::GIF) openDropdownMenu(DropdownType::WinOneCodec, button.rect); return;
        case ToolbarCommand::WinOneGifQuality:
            openDropdownMenu(DropdownType::WinOneQuality, button.rect); return;
        case ToolbarCommand::WinOneGifSeconds:
            openDropdownMenu(DropdownType::WinOneSeconds, button.rect); return;
        case ToolbarCommand::WinOneRecordCursor:
            m_state->winoneRecordCursor = !m_state->winoneRecordCursor;
            m_state->toolbarLayoutValid = false; m_renderer->invalidate(); return;
        case ToolbarCommand::WinOneRecordDestination:
            if (m_state->winoneChooseDestination) m_state->winoneChooseDestination(); return;
        case ToolbarCommand::WinOneRetake:
            if (m_state->winoneRetake) m_state->winoneRetake(); return;
        case ToolbarCommand::WinOneSaveAs:
            triggerSaveSelectionAs(m_hwnd); return;
        case ToolbarCommand::WinOneRecordGif:
            if (m_state->winonePrepareRecording && !m_state->winonePrepareRecording(true)) return;
            transitionToRecordMode(*m_state);
            m_state->recordSetup.format = RecordFormat::GIF;
            m_state->recordSetup.fps = 15;
            m_renderer->markMarkupDirty(); m_renderer->invalidate(); return;
        case ToolbarCommand::SelectTool:`],
    ['                if(m_cancelCb) m_cancelCb(); \n                ocrCb(region, cropped);', '                ocrCb(region, cropped);'],
    ['                if (m_cancelCb) m_cancelCb();\n                trCb(region, cropped);', '                trCb(region, cropped);'],
]);
await adapt('src/capture/CaptureShortcutPolicy.h', [
    ['        const CaptureNormalizedModifiers res = resolveLiveModifierKeys(raw);',
     `        // On a non-input desktop GetAsyncKeyState cannot see the keyboard.
        // Preserve that desktop's queued modifier state in this case.
        BOOL inputDesktop = TRUE;
        if (GetUserObjectInformationW(GetThreadDesktop(GetCurrentThreadId()), UOI_IO,
                                      &inputDesktop, sizeof(inputDesktop), nullptr) && !inputDesktop)
            raw.hasPendingKeyUpInQueue = true;
        const CaptureNormalizedModifiers res = resolveLiveModifierKeys(raw);`],
    ['? CaptureShortcutAction::QuickSaveSelection\n                        : CaptureShortcutAction::SaveSelectionAs;',
     '? CaptureShortcutAction::SaveSelectionAs\n                        : CaptureShortcutAction::QuickSaveSelection;'],
    ['        if (ctx.editingText) {\n            if (vk == VK_ESCAPE) {', `        if (ctx.editingText && ctrl && vk == 'S') {
            out.action = shift ? CaptureShortcutAction::SaveSelectionAs : CaptureShortcutAction::QuickSaveSelection;
            return out;
        }
        if (ctx.editingText) {
            if (vk == VK_ESCAPE) {`],
]);
await adapt('src/capture/CaptureInputCommands.cpp', [
    ['void CaptureInput::triggerSaveSelectionAs(HWND hwnd) {', `void CaptureInput::triggerSaveSelectionAs(HWND hwnd) {
    if (m_state && m_state->winoneSaveAs) {
        closeAllCapturePopups(*m_state, false); commitPendingMarkupForDelivery();
        const auto path = m_state->winoneSaveAs();
        if (!path.empty() && m_confirmCb) m_confirmCb({CaptureCompletionAction::SaveAs,
            tools3000::core::WinUtils::wstringToUtf8(path), formatForSavePath(std::filesystem::path(path), 1)});
        return;
    }`],
]);
await adapt('src/capture/CaptureInputBeautyAndPopovers.cpp', [
    ['if (rightAction == CaptureCompletionAction::QuickSave) { triggerQuickSave(); return; }',
     'if (rightAction == CaptureCompletionAction::SaveAs) { triggerSaveSelectionAs(hwnd); return; }'],
]);
await adapt('src/capture/CaptureToolbarAccessibility.h', [
    ['case ToolbarCommand::QuickSave: return bindings::saveDescription(zh);',
     `case ToolbarCommand::QuickSave: return zh ? L"保存" : L"Save";
        case ToolbarCommand::WinOneSaveAs: return zh ? L"另存为" : L"Save as";`],
]);
await adapt('src/capture/CaptureRendererToolbar.cpp', [
    ['L"另存为 · 右键快速保存" : L"Save As · Right-click to quick save"', 'L"保存" : L"Save"'],
    ['            bool isDisabled = false;', `            if (!button.isSecondary) {
                if (button.command == ToolbarCommand::SelectTool)
                    isActiveTool = state.isMarkupToolActive && button.tool == state.currentTool &&
                        !(button.tool == MarkupTool::Rectangle && state.winoneCoverTool);
                if (button.command == ToolbarCommand::WinOneCover) isActiveTool = state.isMarkupToolActive && state.currentTool == MarkupTool::Rectangle && state.winoneCoverTool;
                if (button.command == ToolbarCommand::WinOneMove) isActiveTool = state.winoneMoveTool;
                if (button.command == ToolbarCommand::WinOneRegion) isActiveTool = state.winoneRegionTool;
            }
            bool isDisabled = false;`],
]);
{
    const relative = 'src/capture/CaptureInputCommands.cpp';
    let text = prepared.get(relative).toString('utf8');
    const begin = text.indexOf('        case ToolbarCommand::PinWindow: {');
    const end = text.indexOf('        case ToolbarCommand::ScrollCapture:', begin);
    if (begin < 0 || end < 0) throw Error('Community pin delivery changed');
    text = text.slice(0, begin) + `        case ToolbarCommand::PinWindow:
            if (m_confirmCb) m_confirmCb({CaptureCompletionAction::Pin});
            return;

` + text.slice(end);
    const scroll = '    RECT capRect = {x1 + offsetX, y1 + offsetY, x1 + offsetX + w, y1 + offsetY + h};';
    if (text.split(scroll).length !== 2) throw Error('Community scroll selection changed');
    text = text.replace(scroll, scroll + `
            if (m_state->winoneScroll) {
                m_state->winoneScroll(CaptureRegion{capRect.left, capRect.top, w, h});
                return;
            }`);
    prepared.set(relative, Buffer.from(text));
}
await adapt('src/capture/CaptureInputKeyboard.cpp', [
    ['                const auto route = resolveLongImageWheelRoute(\n                    *m_state, wheelPt, wheelBtn != nullptr, ctrlDown, shiftDown);',
     '                const auto route = wheelBtn == nullptr ? LongImageWheelRoute::CanvasZoom : resolveLongImageWheelRoute(\n                    *m_state, wheelPt, true, ctrlDown, shiftDown);'],
    ['                case CaptureShortcutAction::HierarchicalEscape:', `                case CaptureShortcutAction::HierarchicalEscape:
                    if (!hasAnyCapturePopupOpen(*m_state) && !keyCtx.editingText) {
                        if (m_cancelCb) m_cancelCb();
                        return 0;
                    }`],
]);
await adapt('src/capture/CaptureInteractionPolicy.h', [
    ['return isRightClick ? CaptureCompletionAction::QuickSave : CaptureCompletionAction::SaveAs;',
     'return isRightClick ? CaptureCompletionAction::SaveAs : CaptureCompletionAction::QuickSave;'],
    ['    // 4. 命中当前激活图元手柄或画布已有图元：进入编辑/选中', `    // Ordinary screenshot double-clicks confirm even with an annotation tool
    // selected. Text editing, controls, long images and recording keep their
    // own input behavior; the UI and selection-handle guards above still apply.
    if (state.mode == OverlayMode::Screenshot && !state.isLongImageMode() &&
        !(state.activeElement && state.activeElement->isEditing)) {
        return DoubleClickIntent::ConfirmSelectionAndCopy;
    }

    // 4. 命中当前激活图元手柄或画布已有图元：进入编辑/选中`],
]);
await adapt('src/capture/CaptureInputMouse.cpp', [
    [`                    case DoubleClickIntent::ConfirmSelectionAndCopy:
                        if (cleanupFirstClickArtifactsBeforeConfirm(*m_state, ghostElementIdToIgnore)) {
                            m_renderer->markMarkupDirty();
                        }
                        if (m_confirmCb) m_confirmCb({CaptureCompletionAction::Default});`,
     `                    case DoubleClickIntent::ConfirmSelectionAndCopy:
                        if (m_state->isLongImageMode()) return 0;
                        if (cleanupFirstClickArtifactsBeforeConfirm(*m_state, ghostElementIdToIgnore)) {
                            m_renderer->markMarkupDirty();
                        }
                        if (m_confirmCb) m_confirmCb({m_state->mode == OverlayMode::Screenshot
                            ? CaptureCompletionAction::Copy : CaptureCompletionAction::Default});`],
    ['                cv::Point local = inSelection ? toMarkupPoint(point) : cv::Point{0, 0};', `                cv::Point local = inSelection ? toMarkupPoint(point) : cv::Point{0, 0};
                // WinOne exposes distinct selection and annotation-move tools.
                // Delegate the actual movement to the community input engine.
                if (m_state->winoneRegionTool && inSelection) {
                    const auto hit = hitTestSelectionBox(point);
                    m_state->isAdjustingSelection = true;
                    m_state->selAdjustHandle = hit == HitArea::None ? HitArea::Body : hit;
                    m_state->selAdjustLast = point;
                    m_state->longCanvas.lastSelAdjustDocPt = m_state->screenToDoc(px, py);
                    return 0;
                }
                if (m_state->winoneMoveTool && (!inSelection || !m_state->markup.getElementAtEx(local).element)) return 0;
                if (!m_state->winoneMoveTool && !m_state->winoneRegionTool && inSelection) {
                    auto hit = m_state->markup.getElementAtEx(local);
                    if (hit.element && hit.element->tool == MarkupTool::Number && m_state->winoneEditNumber) {
                        if (m_state->activeElement) m_state->activeElement->isActive = false;
                        m_state->activeElement = hit.element;
                        hit.element->isActive = true;
                        m_state->winoneEditNumber(hit.element->id);
                        m_renderer->markMarkupDirty(); m_renderer->invalidate();
                        return 0;
                    }
                }`],
    ['        case WM_RBUTTONUP: {', `        case WM_RBUTTONUP: {
            if (!m_state->isLongImageMode() && m_state->dropdownMenu.type == DropdownType::None &&
                m_state->sliderPopup.type == SliderPopupType::None && m_state->openSubmenu == SubmenuType::None) {
                if (m_cancelCb) m_cancelCb();
                return 0;
            }`],
]);
await adapt('src/capture/CaptureInput.cpp', [
    ['const MarkupColor mainCol = fillOn ? m_state->currentShapeFillColor : m_state->currentColor;\n            auto* elem = m_state->markup.drawRectangle',
     'const MarkupColor mainCol = fillOn && !m_state->winoneCoverTool ? m_state->currentShapeFillColor : m_state->currentColor;\n            auto* elem = m_state->markup.drawRectangle'],
    ['            auto* elem = m_state->markup.addWatermark(start, end, wmText, 0.22f, -30.0f);', `            if (!m_state->winoneStamp.empty()) wmText = m_state->winoneStamp;
            auto* elem = m_state->markup.addWatermark(start, end, wmText, m_state->winoneStampOpacity, m_state->winoneStampAngle);`],
    ['#include "capture/CaptureInputInternal.h"', '#include "capture/CaptureInputInternal.h"\n#include "markup_preferences.h"'],
    ['void CaptureInput::setCurrentTool(MarkupTool tool) {', `void CaptureInput::setCurrentTool(MarkupTool tool) {
    m_state->winoneCoverTool = false;
    m_state->winoneMoveTool = false; m_state->winoneRegionTool = false;
    `],
    ['    m_state->currentTool = tool;\n    if (slotPrefChanged)', '    winone::capture::markup_preferences::load(*m_state, tool);\n    m_state->currentTool = tool;\n    if (slotPrefChanged)'],
    ['void CaptureInput::toggleOrSetTool(MarkupTool tool) {', `void CaptureInput::toggleOrSetTool(MarkupTool tool) {
    // Cover shares the rectangle renderer, but is a separate toolbar tool.
    if (tool == MarkupTool::Rectangle && m_state->winoneCoverTool) {
        setCurrentTool(tool); return;
    }`],

    ['            return handleMouseMessage(hwnd, msg, wParam, lParam);', `        {
            const auto result = handleMouseMessage(hwnd, msg, wParam, lParam);
            if (msg == WM_LBUTTONUP || msg == WM_LBUTTONDBLCLK)
                winone::capture::markup_preferences::save(*m_state);
            return result;
        }`],
    ['            return handleKeyAndWheelMessage(hwnd, msg, wParam, lParam);', `        {
            const auto result = handleKeyAndWheelMessage(hwnd, msg, wParam, lParam);
            if (msg == WM_KEYDOWN || msg == WM_SYSKEYDOWN || msg == WM_MOUSEWHEEL)
                winone::capture::markup_preferences::save(*m_state);
            return result;
        }`],
]);
await adapt('src/capture/CaptureInputBeautyAndPopovers.cpp', [
    ['#include "capture/CaptureInputInternal.h"', '#include "capture/CaptureInputInternal.h"\n#include "markup_preferences.h"'],
    ['    executeToolbarCommand(button);\n    if (m_renderer)', '    executeToolbarCommand(button);\n    winone::capture::markup_preferences::save(*m_state);\n    if (m_renderer)'],
]);
await adapt('src/capture/CaptureInputCommands.cpp', [
    ['#include "capture/CaptureInputInternal.h"', '#include "capture/CaptureInputInternal.h"\n#include "markup_preferences.h"'],
    ['        case ToolbarCommand::SelectTool:\n            if (!button.isSecondary) {', `        case ToolbarCommand::SelectTool:
            if (button.tool == MarkupTool::Watermark && m_state->winoneAction) m_state->winoneAction("watermark");
            if (!button.isSecondary) {`],
]);
{
    const relative = 'src/capture/CaptureInputMouse.cpp';
    let text = prepared.get(relative).toString('utf8');
    const begin = text.indexOf('        case WM_LBUTTONDBLCLK: {');
    const end = text.indexOf('        case WM_RBUTTONUP:', begin);
    let part = text.slice(begin, end);
    const anchor = '                                    m_state->currentNumberFormat = hit.element->numberFormat;';
    if (begin < 0 || end < 0 || part.split(anchor).length !== 2) throw Error('Community number edit anchor changed');
    part = part.replace(anchor, anchor + '\n                                    if (m_state->winoneEditNumber) m_state->winoneEditNumber(hit.element->id);');
    text = text.slice(0, begin) + part + text.slice(end);
    prepared.set(relative, Buffer.from(text));
}
{
    const relative = 'src/capture/CaptureToolbarLayout.cpp';
    let text = prepared.get(relative).toString('utf8');
    const begin = text.indexOf('    std::vector<ButtonSpec> specs;\n    std::vector<std::string> order;');
    const end = text.indexOf('\n    return specs;\n}', begin);
    if (begin < 0 || end < 0) throw Error('Community screenshot toolbar changed');
    text = text.slice(0, begin) + `    std::vector<ButtonSpec> specs;
    const auto preferences = tools3000::core::ConfigManager::instance().get<nlohmann::json>("/capture/winoneToolbar", nullptr);
    const std::vector<std::string> defaults{"crop","select","rectangle","ellipse","arrow","pen","cover","text","step","mosaic","blur","ocr","translate"};
    const auto selected = preferences.is_array() ? preferences.get<std::vector<std::string>>() : defaults;
    auto add = [&](ToolbarCommand command, MarkupTool tool, const wchar_t* hint, float width = 32.0f) {
        ButtonSpec value; value.command = command; value.tool = tool; value.baseWidth = width; value.tooltipHint = hint;
        specs.push_back(std::move(value));
    };
    auto captureActions = [&] {
        if (state.isLongImageMode()) {
            if (!state.winoneMerged) add(ToolbarCommand::WinOneRetake, MarkupTool::Rectangle, zh ? L"重新滚动截图" : L"Retake scrolling capture");
        } else if (state.winoneLiveCapture) {
            add(ToolbarCommand::WinOneCollect, MarkupTool::Rectangle, zh ? L"连续采集" : L"Collect fragments");
            add(ToolbarCommand::ScrollCapture, MarkupTool::Rectangle, zh ? L"滚动截图" : L"Scrolling capture");
            add(ToolbarCommand::StartRecord, MarkupTool::Rectangle, zh ? L"录制视频" : L"Record video");
            add(ToolbarCommand::WinOneRecordGif, MarkupTool::Rectangle, L"GIF");
        }
    };
    if (std::find(selected.begin(), selected.end(), "crop") == selected.end()) captureActions();
    for (const auto& name : selected) {
        if (name == "crop") add(ToolbarCommand::WinOneRegion, MarkupTool::Rectangle, zh ? L"调整选区" : L"Adjust selection");
        else if (name == "select") add(ToolbarCommand::WinOneMove, MarkupTool::Rectangle, zh ? L"移动标注" : L"Move annotation");
        else if (name == "rectangle") add(ToolbarCommand::SelectTool, MarkupTool::Rectangle, zh ? L"矩形" : L"Rectangle");
        else if (name == "ellipse") add(ToolbarCommand::SelectTool, MarkupTool::Ellipse, zh ? L"椭圆" : L"Ellipse");
        else if (name == "arrow") add(ToolbarCommand::SelectTool, MarkupTool::Arrow, zh ? L"箭头" : L"Arrow");
        else if (name == "pen") add(ToolbarCommand::SelectTool, MarkupTool::Pen, zh ? L"画笔" : L"Pen");
        else if (name == "line") add(ToolbarCommand::SelectTool, MarkupTool::Line, zh ? L"连线与端点" : L"Line and ends");
        else if (name == "highlight") add(ToolbarCommand::SelectTool, MarkupTool::Highlight, zh ? L"荧光笔" : L"Highlighter");
        else if (name == "spotlight") add(ToolbarCommand::SelectTool, MarkupTool::Spotlight, zh ? L"聚光" : L"Spotlight");
        else if (name == "watermark") add(ToolbarCommand::SelectTool, MarkupTool::Watermark, zh ? L"水印" : L"Watermark");
        else if (name == "cover") add(ToolbarCommand::WinOneCover, MarkupTool::Rectangle, zh ? L"遮盖" : L"Cover");
        else if (name == "text") add(ToolbarCommand::SelectTool, MarkupTool::Text, zh ? L"文字" : L"Text");
        else if (name == "step") add(ToolbarCommand::SelectTool, MarkupTool::Number, zh ? L"序号说明" : L"Numbered step");
        else if (name == "mosaic") add(ToolbarCommand::SelectTool, MarkupTool::Mosaic, zh ? L"马赛克" : L"Mosaic");
        else if (name == "blur") add(ToolbarCommand::SelectTool, MarkupTool::Blur, zh ? L"模糊" : L"Blur");
        else if (name == "ocr") add(ToolbarCommand::ExtractText, MarkupTool::Rectangle, zh ? L"识别文字" : L"Recognize text");
        else if (name == "translate") add(ToolbarCommand::Translate, MarkupTool::Rectangle, zh ? L"翻译" : L"Translate");
        if (name == "crop") captureActions();
    }
    add(ToolbarCommand::Undo, MarkupTool::Rectangle, zh ? L"撤销" : L"Undo");
    add(ToolbarCommand::Redo, MarkupTool::Rectangle, zh ? L"重做" : L"Redo");
    add(ToolbarCommand::PinWindow, MarkupTool::Rectangle, zh ? L"贴图" : L"Pin");
    add(ToolbarCommand::Copy, MarkupTool::Rectangle, zh ? L"复制" : L"Copy");
    add(ToolbarCommand::QuickSave, MarkupTool::Rectangle, zh ? L"保存" : L"Save");
    add(ToolbarCommand::WinOneSaveAs, MarkupTool::Rectangle, zh ? L"另存为" : L"Save as");
    add(ToolbarCommand::WinOneCustomize, MarkupTool::Rectangle, zh ? L"自定义工具栏" : L"Customize toolbar");
    add(ToolbarCommand::Cancel, MarkupTool::Rectangle, zh ? L"取消" : L"Cancel");
    add(ToolbarCommand::Confirm, MarkupTool::Rectangle, zh ? L"确认并复制" : L"Confirm and copy");
` + text.slice(end);
    prepared.set(relative, Buffer.from(text));
}
{
    const relative = 'src/capture/CaptureRendererMarkup.cpp';
    let text = prepared.get(relative).toString('utf8');
    const anchor = '    if (!m_renderTarget || !brush) return;';
    if (text.split(anchor).length !== 2) throw Error('Community toolbar icon renderer changed');
    text = '#include "toolbar_icons.h"\n' + text;
    text = text.replace(anchor, anchor + `
    if (!button.label.empty()) {
        TextFormatScope format(m_infoTextFormat.Get(), DWRITE_TEXT_ALIGNMENT_CENTER, DWRITE_PARAGRAPH_ALIGNMENT_CENTER, DWRITE_WORD_WRAPPING_NO_WRAP);
        m_renderTarget->DrawTextW(button.label.c_str(),static_cast<UINT32>(button.label.size()),m_infoTextFormat.Get(),rect,brush);
        return;
    }
    const char* winoneIcon = nullptr;
    switch (button.command) {
        case ToolbarCommand::WinOneCollect: winoneIcon = "ocr"; break;
        case ToolbarCommand::WinOneMove: winoneIcon = "select"; break;
        case ToolbarCommand::WinOneRegion: winoneIcon = "region"; break;
        case ToolbarCommand::WinOneCover: winoneIcon = "cover"; break;
        case ToolbarCommand::WinOneCustomize: winoneIcon = "overflow"; break;
        case ToolbarCommand::WinOneRecordGif: winoneIcon = "gif"; break;
        case ToolbarCommand::WinOneSaveAs: winoneIcon = "saveAs"; break;
        case ToolbarCommand::WinOneRetake: winoneIcon = "scroll"; break;
        case ToolbarCommand::Undo: winoneIcon = "undo"; break;
        case ToolbarCommand::Redo: winoneIcon = "redo"; break;
        case ToolbarCommand::PinWindow: winoneIcon = "pin"; break;
        case ToolbarCommand::Copy: winoneIcon = "copy"; break;
        case ToolbarCommand::QuickSave: winoneIcon = "save"; break;
        case ToolbarCommand::Confirm: winoneIcon = "confirm"; break;
        case ToolbarCommand::Cancel: winoneIcon = "cancel"; break;
        case ToolbarCommand::ExtractText: winoneIcon = "ocr"; break;
        case ToolbarCommand::Translate: winoneIcon = "translate"; break;
        case ToolbarCommand::ScrollCapture: winoneIcon = "scroll"; break;
        case ToolbarCommand::StartRecord: winoneIcon = "video"; break;
        case ToolbarCommand::SelectTool:
            if (button.tool == MarkupTool::Rectangle) winoneIcon = "rectangle";
            if (button.tool == MarkupTool::Ellipse) winoneIcon = "ellipse";
            if (button.tool == MarkupTool::Arrow) winoneIcon = "arrow";
            if (button.tool == MarkupTool::Pen) winoneIcon = "pen";
            if (button.tool == MarkupTool::Text) winoneIcon = "text";
            if (button.tool == MarkupTool::Number) winoneIcon = "step";
            if (button.tool == MarkupTool::Mosaic) winoneIcon = "mosaic";
            if (button.tool == MarkupTool::Blur) winoneIcon = "blur";
            break;
        default: break;
    }
    const float iconSide = std::min(button.rect.bottom - button.rect.top, button.rect.right - button.rect.left) * (18.0f / 32.0f);
    const float iconX = (rect.left + rect.right) / 2, iconY = (rect.top + rect.bottom) / 2;
    const auto winoneRect = D2D1::RectF(iconX - iconSide / 2, iconY - iconSide / 2, iconX + iconSide / 2, iconY + iconSide / 2);
    if (winoneIcon && !button.isSecondary && winone::icons::render(m_renderTarget.Get(), winoneIcon,
        FloatingGlassBar::isEffectiveDarkMode(), winoneRect, brush->GetOpacity())) return;
    CaptureIconId nativeIcon = CaptureIconId::None;
    switch (button.command) {
        case ToolbarCommand::WinOneMove: nativeIcon = CaptureIconId::ActionResetScale; break;
        case ToolbarCommand::WinOneRegion: nativeIcon = CaptureIconId::ActionResetSelection; break;
        case ToolbarCommand::WinOneCover: nativeIcon = CaptureIconId::PropFillSolid; break;
        case ToolbarCommand::WinOneCustomize: nativeIcon = CaptureIconId::PropStrokeWidth; break;
        case ToolbarCommand::WinOneRecordGif: nativeIcon = CaptureIconId::ActionRecordVideo; break;
        case ToolbarCommand::WinOneSaveAs: nativeIcon = CaptureIconId::ActionSave; break;
        default: break;
    }
    if (nativeIcon != CaptureIconId::None) {
        CaptureVectorIcons::renderIcon(m_renderTarget.Get(), m_d2dFactory.Get(), nativeIcon, rect, brush, scale);
        return;
    }`);
    prepared.set(relative, Buffer.from(text));
}
{
    const relative = 'src/capture/MarkupEngineEffects.cpp';
    let text = prepared.get(relative).toString('utf8').replace(/\r\n/g, '\n');
    text = '#include "number_label.h"\n' + text;
    // Keep circular badge flat to match WinOne's flat annotation style.
    text = text.replace(
        '                    Gdiplus::SolidBrush shadowBrush(Gdiplus::Color(95, 0, 0, 0));\n                    g.FillEllipse(&shadowBrush, cx - radius + 1.5f * scale, cy - radius + 2.5f * scale, radius * 2.0f, radius * 2.0f);\n',
        '');
    // Share the upstream badge bitmap with the live preview, including glyph
    // fitting, hollow/filled colors and multi-digit square geometry.
    text = text.replace('void renderSnipasteStyleNumberBadge(cv::Mat& canvas,', 'cv::Mat createNumberBadgeBitmap(')
        .replace('                                        cv::Point center,\n', '');
    const badgeEnd = '        const int startX = center.x - szW / 2;\n        const int startY = center.y - szH / 2;\n        blendOverlay(canvas, badgeMat, startX, startY);';
    if (text.split(badgeEnd).length !== 2) throw Error('Community number bitmap seam changed');
    text = text.replace(badgeEnd, '        return badgeMat;');
    text = text.replace('class MosaicHandler : public DefaultBoxHandler {', `void renderSnipasteStyleNumberBadge(cv::Mat& canvas, int number, cv::Point center,
        const cv::Scalar& color, bool fill, float scale, NumberBadgeShape shape, NumberFormat format, bool hideLabel) {
        const auto bitmap = createNumberBadgeBitmap(number, color, fill, scale, shape, format, hideLabel);
        blendOverlay(canvas, bitmap, center.x - bitmap.cols / 2, center.y - bitmap.rows / 2);
    }

class MosaicHandler : public DefaultBoxHandler {`);
    text = text.replace('namespace markup_detail {\nvoid renderUnifiedSpotlights', `cv::Mat winoneNumberBadgeBitmap(const MarkupElement& element) {
    return createNumberBadgeBitmap(element.numberValue, element.color.toCvScalar(), element.fill,
        winone::number_label::badgeScale(element), element.numberShape, element.numberFormat, element.hideNumberLabel);
}

namespace markup_detail {
void renderUnifiedSpotlights`);
    text = text.replace('                    Gdiplus::SolidBrush shadowBrush(Gdiplus::Color(95, 0, 0, 0));\n                    g.TranslateTransform(1.5f * scale, 2.5f * scale);\n                    g.FillPath(&shadowBrush, &squarePath);\n                    g.ResetTransform();\n', '');
    const begin = text.indexOf('class NumberHandler : public DefaultBoxHandler {');
    const end = text.indexOf('class MagnifierHandler : public DefaultBoxHandler {', begin);
    if (begin < 0 || end < 0) throw Error('Community number handler changed');
    let handler = text.slice(begin, end);
    handler = handler.replace('        return baseDpi * sizeFactor;', '        (void)baseDpi; (void)sizeFactor;\n        return winone::number_label::badgeScale(element);');
    const halfBegin = handler.indexOf('        int halfW = halfH;');
    const halfEnd = handler.indexOf('        return {halfW, halfH};', halfBegin);
    if (halfBegin < 0 || halfEnd < 0) throw Error('Community number hit bounds changed');
    handler = handler.slice(0,halfBegin) + '        const int halfW = std::max(halfH, winone::number_label::badgeHalfWidth(element));\n' + handler.slice(halfEnd);
    handler = handler.replaceAll('element.numberShape == NumberBadgeShape::RoundedSquare && halfW > halfH',
        'element.numberShape == NumberBadgeShape::RoundedSquare');
    const resize = '                element.thickness = std::clamp((clampedScale - 0.76f) / 0.08f, 1.0f, 28.0f);';
    if (handler.split(resize).length !== 2) throw Error('Number size mapping changed');
    handler = handler.replace(resize,
        '                element.thickness = std::clamp(static_cast<float>(targetSizeFactor) * 22.f, 1.f, 256.f);\n                winone::number_label::syncSizeFromThickness(element);');
    const bounds = '        return badgeBox;';
    if (handler.split(bounds).length !== 2) throw Error('Community number bounds changed');
    handler = handler.replace(bounds, '        const auto label = winone::number_label::bubbleBounds(element);\n        return label.empty() ? badgeBox : (badgeBox | label);');
    handler = handler.replace('    HitArea hitTest(const MarkupElement& element, cv::Point pt, int padding) const override {',
        '    HitArea hitTest(const MarkupElement& element, cv::Point pt, int padding) const override {\n        if (winone::number_label::bubbleBounds(element).contains(pt)) return HitArea::Body;');
    handler = handler.replace('        renderSnipasteStyleNumberBadge(canvas, element.numberValue, element.startPt, color,',
        '        winone::number_label::renderBackground(canvas, element);\n        renderSnipasteStyleNumberBadge(canvas, element.numberValue, element.startPt, color,');
    handler = handler.replace('                                       element.hideNumberLabel);',
        '                                       element.hideNumberLabel);\n        winone::number_label::render(canvas, element);');
    text = text.slice(0, begin) + handler + text.slice(end);
    prepared.set(relative, Buffer.from(text));
}
{
    const relative = 'src/capture/CaptureInput.cpp';
    let text = prepared.get(relative).toString('utf8').replace(/\r\n/g, '\n');
    const begin = text.indexOf('        case MarkupTool::Number: {');
    const end = text.indexOf('        case MarkupTool::Magnifier:', begin);
    if (begin < 0 || end < 0) throw Error('Community number creation changed');
    let block = text.slice(begin, end);
    block = block.replace('                elem->isActive = true;',
        '                elem->isActive = true;\n                elem->isEditing = true;\n                elem->fontSize = std::clamp(static_cast<float>(m_state->currentStrokeWidth), 1.f, 256.f) * currentDpiScale;\n                elem->hasLeaderArrow = false;\n                if (m_state->winoneEditNumber) m_state->winoneEditNumber(elem->id);');
    text = text.slice(0, begin) + block + text.slice(end);
    prepared.set(relative, Buffer.from(text));
}
await adapt('src/capture/MarkupEngine.cpp', [
    ['            maxByFormat[slot] = (std::max)(maxByFormat[slot], elem->numberValue);',
     '            elem->numberValue = ++maxByFormat[slot];'],
    ['    m_nextNumbers = snapshot.nextNumbers;', '    m_nextNumbers = snapshot.nextNumbers;\n    recalculateNextNumbers();'],
]);
{
    const relative = 'src/capture/CaptureRendererSizeHud.cpp';
    let text = prepared.get(relative).toString('utf8');
    const method = text.indexOf('void CaptureRenderer::drawSizeInfo(');
    const begin = text.indexOf('    std::vector<HudObstacle> obstacles;', method);
    const end = text.indexOf('    state.sizeHudRect = pillRect;', begin);
    if (method < 0 || begin < 0 || end < 0) throw Error('Community size information placement changed');
    text = text.slice(0, begin) + `    // Screenshot and recording share this bar. Anchor it to the picture,
    // not the cursor, loupe, transient menus or active annotations. Only the
    // picture geometry and its monitor's work area can change its placement.
    D2D1_RECT_F monitorRect{}, workRect{};
    resolveMonitorBoundsInCanvas((rect.left + rect.right) * .5f,
        (rect.top + rect.bottom) * .5f, surfaceSize, monitorRect, workRect);
    const float margin = 8.f * scale, gap = 16.f * scale;
    const float minX = workRect.left + margin, minY = workRect.top + margin;
    const float maxX = std::max(minX, workRect.right - margin - labelW);
    const float maxY = std::max(minY, workRect.bottom - margin - labelH);
    const float x = std::clamp(rect.right - labelW, minX, maxX);
    float y = rect.top - gap - labelH;
    if (y < minY) y = rect.bottom + gap + labelH <= workRect.bottom - margin
        ? rect.bottom + gap : rect.top + margin;
    y = std::clamp(y, minY, maxY);
    const auto pillRect = D2D1::RectF(x, y, x + labelW, y + labelH);
` + text.slice(end);
    prepared.set(relative, Buffer.from(text));
}
{
    const relative = 'src/capture/CaptureRendererMarkup.cpp';
    let text = '#include "number_label.h"\n' + prepared.get(relative).toString('utf8');
    text = text.replace('const auto& fc = state.currentShapeFillColor;',
        'const auto& fc = state.winoneCoverTool ? state.currentColor : state.currentShapeFillColor;');
    const begin = text.indexOf('        case MarkupTool::Number: {', text.indexOf('void CaptureRenderer::drawActiveMarkupPreview'));
    const end = text.indexOf('        case MarkupTool::Magnifier:', begin);
    if (begin < 0 || end < 0) throw Error('Community number preview changed');
    text = text.slice(0, begin) + `        case MarkupTool::Number: {
            // Use the export renderer's actual badge, not a second size/font
            // algorithm. Numbered notes have no drag arrow after placement.
            MarkupElement number;
            number.tool = MarkupTool::Number;
            number.color = state.currentColor; number.fill = state.currentFillMode;
            number.numberShape = state.currentNumberShape; number.numberFormat = state.currentNumberFormat;
            number.numberValue = state.markup.currentNumber(state.currentNumberFormat);
            number.fontSize = state.currentStrokeWidth * (state.dpiScale > 0 ? state.dpiScale : 1.f);
            auto pixels = winoneNumberBadgeBitmap(number);
            for (int y = 0; y < pixels.rows; ++y) for (int x = 0; x < pixels.cols; ++x) {
                auto& pixel = pixels.at<cv::Vec4b>(y,x);
                for (int channel = 0; channel < 3; ++channel)
                    pixel[channel] = static_cast<uchar>((pixel[channel] * pixel[3] + 127) / 255);
            }
            ComPtr<ID2D1Bitmap> bitmap;
            if (SUCCEEDED(m_renderTarget->CreateBitmap(D2D1::SizeU(pixels.cols,pixels.rows), pixels.data,
                static_cast<UINT32>(pixels.step), D2D1::BitmapProperties(D2D1::PixelFormat(
                    DXGI_FORMAT_B8G8R8A8_UNORM,D2D1_ALPHA_MODE_PREMULTIPLIED)), bitmap.GetAddressOf()))) {
                const float left = x1 - pixels.cols / 2, top = y1 - pixels.rows / 2;
                m_renderTarget->DrawBitmap(bitmap.Get(), D2D1::RectF(left,top,left+pixels.cols,top+pixels.rows), liveAlpha);
            }
            break;
        }

` + text.slice(end);
    prepared.set(relative, Buffer.from(text));
}
// Every existing size input path must update the physical font pixels that
// the badge and its note use. Retain the community undo and popup behavior.
for (const relative of ['src/capture/CaptureInputMouse.cpp', 'src/capture/CaptureInputKeyboard.cpp']) {
    let text = '#include "number_label.h"\n' + prepared.get(relative).toString('utf8');
    text = text.replaceAll(/(m_state->activeElement->thickness = static_cast<float>\((?:val|newW)\);)/g,
        '$1\n                            winone::number_label::syncSizeFromThickness(*m_state->activeElement);');
    prepared.set(relative, Buffer.from(text));
}
// Use the same logical size for the wheel, keyboard, resize handle and editor.
{
    const file = 'src/capture/CaptureInputKeyboard.cpp';
    let text = prepared.get(file).toString('utf8');
    for (const [start, end] of [
        ['                } else if (effectiveTool == MarkupTool::Number) {', '                } else {\n                    const int maxW'],
        ['                    } else if (m_state->activeElement && m_state->activeElement->tool == MarkupTool::Number) {\n                        const float nextScale', '                    } else {\n                        m_state->currentStrokeWidth = std::clamp'],
    ]) {
        const first = text.indexOf(start), last = text.indexOf(end, first);
        if (first < 0 || last < 0) throw Error('Number input path changed');
        text = text.slice(0, first) + text.slice(last);
    }
    prepared.set(file, Buffer.from(text));
}
await adapt('src/capture/CaptureInputKeyboard.cpp', [
    ['effectiveTool == MarkupTool::Blur) ? 32 : 28;', 'effectiveTool == MarkupTool::Blur) ? 32 : effectiveTool == MarkupTool::Number ? 256 : 28;'],
    ['std::clamp(m_state->currentStrokeWidth + decision.intDelta, 1, 60)',
     'std::clamp(m_state->currentStrokeWidth + decision.intDelta, 1, m_state->currentTool == MarkupTool::Number ? 256 : 60)'],
]);
await adapt('src/capture/CaptureRendererToolbar.cpp', [
    ['(state.sliderPopup.type == SliderPopupType::MosaicBlockSize) ? 32 : 28;',
     '(state.sliderPopup.type == SliderPopupType::MosaicBlockSize) ? 32 : state.currentTool == MarkupTool::Number ? 256 : 28;'],
]);
await adapt('src/capture/CaptureInteractionPolicy.h', [
    ['    if (elem.thickness > 0.0f) {', `    if (elem.tool == MarkupTool::Number) {
        const float dpi = elem.dpiScale > 0 ? elem.dpiScale : 1.f;
        return std::clamp(static_cast<int>(std::lround(elem.fontSize / dpi)), 1, maxW);
    }
    if (elem.thickness > 0.0f) {`],
    ['const int maxW = (elem.tool == MarkupTool::Mosaic || elem.tool == MarkupTool::Blur) ? 32 : 28;',
     'const int maxW = (elem.tool == MarkupTool::Mosaic || elem.tool == MarkupTool::Blur) ? 32 : elem.tool == MarkupTool::Number ? 256 : 28;'],
    ['    elem.thickness = static_cast<float>(newW);', `    elem.thickness = static_cast<float>(newW);
    if (elem.tool == MarkupTool::Number) {
        elem.fontSize = newW * (elem.dpiScale > 0 ? elem.dpiScale : 1.f);
        elem.textRenderSize = {};
    }`],
]);
// Legacy drafts may contain an explicitly chosen shadow. Reuse the same
// community handler at its saved offset; new annotations remain flat.
await adapt('src/capture/MarkupEngine.h', [
    ['    Wavy = 4,', '    DashDotDot = 5,\n    Wavy = 4,'],
    ['struct MarkupElement {', `struct MarkupElement {
    cv::Size winoneNumberEditorSize; // transient native editor geometry, never serialized
    int winoneNumberEditorLineHeight = 0;
    bool winoneShadow = false;
    std::string winoneLegacyText;
    std::vector<std::pair<std::string, cv::Point>> winoneLegacyLines;
    MarkupColor winoneShadowColor{0, 0, 0, 128};
    cv::Point winoneShadowOffset{0, 0};`],
]);
await adapt('src/capture/MarkupEngine.cpp', [
    ['        a.tool != b.tool ||', '        a.winoneLegacyText != b.winoneLegacyText || a.winoneLegacyLines != b.winoneLegacyLines ||\n        a.winoneShadow != b.winoneShadow || a.winoneShadowColor != b.winoneShadowColor || a.winoneShadowOffset != b.winoneShadowOffset ||\n        a.tool != b.tool ||'],
    ['                if (!m_elements[i] || !elementEquivalent(*m_elements[i], m_underlayElements[i])) {', `                // Native note controls temporarily own text drawing. That
                // transition and its measured geometry are part of the frame.
                const auto* live = m_elements[i].get();
                const auto& cached = m_underlayElements[i];
                const bool noteChanged = live && live->tool == MarkupTool::Number &&
                    (live->isEditing != cached.isEditing || live->winoneNumberEditorSize != cached.winoneNumberEditorSize ||
                     live->winoneNumberEditorLineHeight != cached.winoneNumberEditorLineHeight);
                if (!live || noteChanged || !elementEquivalent(*live, cached)) {`],
    ['                    spec.isEditing = false;', '                    if (spec.tool != MarkupTool::Number) spec.isEditing = false;'],
    ['        if (!handler || targetCanvas.empty()) return;', `        if (!handler || targetCanvas.empty()) return;
        if (element.winoneShadow) {
            auto shadow = element; shadow.winoneShadow = false;
            shadow.moveBy(element.winoneShadowOffset.x, element.winoneShadowOffset.y);
            shadow.color = element.winoneShadowColor; shadow.textOutlineColor = shadow.color;
            renderElement(targetCanvas, shadow, false);
        }`],
    ['void MarkupEngine::renderElement(cv::Mat& canvas, const MarkupElement& element, bool includeActiveHandles) const {', `void MarkupEngine::renderElement(cv::Mat& canvas, const MarkupElement& element, bool includeActiveHandles) const {
    if (element.winoneShadow) {
        auto shadow = element; shadow.winoneShadow = false;
        shadow.moveBy(element.winoneShadowOffset.x, element.winoneShadowOffset.y);
        shadow.color = element.winoneShadowColor; shadow.textOutlineColor = shadow.color;
        renderElement(canvas, shadow, false);
    }`],
]);
// Fit a second dot into each period of the native open/closed dash geometry.
{
    const file = 'src/capture/MarkupDashGeometry.h';
    let text = prepared.get(file).toString('utf8');
    const style = 'if (style == LineStyle::DashDot) {';
    if (text.split(style).length !== 3) throw Error('Dash geometry changed');
    text = text.replaceAll(style, `if (style == LineStyle::DashDot || style == LineStyle::DashDotDot) {
        const int gaps = style == LineStyle::DashDotDot ? 3 : 2;`)
        .replace('d0 + 2.0f * g0', 'd0 + gaps * g0')
        .replace('2 * k + leadGap', 'gaps * k + leadGap').replace('2 * bestK + leadGap', 'gaps * bestK + leadGap')
        .replace('bm.dashLen + 2.0f * bm.dashDotGap', 'bm.dashLen + gaps * bm.dashDotGap')
        .replace('d + 2.0f * g', 'd + gaps * g')
        .replace('cursor += g;\n                res.dots.push_back(detail::sampleAlongArc(ring, cum, cursor));',
            `for (int dot = 1; dot < gaps; ++dot) {
                    cursor += g;
                    res.dots.push_back(detail::sampleAlongArc(ring, cum, cursor));
                }`)
        .replace('res.dots.push_back(detail::sampleWrappedClosedPoint(ring, cum, s0 + d + g));',
            'for (int dot = 1; dot < gaps; ++dot) res.dots.push_back(detail::sampleWrappedClosedPoint(ring, cum, s0 + d + dot * g));');
    prepared.set(file, Buffer.from(text));
}
{
    const relative = 'src/capture/MarkupEngineEffects.cpp';
    let text = prepared.get(relative).toString('utf8');
    const begin = text.indexOf('class TextHandler : public DefaultBoxHandler {');
    const end = text.indexOf('class NumberHandler : public DefaultBoxHandler {', begin);
    const anchor = '    void render(cv::Mat& canvas, const MarkupElement& element) const override {';
    let handler = text.slice(begin,end);
    if(begin < 0 || end < 0 || handler.split(anchor).length !== 2)throw Error('Community text rendering seam changed');
    handler = handler.replace(anchor, anchor + `
        if (!element.isEditing && !element.winoneLegacyLines.empty() && element.text == element.winoneLegacyText) {
            // Preserve saved visual line breaks. Every line is still rendered
            // by this same community text handler, not a replacement engine.
            for (const auto& [content, offset] : element.winoneLegacyLines) {
                auto line = element; line.winoneLegacyLines.clear(); line.text = content;
                line.startPt += offset; line.endPt = line.startPt;
                line.textMaxWidth = 0; line.hasCustomTextWidth = false; line.customTextBoxHeight = 0;
                line.textRenderSize = {}; line.isActive = false; render(canvas, line);
            }
            return;
        }`);
    prepared.set(relative,Buffer.from(text.slice(0,begin)+handler+text.slice(end)));
}
{
    const relative = 'src/capture/RecordingIndicator.cpp';
    let text = prepared.get(relative).toString('utf8').replace(/\r\n/g, '\n');
    text = '#include "recording_bridge.h"\n' + text;
    const statsCalls = text.split('ScreenRecorder::instance().stats()').length - 1;
    const stateCalls = text.split('ScreenRecorder::instance().state()').length - 1;
    if (statsCalls !== 4 || stateCalls !== 3) throw Error('Upstream recording status seam changed');
    text = text.replaceAll('ScreenRecorder::instance().stats()', 'winone::community::recordingStats()');
    text = text.replaceAll('ScreenRecorder::instance().state()', 'winone::community::recordingState()');
    // WinOne records the selected physical pixels directly. Its existing engine
    // has no Studio/countdown stage, so those UI hints are not an active path.
    const begin = text.indexOf('static std::wstring resolveCountdownEffectTip(bool isZh) {');
    const end = text.indexOf('\nLRESULT CALLBACK RecordingIndicator::countdownWndProc', begin);
    if (begin < 0 || end < 0) throw Error('Upstream recording countdown seam changed');
    text = text.slice(0, begin) + 'static std::wstring resolveCountdownEffectTip(bool) { return {}; }\n' + text.slice(end);
    text = text.replace('        ScreenRecorder::instance().skipCountdown();', '        // WinOne starts recording directly; no countdown worker is running.');
    text = text.replaceAll(' || (ScreenRecorder::instance().activeTargetWindow() != nullptr)', '');
    if (text.includes('ScreenRecorder::instance()')) throw Error('Unmapped community recording call');
    prepared.set(relative, Buffer.from(text));
}
{
    const relative = 'src/capture/CaptureToolbarLayout.cpp';
    let text = prepared.get(relative).toString('utf8').replace(/\r\n/g, '\n');
    const begin = text.indexOf('    if (state.mode == OverlayMode::RecordRegion) {');
    const end = text.indexOf('        return specs;\n    }', begin);
    if (begin < 0 || end < 0) throw Error('Upstream recording preparation toolbar changed');
    text = text.slice(0, begin) + `    if (state.mode == OverlayMode::RecordRegion) {
        std::vector<ButtonSpec> specs;
        const bool gif = state.recordSetup.format == RecordFormat::GIF;
        auto option = [&](ToolbarCommand command, std::wstring label, float width) {
            specs.push_back({command, MarkupTool::Rectangle, {}, label, width});
        };
        option(ToolbarCommand::WinOneRecordCodec, gif ? L"GIF" : (state.recordSetup.format == RecordFormat::MP4_H265 ? L"H.265" : L"H.264"), 68);
        option(ToolbarCommand::RecordCycleFps, std::to_wstring(state.recordSetup.fps)+L" fps", 78);
        if (gif) {
            option(ToolbarCommand::WinOneGifQuality, (zh?L"质量 ":L"Quality ")+std::to_wstring(state.winoneGifQuality), zh?85:110);
            option(ToolbarCommand::WinOneGifSeconds, std::to_wstring(state.winoneGifSeconds)+(zh?L" 秒":L" sec"), 78);
        }
        option(ToolbarCommand::WinOneRecordCursor, state.winoneRecordCursor ? (zh?L"鼠标 开":L"Cursor on") : (zh?L"鼠标 关":L"Cursor off"), zh?85:108);
        option(ToolbarCommand::WinOneRecordDestination, zh?L"保存地址":L"Save to", zh?90:100);
        specs.push_back({ToolbarCommand::Cancel, MarkupTool::Rectangle, {}, L"", 32.0f});
        specs.push_back({ToolbarCommand::RecordStartConfirm, MarkupTool::Rectangle, {},
            zh ? L"开始录制" : L"Start", zh ? 100.0f : 86.0f});
        return specs;
    }` + text.slice(end + '        return specs;\n    }'.length);
    prepared.set(relative, Buffer.from(text));
}
{
    const relative='src/capture/CaptureToolbarLayout.cpp';
    let text=prepared.get(relative).toString('utf8');
    const anchor='    if (state.mode == OverlayMode::RecordRegion) {';
    text=text.replace(anchor,`    if (state.winoneScrollReady) {
        return {{ToolbarCommand::ScrollCapture, MarkupTool::Rectangle, {}, zh?L"开始滚动截图":L"Start scrolling capture", zh?152.f:214.f},
                {ToolbarCommand::Cancel, MarkupTool::Rectangle, {}, zh?L"取消":L"Cancel", 72.f}};
    }
${anchor}`);
    prepared.set(relative,Buffer.from(text));
}
await adapt('src/capture/CaptureToolbarLayout.cpp', [
    ['    float priPanelX = std::clamp(selectionRect.left, minViewportX, maxPriX);', `    // All capture/recording preparation bars share the selected picture's center.
    float priPanelX = std::clamp((selectionRect.left + selectionRect.right - priPanelW) * .5f, minViewportX, maxPriX);`],
    ['        float secPanelX = std::clamp(priPanelX, minViewportX, maxSecX);', `        // Anchor tool properties to the actual triggering button, including
        // after wrapping or dragging the main toolbar.
        float anchorCenter = (state.primaryToolbarRect.left + state.primaryToolbarRect.right) * .5f;
        for (const auto& button : state.toolbarButtons) {
            if ((button.command == ToolbarCommand::SelectTool && button.tool == state.currentTool) ||
                (button.command == ToolbarCommand::WinOneCover && state.currentTool == MarkupTool::Rectangle && state.currentFillMode)) {
                anchorCenter = (button.rect.left + button.rect.right) * .5f;
                break;
            }
        }
        float secPanelX = std::clamp(anchorCenter - secPanelW * .5f, minViewportX, maxSecX);`],
    ['        const float rawX = foundAnchor ? anchorRect.left : (baseBarRect.left + margin);',
     '        const float rawX = ((foundAnchor ? anchorRect.left + anchorRect.right : baseBarRect.left + baseBarRect.right) - popupW) * .5f;'],
    ['    const CaptureOptions* options) {', '    const CaptureOptions* options) {\n    if (!button.tooltipHint.empty() && !button.isSecondary) return button.tooltipHint;'],
    ['    float priShrink = (priContentW > maxAvailPriW && priContentW > 0.0f) ? (maxAvailPriW / priContentW) : 1.0f;\n    if (priShrink < 1.0f) {\n        priContentW *= priShrink;\n        priPanelW = priContentW + 2.0f * paddingX;\n    }', `    // Keep native hit targets and glyphs legible at high DPI. Wrap the
    // existing community button specifications instead of squeezing a row.
    const float priShrink = 1.0f;
    int primaryRows = 1;
    float rowWidth = gripW + gripGap, widestRow = rowWidth;
    for (const auto& sp : priSpecs) {
        const float next = (sp.isSeparatorBefore ? sepWidth : 0.f) + sp.baseWidth * scale + gapX;
        if (rowWidth + next - gapX > maxAvailPriW && rowWidth > 0) {
            widestRow = std::max(widestRow, rowWidth - gapX); rowWidth = 0; ++primaryRows;
        }
        rowWidth += next;
    }
    widestRow = std::max(widestRow, rowWidth - gapX);
    priPanelW = widestRow + 2.f * paddingX;
    priPanelH = primaryRows * buttonHeight + (primaryRows - 1) * gapX + 2.f * paddingY;`],
    ['        float w = sp.baseWidth * scale * priShrink;', `        float w = sp.baseWidth * scale * priShrink;
        if (curX + w > state.primaryToolbarRect.right - paddingX + .5f) {
            curX = priPanelX + paddingX;
            curY += buttonHeight + gapX;
        }`],
]);
await adapt('src/capture/CaptureRendererToolbar.cpp', [
    ['    const float rawX = foundAnchor ? anchorRect.left : (baseBarRect.left + margin);',
     '    const float rawX = ((foundAnchor ? anchorRect.left + anchorRect.right : baseBarRect.left + baseBarRect.right) - popupW) * .5f;'],
]);
await adapt('src/capture/CaptureRendererPopovers.cpp', [
    ["    float menuX = std::clamp(anchor.left, minMenuX, maxMenuX);", "    float menuX = std::clamp((anchor.left + anchor.right - menuW) * .5f, minMenuX, maxMenuX);"],
]);
await adapt('src/capture/CaptureOverlayMultiMonitor.cpp', [
    ["            WS_POPUP,\n            spec.screenRect.left, spec.screenRect.top,", "            WS_POPUP | WS_CLIPCHILDREN,\n            spec.screenRect.left, spec.screenRect.top,"],
    ["            WS_POPUP,\n            virtualBounds.left, virtualBounds.top,", "            WS_POPUP | WS_CLIPCHILDREN,\n            virtualBounds.left, virtualBounds.top,"],
]);
await adapt('src/capture/CaptureInputKeyboard.cpp', [
    ['        case WM_KEYDOWN: {', `        case WM_KEYDOWN: {
            if (m_state->dropdownMenu.type == DropdownType::WinOneToolbar &&
                (wParam == VK_UP || wParam == VK_DOWN || wParam == VK_HOME || wParam == VK_END)) {
                auto& menu = m_state->dropdownMenu;
                const int last = static_cast<int>(menu.items.size()) - 1;
                int index = menu.hoveredIndex;
                if (wParam == VK_HOME) index = 0;
                else if (wParam == VK_END) index = last;
                else index = index < 0 ? (wParam == VK_UP ? last : 0) : std::clamp(index + (wParam == VK_UP ? -1 : 1), 0, last);
                menu.hoveredIndex = index;
                if (index < last) {
                    if (index < m_state->winoneToolbarFirstRow) m_state->winoneToolbarFirstRow = index;
                    if (index >= m_state->winoneToolbarFirstRow + m_state->winoneToolbarVisibleRows)
                        m_state->winoneToolbarFirstRow = index - m_state->winoneToolbarVisibleRows + 1;
                }
                m_renderer->invalidate(); return 0;
            }
            if (wParam == VK_TAB && !m_state->winoneTranslated.empty()) {
                m_state->winoneShowTranslated = !m_state->winoneShowTranslated;
                m_renderer->markMarkupDirty(); m_renderer->invalidate(); return 0;
            }`],
]);
await adapt('src/capture/CaptureInputKeyboard.cpp', [
    ['            const ToolbarButton* hoveredColorBtn = hitTestToolbar(wheelPt);', `            if (m_state->dropdownMenu.type == DropdownType::WinOneToolbar) {
                const auto box = m_state->dropdownMenu.menuRect;
                if (wheelPt.x >= box.left && wheelPt.x <= box.right && wheelPt.y >= box.top && wheelPt.y <= box.bottom) {
                    const int maximum = std::max(0, static_cast<int>(m_state->dropdownMenu.items.size()) - 1 - m_state->winoneToolbarVisibleRows);
                    if (zDelta != 0) m_state->winoneToolbarFirstRow = std::clamp(m_state->winoneToolbarFirstRow + (zDelta > 0 ? -2 : 2), 0, maximum);
                    m_state->dropdownMenu.hoveredIndex = -1;
                    m_renderer->invalidate();
                }
                return 0;
            }
            const ToolbarButton* hoveredColorBtn = hitTestToolbar(wheelPt);`],
]);
await adapt('src/capture/CaptureRendererHud.cpp', [
    ['L"二维码: ", L"QR: "', 'L"扫码: ", L"Code: "'],
]);
await adapt('src/capture/PinWindowTranslate.cpp', [
    ['#include "capture/PinWindowInternal.h"', '#include "capture/PinWindowInternal.h"\n#include "core/config/ConfigManager.h"'],
    ['void PinWindow::toggleTranslationOverlay() {', `void PinWindow::toggleTranslationOverlay() {
    if (!tools3000::core::ConfigManager::instance().get<bool>("/capture/pinTranslation", false)) {
        clearTranslationState();
        showTransientHudBadge(tools3000::core::trWCstr(L"请先开启截图与贴图原位翻译", L"Enable in-place screenshot translation first"), 3000);
        return;
    }`],
    ['void PinWindow::translateInPlace(bool selectedOnly, bool forceRetranslate) {', `void PinWindow::translateInPlace(bool selectedOnly, bool forceRetranslate) {
    if (!tools3000::core::ConfigManager::instance().get<bool>("/capture/pinTranslation", false)) {
        clearTranslationState();
        return;
    }`],
]);

await adapt('src/capture/PinWindow.h', [
    ['    static void refreshAllVisualsAndGroupBar();', `    static void refreshAllVisualsAndGroupBar();
    std::vector<cv::Mat> winoneFrames;
    std::vector<int> winoneDurations;
    size_t winoneFrame = 0;
    bool winonePlaying = false;
    void winonePlay(bool playing) {
        winonePlaying = playing && !winoneFrames.empty();
        if (!winonePlaying) KillTimer(m_hwnd, 91);
        else SetTimer(m_hwnd, 91, std::clamp(winoneDurations.at(winoneFrame), 16, 60000), nullptr);
    }
    void winoneNextFrame() {
        if (!winonePlaying || !IsWindowVisible(m_hwnd)) return;
        if (!m_markupElements.empty() || m_editingTextReplaceIdx >= 0 || isTranslationInFlight() || hasTranslationResult() || m_grayscale || m_inverted) {
            winonePlay(false);
            return;
        }
        winoneFrame = (winoneFrame + 1) % winoneFrames.size();
        {
            std::lock_guard<std::mutex> guard(m_imageVaultMutex);
            m_sourceVault.clear(); m_cleanBaseVault.clear();
            m_sourceImage = winoneFrames.at(winoneFrame).clone();
            m_cleanBaseImage = m_sourceImage;
        }
        createRenderResources(m_sourceImage);
        render();
        winonePlay(true);
    }
    bool winoneSolo = false;
    bool winoneHiddenBySolo = false;
    void winoneToggleSolo() {
        const bool enter = !winoneSolo;
        for (const auto& other : s_instances) {
            if (!other) continue;
            other->winoneSolo = false;
            if (other->winoneHiddenBySolo && other->m_hwnd && !s_allHidden)
                ShowWindow(other->m_hwnd, SW_SHOWNOACTIVATE);
            other->winoneHiddenBySolo = false;
        }
        winoneSolo = enter;
        if (!enter) return;
        for (const auto& other : s_instances) {
            if (!other || other.get() == this || !IsWindowVisible(other->m_hwnd)) continue;
            other->winoneHiddenBySolo = true;
            ShowWindow(other->m_hwnd, SW_HIDE);
        }
    }
    static void winoneResetTranslations() {
        for (const auto& pin : s_instances) if (pin) { pin->clearTranslationState(); pin->createRenderResources(pin->activeDisplayImage()); pin->render(); }
    }`],
]);
await adapt('src/capture/PinContextMenuModel.h', [
    ['    ToggleFold,', '    WinOneSolo, WinOneAnimation, WinOnePlay,\n    ToggleFold,'],
    ['    bool isFolded = false;', '    bool winoneSolo = false, winoneAnimated = false, winonePlaying = false;\n    bool isFolded = false;'],
]);
await adapt('src/capture/PinContextMenuModel.cpp', [
    ['        data.items.push_back(std::move(foldItem));', `        data.items.push_back(std::move(foldItem));
        PinMenuItem focus;
        focus.isChecked = snap.winoneSolo;
        focus.label = tools3000::core::trWCstrFor(zh, L"只显示此贴图", L"Show only this pin");
        focus.command = {PinMenuAction::WinOneSolo, 0};
        data.items.push_back(std::move(focus));
        PinMenuItem animation;
        animation.label = tools3000::core::trWCstrFor(zh, L"打开动图贴图", L"Open animated pin");
        animation.command = {PinMenuAction::WinOneAnimation, 0};
        data.items.push_back(std::move(animation));
        if (snap.winoneAnimated) {
            PinMenuItem play;
            play.label = snap.winonePlaying ? tools3000::core::trWCstrFor(zh, L"暂停动图", L"Pause animation") : tools3000::core::trWCstrFor(zh, L"播放动图", L"Play animation");
            play.command = {PinMenuAction::WinOnePlay, 0};
            data.items.push_back(std::move(play));
        }`],
]);
await adapt('src/capture/PinWindowContextMenuActions.cpp', [
    ['#include "capture/PinWindowInternal.h"', '#include "capture/PinWindowInternal.h"\n#include "community_hooks.h"'],
    ['    snap.isFolded = self->isFolded();', '    snap.winoneSolo = self->winoneSolo; snap.winoneAnimated = !self->winoneFrames.empty(); snap.winonePlaying = self->winonePlaying;\n    snap.isFolded = self->isFolded();'],
    ['        case PinMenuAction::ToggleFold:', `        case PinMenuAction::WinOneSolo: self->winoneToggleSolo(); break;
        case PinMenuAction::WinOneAnimation: winone::community::endpoint<void(*)(HWND,const char*)>("WinOneNativeAnimatedPin")(self->hwnd(),nullptr); break;
        case PinMenuAction::WinOnePlay: self->winonePlay(!self->winonePlaying); break;
        case PinMenuAction::ToggleFold:`],
]);
await adapt('src/capture/PinWindowInput.cpp', [
    ['        case WM_TIMER: {', `        case WM_TIMER: {
            if (self && wParam == 91) { try { self->winoneNextFrame(); } catch (...) { self->winonePlay(false); } return 0; }`],
    ['                if (self->m_hwnd == hwnd) {', '                if (self->winoneSolo) self->winoneToggleSolo();\n                if (self->m_hwnd == hwnd) {'],
]);
{
    const relative='src/capture/PinWindow.cpp';
    let text=prepared.get(relative).toString('utf8');
    const begin=text.indexOf('bool savePinnedImage(HWND owner,');
    const end=text.indexOf('\n}\n',begin);
    if(begin<0||end<0)throw Error('Community pin save boundary changed');
    text='#include "community_hooks.h"\n'+text.slice(0,begin)+`bool savePinnedImage(HWND owner,
                     const cv::Mat& image,
                     std::string_view noteUtf8,
                     const cv::Mat* cleanBaseImage,
                     const std::vector<MarkupElement>* markupElements) {
    return winone::community::endpoint<bool(*)(HWND,const void*)>("WinOneNativeSavePin")(owner,&image);
}`+text.slice(end+2);
    prepared.set(relative,Buffer.from(text));
}
await adapt('src/capture/RecordingIndicator.h', [
    ['    HWND m_hwnd = nullptr;', '    bool m_winonePinned = true;\n    HWND m_hwnd = nullptr;'],
    ['    void onSnapshot(IndicatorAction action) { m_onSnapshot = std::move(action); }', `    void onSnapshot(IndicatorAction action) { m_onSnapshot = std::move(action); }
    HWND winoneWindow() const { return m_hwnd; }
    bool winonePinned() const { return m_winonePinned; }
    POINT winoneControlCenter(int index) const {
        const RECT r = index == 0 ? m_snapshotBtn : index == 1 ? m_pauseBtn : m_stopBtn;
        // Button rectangles use panel coordinates. The probe clicks in client pixels.
        return {static_cast<LONG>(((r.left+r.right)*.5f+kShadowPadXLogical)*m_dpiScale),
                static_cast<LONG>(((r.top+r.bottom)*.5f+kShadowPadTopLogical)*m_dpiScale)};
    }
    void toggleWinOnePinned() {
        m_winonePinned = !m_winonePinned;
        const auto style = GetWindowLongPtrW(m_hwnd, GWL_EXSTYLE);
        SetWindowLongPtrW(m_hwnd, GWL_EXSTYLE, m_winonePinned ? style | WS_EX_NOACTIVATE : style & ~WS_EX_NOACTIVATE);
        SetWindowPos(m_hwnd, m_winonePinned ? HWND_TOPMOST : HWND_NOTOPMOST, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE);
        if (!m_winonePinned) SetForegroundWindow(m_hwnd);
        InvalidateRect(m_hwnd, nullptr, FALSE);
    }`],
]);
await adapt('src/capture/RecordingIndicator.cpp', [
    ['#include "recording_bridge.h"', '#include "recording_bridge.h"\n#include "toolbar_icons.h"'],
    ['L"抓拍高清截图", L"Take Snapshot"', 'L"固定录制控制栏", L"Pin recording controls"'],
    ['m_pressedButton == IndicatorButton::Snapshot, false, false, 1.0f, isDark);', 'm_winonePinned, false, false, 1.0f, isDark);'],
    ['            CaptureVectorIcons::renderIcon(m_renderTarget.Get(), m_d2dFactory.Get(), CaptureIconId::ActionSnapshot, snapIconRc, pickIconBrush(m_hoverSnapshot), 1.0f);', `            D2D1_MATRIX_3X2_F transform{}; m_renderTarget->GetTransform(&transform);
            if (m_winonePinned) m_renderTarget->SetTransform(D2D1::Matrix3x2F::Rotation(45,
                D2D1::Point2F((snapIconRc.left + snapIconRc.right) / 2, (snapIconRc.top + snapIconRc.bottom) / 2)) * transform);
            winone::icons::render(m_renderTarget.Get(), "pin", isDark, snapIconRc);
            m_renderTarget->SetTransform(transform);`],
]);
await adapt('src/capture/RecordingIndicator.cpp', [
    // The indicator now renders to a DC, including in the private probe.
    ['    const HRESULT hrEnd = m_renderTarget->EndDraw();', `    if(auto readback=reinterpret_cast<void(*)(void*)>(GetProcAddress(GetModuleHandleW(nullptr),"WinOneNativeRenderedFrame")))readback(m_renderTarget.Get());
    const HRESULT hrEnd = m_renderTarget->EndDraw();`],
    ['out.pauseBtn = {out.snapshotBtn.right + 5, btnY, out.snapshotBtn.right + 5 + BTN_SIZE, btnY + BTN_SIZE};',
     'out.pauseBtn = {out.snapshotBtn.right + 5, btnY, out.snapshotBtn.right + 5 + 76, btnY + BTN_SIZE};'],
    ['out.stopBtn = {out.pauseBtn.right + 5, btnY, out.pauseBtn.right + 5 + BTN_SIZE, btnY + BTN_SIZE};',
     'out.stopBtn = {out.pauseBtn.right + 5, btnY, out.pauseBtn.right + 5 + 76, btnY + BTN_SIZE};'],
    ['            CaptureVectorIcons::renderIcon(m_renderTarget.Get(), m_d2dFactory.Get(),\n                m_paused ? CaptureIconId::ActionRecordStart : CaptureIconId::ActionRecordPause,\n                pIconRc, pickIconBrush(m_hoverPause, m_paused), 1.0f);',
     '            const auto label=m_paused?(isZh?L"继续":L"Resume"):(isZh?L"暂停":L"Pause");\n            m_renderTarget->DrawTextW(label,static_cast<UINT32>(wcslen(label)),m_textFormat.Get(),pIconRc,m_textBrush.Get());'],
    ['        CaptureVectorIcons::renderIcon(m_renderTarget.Get(), m_d2dFactory.Get(),\n            CaptureIconId::ActionRecordStop, sIconRc,\n            stopIconBrush ? stopIconBrush.Get() : m_textBrush.Get(), 1.0f);',
     '        const auto stopLabel=isZh?L"结束":L"Finish";\n        m_renderTarget->DrawTextW(stopLabel,static_cast<UINT32>(wcslen(stopLabel)),m_textFormat.Get(),sIconRc,stopIconBrush ? stopIconBrush.Get() : m_textBrush.Get());'],
]);
{
    const relative = 'src/capture/RecordingIndicator.cpp';
    let text = prepared.get(relative).toString('utf8');
    const anchor = "        [&]() -> LRESULT {\n            auto* self = reinterpret_cast<RecordingIndicator*>(GetWindowLongPtrW(hwnd, GWLP_USERDATA));";
    if (text.split(anchor).length !== 2) throw Error('Community recording window procedure changed');
    text = text.replace(anchor, anchor + `
    if (self && msg == WM_ACTIVATE && LOWORD(wParam) == WA_INACTIVE && !self->m_winonePinned && !self->m_saving && !self->m_completed) {
        winone::community::endpoint<void(*)(int)>("WinOneNativeRecordingAction")(2);
        return 0;
    }
    if (self && msg == WM_CLOSE) {
        if (self->m_completed) self->hide();
        else winone::community::endpoint<void(*)(int)>("WinOneNativeRecordingAction")(2);
        return 0;
    }
    if (self && msg == WM_RBUTTONUP && !self->m_saving) {
        const bool zh = isChineseLanguagePreferred();
        HMENU menu = CreatePopupMenu();
        AppendMenuW(menu, MF_STRING | (self->m_winonePinned ? MF_CHECKED : 0), 1, zh ? L"置顶控制栏" : L"Keep controls on top");
        if (self->m_completed && self->m_completedFilePath.ends_with(".gif"))
            AppendMenuW(menu, MF_STRING, 15, zh ? L"贴出录制的 GIF" : L"Pin recorded GIF");
        if (!self->m_completed) {
            const auto flags = winone::community::endpoint<unsigned(*)()>("WinOneNativeRecordingFlags")();
            auto option = [&](int command, const wchar_t* label) {
                AppendMenuW(menu, MF_STRING | ((flags & (1u << command)) ? MF_CHECKED : 0), command, label);
            };
            AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
            option(4, zh ? L"鼠标穿透" : L"Click through");
            option(5, zh ? L"箭头" : L"Arrow");
            option(6, zh ? L"矩形" : L"Rectangle");
            option(7, zh ? L"文字" : L"Text");
            option(8, zh ? L"撤销标注" : L"Undo annotation");
            option(9, zh ? L"清空标注" : L"Clear annotations");
            AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
            option(10, zh ? L"鼠标高亮" : L"Highlight pointer");
            option(11, zh ? L"点击涟漪" : L"Click ripple");
            option(12, zh ? L"鼠标轨迹" : L"Pointer trail");
            option(13, zh ? L"局部放大" : L"Magnifier");
            option(14, zh ? L"显示导航键和连击次数" : L"Show navigation keys and repeats");
            AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
            AppendMenuW(menu, MF_STRING, 2, zh ? L"停止并保存" : L"Stop and save");
            AppendMenuW(menu, MF_STRING, 3, zh ? L"取消录制" : L"Discard recording");
        }
        POINT cursor{}; GetCursorPos(&cursor);
        const auto selected = TrackPopupMenu(menu, TPM_RETURNCMD | TPM_RIGHTBUTTON, cursor.x, cursor.y, 0, hwnd, nullptr);
        DestroyMenu(menu);
        if (selected == 1) {
            self->toggleWinOnePinned();
        } else if (selected == 2 || selected == 3) winone::community::endpoint<void(*)(int)>("WinOneNativeRecordingAction")(selected == 3 ? 1 : 2);
        else if (selected == 15) winone::community::endpoint<void(*)(HWND,const char*)>("WinOneNativeAnimatedPin")(hwnd,self->m_completedFilePath.c_str());
        else if (selected >= 4) winone::community::endpoint<void(*)(int)>("WinOneNativeRecordingAction")(selected);
        return 0;
    }`);
    prepared.set(relative, Buffer.from(text));
}
await adapt('src/capture/FloatingGlassBar.cpp', [
    // HUD foreground and background must stay one pair. The shared palette is
    // also used by MyGo and the native common-control tooltip.
    ['    return resolveThemePalette(true);', `    auto palette = resolveThemePalette(true);
    palette.panelBg = winone::hint::background();
    palette.primaryText = palette.textPrimary = winone::hint::foreground();
    palette.panelBorder = winone::hint::border();
    return palette;`],
    ['#include "capture/FloatingGlassBar.h"', '#include "capture/FloatingGlassBar.h"\n#include "hint_style.h"'],
    ['\n    p.accentSubtle = p.accentSoftBg;', `
    // Use the existing WinOne neutral palette; the community layout and
    // rendering primitives stay intact.
    p.panelBg = D2D1::ColorF(isDark ? 0x1f1f1f : 0xffffff, 1);
    p.panelHoverBg = D2D1::ColorF(isDark ? 0x2e2e2e : 0xe8e8eb, 1);
    p.panelBorder = D2D1::ColorF(isDark ? 0x4a4a4a : 0xc6c6cb, 1);
    p.panelHoverBorder = p.panelBorder;
    p.primaryText = D2D1::ColorF(isDark ? 0xececec : 0x181818, 1);
    p.secondaryText = p.mutedText = D2D1::ColorF(isDark ? 0xa0a0a0 : 0x666666, 1);
    p.hoverBg = p.panelHoverBg;
    p.pressBg = D2D1::ColorF(isDark ? 0x383838 : 0xdcdce0, 1);
    p.accent = p.accentText = D2D1::ColorF(isDark ? 0xececec : 0x181818, 1);
    p.accentSoftBg = p.accentHoverBg = D2D1::ColorF(isDark ? 0x303030 : 0xe4e4e7, 1);
    p.accentBorder = p.panelBorder;
    p.chipBg = D2D1::ColorF(isDark ? 0x242424 : 0xececee, 1);
    p.chipHoverBg = p.hoverBg; p.chipText = p.primaryText; p.chipBorder = p.panelBorder;
    p.accentSubtle = p.accentSoftBg;`],
    ['        renderShadow(ambientSteps, sizeof(ambientSteps) / sizeof(ambientSteps[0]));\n                renderShadow(keySteps, sizeof(keySteps) / sizeof(keySteps[0]));',
     '        renderShadow(keySteps, 1);'],
]);
// A minimap viewport is an overlay on the image, not a selected button face.
// The upstream control bar now uses mode controls instead of keycaps.
{
    const actions=JSON.parse(await fs.readFile(path.join(root,'internal/captureprefs/shortcuts.json'),'utf8'));
    const rows=actions.map(a=>`{"${a.id}","${a.key}",ToolbarCommand::${a.command},MarkupTool::${a.tool||'Rectangle'}}`).join(',\n');
    prepared.set('winone/canvas_shortcuts.h',Buffer.from(`#pragma once
#include "capture/CaptureState.h"
#include "core/config/ConfigManager.h"
#include <array>
namespace winone::capture {
using namespace tools3000::capture;
struct CanvasBinding {const char* id;const char* key;ToolbarCommand command;MarkupTool tool;};
inline constexpr std::array<CanvasBinding,${actions.length}> bindings{{${rows}}};
inline std::string chord(WPARAM key,bool ctrl,bool shift,bool alt) {
    std::string name;
    if((key>='A'&&key<='Z')||(key>='0'&&key<='9'))name=static_cast<char>(key);
    else if(key>=VK_F1&&key<=VK_F24)name="F"+std::to_string(key-VK_F1+1);
    else if(key>=VK_NUMPAD0&&key<=VK_NUMPAD9)name="Num"+std::to_string(key-VK_NUMPAD0);
    else return {};
    return std::string(ctrl?"Ctrl+":"")+(alt?"Alt+":"")+(shift?"Shift+":"")+name;
}
inline std::pair<bool,ToolbarButton> canvasKey(const CaptureState& state,WPARAM key,bool ctrl,bool shift,bool alt) {
    ToolbarButton result;
    result.command=ToolbarCommand::WinOneNoop;
    if(state.mode!=OverlayMode::Screenshot ||
       (state.activeElement&&state.activeElement->isEditing) || state.dropdownMenu.type!=DropdownType::None) return {false,result};
    const auto pressed=chord(key,ctrl,shift,alt);
    const auto values=tools3000::core::ConfigManager::instance().get<nlohmann::json>("/capture/winoneShortcuts",nlohmann::json::object());
    bool managed=false;
    for(const auto& binding:bindings) {
        if(state.state.load()!=OverlayState::Selected && state.state.load()!=OverlayState::Marking &&
           binding.command!=ToolbarCommand::WinOneHistory && binding.command!=ToolbarCommand::WinOnePrevious &&
           binding.command!=ToolbarCommand::WinOneRepeat && binding.command!=ToolbarCommand::WinOneCursor) continue;
        if(pressed==binding.key)managed=true;
        const std::string configured=values.is_object()?values.value(binding.id,std::string(binding.key)):binding.key;
        if(!configured.empty() && pressed==configured){result.command=binding.command;result.tool=binding.tool;return {true,result};}
    }
    return {managed,result};
}
}
`));
}
await adapt('src/capture/CaptureState.h', [['    WinOneRecordCodec,','    WinOneNoop, WinOneScan, WinOnePrevious, WinOneNext, WinOneHistory, WinOneRepeat, WinOneCursor, WinOneRecordCodec,']]);
await adapt('src/capture/CaptureInputKeyboard.cpp', [
    ['#include "capture/CaptureInputInternal.h"', '#include "capture/CaptureInputInternal.h"\n#include "canvas_shortcuts.h"'],
    ['            auto decision = CaptureShortcutPolicy::resolveKeyDown(', `            const auto custom = winone::capture::canvasKey(*m_state,wParam,ctrl,shift,alt);
            if (!keyCtx.editingText && custom.first) {
                if(!isAutoRepeat && custom.second.command!=ToolbarCommand::WinOneNoop)executeToolbarCommand(custom.second);
                return 0;
            }
            auto decision = CaptureShortcutPolicy::resolveKeyDown(`],
]);
await adapt('src/capture/CaptureInput.h', [
    ['    void endDetectionSession();', `    void endDetectionSession();
    POINT winoneSnapPoint(POINT point) {
        if(!m_state || m_state->isLongImageMode() || (GetKeyState(VK_MENU)&0x8000) ||
            m_state->aspectRatio != AspectRatioPreset::Free) return point;
        const POINT screen{point.x+GetSystemMetrics(SM_XVIRTUALSCREEN),point.y+GetSystemMetrics(SM_YVIRTUALSCREEN)};
        auto candidates=m_elementDetector.querySync(screen);
        std::vector<RECT> edges; for(const auto& candidate:candidates)edges.push_back(candidate.rect);
        for(const auto& rect:m_state->detectedWindowHierarchy)edges.push_back(rect);
        return winone::capture::snapPoint(point,edges,static_cast<int>(8*std::max(1.f,m_state->dpiScale)));
    }`],
    ['#include "capture/CaptureState.h"', '#include "capture/CaptureState.h"\n#include "selection_snap.h"'],
]);
await adapt('src/capture/CaptureInputMouse.cpp', [
    ["                applySelectionDragCursorUpdate(*m_state, m_state->currentCursor, isLiveSpaceDown(), canvasMaxW, canvasMaxH, false);", "                applySelectionDragCursorUpdate(*m_state, winoneSnapPoint(m_state->currentCursor), isLiveSpaceDown(), canvasMaxW, canvasMaxH, false);"],
    ["            applySelectionDragCursorUpdate(*m_state, releasePt, spaceDownOnRelease, canvasMaxW, canvasMaxH, true);", "            applySelectionDragCursorUpdate(*m_state, winoneSnapPoint(releasePt), spaceDownOnRelease, canvasMaxW, canvasMaxH, true);"],
    ['                    int dx = m_state->currentCursor.x - m_state->selAdjustLast.x;\n                    int dy = m_state->currentCursor.y - m_state->selAdjustLast.y;\n                    adjustSelection(m_state->selAdjustHandle, dx, dy);', `                    const auto snapped = winoneSnapPoint(m_state->currentCursor);
                    int dx = snapped.x - m_state->selAdjustLast.x;
                    int dy = snapped.y - m_state->selAdjustLast.y;
                    adjustSelection(m_state->selAdjustHandle, dx, dy);
                    m_state->selAdjustLast = snapped;
                    m_renderer->invalidate(); return 0;`],
]);
await adapt('src/capture/CaptureRendererHud.cpp', [
    ['    m_renderTarget->CreateSolidColorBrush(pal.accentSoftBg, viewFillBr.GetAddressOf());',
     '    auto viewportTint = pal.accent; viewportTint.a = 0.18f;\n    m_renderTarget->CreateSolidColorBrush(viewportTint, viewFillBr.GetAddressOf());'],
    ['L"头部 Home"', 'L"头部"'],
    ['L"尾部 End"', 'L"尾部"'],
]);
{
    const relative='src/capture/CaptureRendererHud.cpp';
    let text=prepared.get(relative).toString('utf8');
    const begin=text.indexOf('void CaptureRenderer::drawLongCanvasMinimap(');
    const end=text.indexOf('void CaptureRenderer::renderLongImageStudio(',begin);
    let body=text.slice(begin,end);
    body=body.replace('m_renderTarget->CreateSolidColorBrush(pal.panelBg, panelBg.GetAddressOf());',
        'auto translucentPanel=pal.panelBg;translucentPanel.a=0.16f;\n    m_renderTarget->CreateSolidColorBrush(translucentPanel, panelBg.GetAddressOf());');
    text=text.slice(0,begin)+body+text.slice(end);prepared.set(relative,Buffer.from(text));
}
await adapt('src/capture/CaptureInputCommands.cpp', [
    ['                transitionToRecordMode(*m_state);', '                if (m_state->winonePrepareRecording && !m_state->winonePrepareRecording(false)) return;\n                transitionToRecordMode(*m_state);'],
]);
{
    const relative='src/capture/CaptureDropdownMenu.cpp';
    let text=prepared.get(relative).toString('utf8');
    const begin=text.indexOf('void openDropdownMenu(CaptureState& state,');
    const commit=text.indexOf('void commitDropdownSelection(CaptureState& state,');
    const anchor='        case DropdownType::BeautyShellBg: {';
    let open=text.slice(begin,commit);
    open=open.replace(anchor,`        case DropdownType::WinOneToolbar: {
            state.winoneToolbarFirstRow = 0;
            const std::array<const char*,17> ids{"crop","select","rectangle","ellipse","arrow","pen","cover","text","step","mosaic","blur","ocr","translate","line","highlight","spotlight","watermark"};
            const std::array<const wchar_t*,17> zh{L"调整选区",L"移动标注",L"矩形",L"椭圆",L"箭头",L"画笔",L"遮盖",L"文字",L"序号说明",L"马赛克",L"模糊",L"识别文字",L"翻译",L"连线与端点",L"荧光笔",L"聚光",L"水印"};
            const std::array<const wchar_t*,17> en{L"Adjust selection",L"Move annotation",L"Rectangle",L"Ellipse",L"Arrow",L"Pen",L"Cover",L"Text",L"Numbered step",L"Mosaic",L"Blur",L"Recognize text",L"Translate",L"Line and ends",L"Highlighter",L"Spotlight",L"Watermark"};
            const auto selected=tools3000::core::ConfigManager::instance().get<nlohmann::json>("/capture/winoneToolbar",nullptr);
            for(size_t i=0;i<ids.size();++i) state.dropdownMenu.items.push_back({static_cast<int>(i),isZh?zh[i]:en[i],L"",
                selected.is_null() ? i < 13 : std::find(selected.begin(),selected.end(),ids[i])!=selected.end()});
            state.dropdownMenu.items.push_back({99,isZh?L"恢复默认":L"Reset to defaults"});
            break;
        }
        case DropdownType::WinOneCodec:
            state.dropdownMenu.items={{0,L"H.264",L"",state.recordSetup.format==RecordFormat::MP4_H264},{1,L"H.265",L"",state.recordSetup.format==RecordFormat::MP4_H265}};break;
        case DropdownType::WinOneQuality:
            for(int quality:{50,65,75,85,95,100})state.dropdownMenu.items.push_back({quality,std::to_wstring(quality),L"",state.winoneGifQuality==quality});break;
        case DropdownType::WinOneSeconds:
            for(int seconds:{1,3,15,30,60,120,300,600})state.dropdownMenu.items.push_back({seconds,std::to_wstring(seconds)+(isZh?L" 秒":L" sec"),L"",state.winoneGifSeconds==seconds});break;
${anchor}`);
    let rest=text.slice(commit);
    rest=rest.replace(anchor,`        case DropdownType::WinOneToolbar:
            if(state.winoneCustomize)state.winoneCustomize(id);break;
        case DropdownType::WinOneCodec:
            state.recordSetup.format=id==1?RecordFormat::MP4_H265:RecordFormat::MP4_H264;break;
        case DropdownType::WinOneQuality: state.winoneGifQuality=id;break;
        case DropdownType::WinOneSeconds: state.winoneGifSeconds=id;break;
${anchor}`);
    text=text.slice(0,begin)+open+rest;
    // GIF's frame-rate ceiling is visible in the options, never silently clamped.
    text=text.replace('        case DropdownType::RecordQuality: {',`        case DropdownType::RecordQuality: {`);
    const fpsBegin=text.indexOf('        case DropdownType::RecordFps: {');
    const fpsEnd=text.indexOf('        case DropdownType::RecordQuality: {',fpsBegin);
    let fps=text.slice(fpsBegin,fpsEnd);
    fps=fps.replace('            break;', '            if(state.recordSetup.format==RecordFormat::GIF)state.dropdownMenu.items.pop_back();\n            break;');
    text=text.slice(0,fpsBegin)+fps+text.slice(fpsEnd);
    prepared.set(relative,Buffer.from(text));
}
await adapt('src/capture/CaptureRendererPopovers.cpp', [
    ['#include "capture/CaptureRendererInternal.h"', '#include "capture/CaptureRendererInternal.h"\n#include "toolbar_customize.h"'],
    ['    // 几何规格与自适应留白 (MECE 双列对齐，杜绝重叠与横向跑动)', `    if (state.dropdownMenu.type == DropdownType::WinOneToolbar) {
        float toolbarLabelWidth = 0;
        for (const auto& item : state.dropdownMenu.items)
            toolbarLabelWidth = std::max(toolbarLabelWidth, measureText(item.label, m_winoneToolbarTextFormat.Get()).width);
        winone::capture::drawToolbarCustomization(state, m_renderTarget.Get(), m_winoneToolbarTextFormat.Get(), toolbarLabelWidth);
        return;
    }
    // 几何规格与自适应留白 (MECE 双列对齐，杜绝重叠与横向跑动)`],
]);
await adapt('src/capture/CaptureRendererToolbar.cpp', [
    ['        float labelW = 0.0f;\n        float textH = 14.0f * scale;\n        if (m_dwriteFactory && m_infoTextFormat) {\n            ComPtr<IDWriteTextLayout> layout;\n            if (SUCCEEDED(m_dwriteFactory->CreateTextLayout(\n                labelPart.c_str(), static_cast<UINT32>(labelPart.size()),\n                m_infoTextFormat.Get(), 800.0f * scale, 100.0f * scale, layout.GetAddressOf())) && layout) {',
     `            kbdPart.clear(); // Canvas shortcuts live in WinOne settings, not hover hints.
            ComPtr<IDWriteTextFormat> tipFmtOwner;
            if (m_dwriteFactory) {
                const wchar_t* uiFontFamily = winone::hint::fontFamily;
                if (SUCCEEDED(m_dwriteFactory->CreateTextFormat(
                        uiFontFamily, nullptr, static_cast<DWRITE_FONT_WEIGHT>(winone::hint::fontWeight), DWRITE_FONT_STYLE_NORMAL,
                        DWRITE_FONT_STRETCH_NORMAL, winone::hint::fontSize * scale, L"zh-CN",
                        tipFmtOwner.GetAddressOf())) && tipFmtOwner) {
                    tipFmtOwner->SetTextAlignment(DWRITE_TEXT_ALIGNMENT_LEADING);
                    tipFmtOwner->SetParagraphAlignment(DWRITE_PARAGRAPH_ALIGNMENT_CENTER);
                    tipFmtOwner->SetWordWrapping(DWRITE_WORD_WRAPPING_WRAP);
                }
            }
            IDWriteTextFormat* tipFmt = tipFmtOwner ? tipFmtOwner.Get() : m_infoTextFormat.Get();
            float labelW = 0.0f;
            float textH = winone::hint::fontSize * winone::hint::lineHeight * scale;
            if (m_dwriteFactory && tipFmt) {
                ComPtr<IDWriteTextLayout> layout;
                if (SUCCEEDED(m_dwriteFactory->CreateTextLayout(
                    labelPart.c_str(), static_cast<UINT32>(labelPart.size()),
                    tipFmt, (std::max)(1.f, winone::hint::maxWidth - 2.f * winone::hint::paddingX) * scale,
                    10000.0f * scale, layout.GetAddressOf())) && layout) {`],
    ['        const float padX = 10.0f * scale;\n        const float kbdGap = kbdPart.empty() ? 0.0f : 8.0f * scale;\n        float tw = padX * 2.0f + labelW + kbdGap + kbdW;\n        float th = 26.0f * scale;',
     `            const float padX = winone::hint::paddingX * scale;
            const float kbdGap = kbdPart.empty() ? 0.0f : 8.0f * scale;
            float tw = padX * 2.0f + labelW + kbdGap + kbdW;
            float th = (std::max)(textH, std::ceil(winone::hint::fontSize * winone::hint::lineHeight * scale)) + 2.0f * winone::hint::paddingY * scale;`],
    ["const auto tipPal = FloatingGlassBar::resolveThemePalette();", "const auto tipPal = FloatingGlassBar::resolveHudPalette();"],
    ['        FloatingGlassBar::drawGlassPanel(m_renderTarget.Get(), tipRect, 8.5f * scale, tipDark, scale);',
     '            winone::hint::draw(m_renderTarget.Get(), tipRect, scale);'],
    ['        if (m_infoTextFormat && textBrush) {\n            TextFormatScope scopeLabel(m_infoTextFormat.Get(), DWRITE_TEXT_ALIGNMENT_LEADING, DWRITE_PARAGRAPH_ALIGNMENT_CENTER, DWRITE_WORD_WRAPPING_NO_WRAP);\n            m_renderTarget->DrawText(labelPart.c_str(), static_cast<UINT32>(labelPart.size()),\n                m_infoTextFormat.Get(),',
     `            if (tipFmt && textBrush) {
                TextFormatScope scopeLabel(tipFmt, DWRITE_TEXT_ALIGNMENT_LEADING, DWRITE_PARAGRAPH_ALIGNMENT_CENTER, DWRITE_WORD_WRAPPING_WRAP);
                m_renderTarget->DrawText(labelPart.c_str(), static_cast<UINT32>(labelPart.size()),
                    tipFmt,`],
    ['#include "capture/CaptureRendererInternal.h"', '#include "capture/CaptureRendererInternal.h"\n#include "hint_style.h"'],
]);
await adapt('src/capture/PinFloatingBarWindow.cpp', [
    ["#include \"capture/PinFloatingBarWindow.h\"", "#include \"capture/PinFloatingBarWindow.h\"\n#include \"hint_style.h\""],
    ["            uiFont, nullptr, DWRITE_FONT_WEIGHT_SEMI_BOLD, DWRITE_FONT_STYLE_NORMAL,\n            DWRITE_FONT_STRETCH_NORMAL, fontPx, locale, m_tooltipFmt.GetAddressOf())) || !m_tooltipFmt) {", "            winone::hint::fontFamily, nullptr, static_cast<DWRITE_FONT_WEIGHT>(winone::hint::fontWeight), DWRITE_FONT_STYLE_NORMAL,\n            DWRITE_FONT_STRETCH_NORMAL, winone::hint::fontSize * s, locale, m_tooltipFmt.GetAddressOf())) || !m_tooltipFmt) {"],
    ["            const float tipW = (std::max)(44.0f * s, measureTooltipWidth(tooltipText) + 16.0f * s);\n            const float tipH = 24.0f * s;\n            const float tipGap = 5.0f * s;", "            const float tipW = (std::min)(winone::hint::maxWidth * s, measureTooltipWidth(tooltipText) + 2 * winone::hint::paddingX * s);\n            const float tipH = (std::ceil(winone::hint::fontSize * winone::hint::lineHeight) + 2 * winone::hint::paddingY) * s;\n            const float tipGap = winone::hint::offset * s;"],
    ["        FloatingGlassBar::drawGlassPanel(m_dcTarget.Get(), tipLocalRect, 6.0f * s, hudPal.isDark, s);", "        winone::hint::draw(m_dcTarget.Get(), tipLocalRect, s);"],
]);
// Geometry comes from the same source as the surface; upstream defaults must
// not keep a separate capture/pin gap or minimum line height.
await adapt('src/capture/CaptureToolbarLayout.cpp', [
    ['#include "capture/CaptureToolbarLayout.h"', '#include "capture/CaptureToolbarLayout.h"\n#include "hint_style.h"'],
    ['    const float gap = 6.0f * safeScale;', '    const float gap = winone::hint::offset * safeScale;'],
    ['        const float sideGap = 8.0f * safeScale;', '        const float sideGap = winone::hint::offset * safeScale;'],
]);
await adapt('src/capture/PinInputController.cpp', [
    ['#include "capture/PinInputController.h"', '#include "capture/PinInputController.h"\n#include "hint_style.h"'],
    ['    const float tipH = 22.0f * safeScale;\n    const float tipY = toolbarRect.bottom + margin;',
     '    const float tipH = std::ceil(winone::hint::fontSize * winone::hint::lineHeight * safeScale) + 2.f * winone::hint::paddingY * safeScale;\n    const float tipY = toolbarRect.bottom + winone::hint::offset * safeScale;'],
]);
{
    const style=JSON.parse(await fs.readFile(path.join(root,'modules/nativeui/hint/style.json'),'utf8'));
    const hex=value=>'0x'+value.slice(1);
    const float=value=>Number.isInteger(value)?`${value}.f`:`${value}f`;
    prepared.set('winone/hint_style.h',Buffer.from(`#pragma once
#include <d2d1.h>
#include <wrl/client.h>
namespace winone::hint {
inline constexpr wchar_t fontFamily[] = L${JSON.stringify(style.fontFamily)};
inline constexpr int fontWeight = ${style.fontWeight};
inline constexpr float fontSize = ${float(style.fontSize)}, lineHeight = ${float(style.lineHeight)}, radius = ${float(style.radius)}, borderWidth = ${float(style.borderWidth)};
inline constexpr float paddingX = ${float(style.paddingX)}, paddingY = ${float(style.paddingY)}, offset = ${float(style.offset)}, maxWidth = ${float(style.maxWidth)};
inline constexpr float shadowOffsetY = ${float(style.shadowOffsetY)}, shadowBlur = ${float(style.shadowBlur)}, shadowAlpha = ${float(style.colors.shadowAlpha)};
inline D2D1_COLOR_F background(float alpha = 1.f){return D2D1::ColorF(${hex(style.colors.background)},alpha);}
inline D2D1_COLOR_F foreground(float alpha = 1.f){return D2D1::ColorF(${hex(style.colors.foreground)},alpha);}
inline D2D1_COLOR_F border(float alpha = 1.f){return D2D1::ColorF(${hex(style.colors.border)},alpha);}
inline D2D1_COLOR_F shadow(float alpha = 1.f){return D2D1::ColorF(${hex(style.colors.shadow)},shadowAlpha * alpha);}
inline void draw(ID2D1RenderTarget* target,const D2D1_RECT_F& rect,float scale,float alpha = 1.f) {
    if(!target || alpha <= 0.001f) return;
    constexpr int steps = 6;
    const float maxSpread = shadowBlur * 0.65f * scale;
    const float offY = shadowOffsetY * scale;
    const float r = radius * scale;
    for(int i = steps; i >= 1; --i) {
        const float t = static_cast<float>(i) / static_cast<float>(steps);
        const float expand = maxSpread * t;
        const float weight = static_cast<float>(steps + 1 - i) / 21.0f;
        Microsoft::WRL::ComPtr<ID2D1SolidColorBrush> shBr;
        if(SUCCEEDED(target->CreateSolidColorBrush(shadow(alpha * weight),shBr.GetAddressOf())) && shBr) {
            const D2D1_RECT_F sRect = D2D1::RectF(rect.left - expand, rect.top - expand + offY, rect.right + expand, rect.bottom + expand + offY);
            const float sr = r + expand;
            target->FillRoundedRectangle(D2D1::RoundedRect(sRect, sr, sr), shBr.Get());
        }
    }
    Microsoft::WRL::ComPtr<ID2D1SolidColorBrush> fill,line;
    if(FAILED(target->CreateSolidColorBrush(background(alpha),fill.GetAddressOf())) ||
       FAILED(target->CreateSolidColorBrush(border(alpha),line.GetAddressOf()))) return;
    target->FillRoundedRectangle(D2D1::RoundedRect(rect,r,r),fill.Get());
    const float inset = borderWidth * 0.5f * scale;
    const D2D1_RECT_F bRect = D2D1::RectF(rect.left + inset, rect.top + inset, rect.right - inset, rect.bottom - inset);
    const float br = (r > inset) ? (r - inset) : r;
    target->DrawRoundedRectangle(D2D1::RoundedRect(bRect,br,br),line.Get(),borderWidth * scale);
}
}
`));
}
// WinOne shared visual tokens; see build/capture-native-visual.mjs.
await (await import('./capture-native-visual.mjs')).applyCaptureVisual({prepared, adapt});
for (const [relative, data] of prepared) {
    const target = path.join(output, relative);
    let previous;
    try { previous = await fs.readFile(target); } catch (error) { if (error.code !== 'ENOENT') throw error; }
    if (previous?.equals(data)) continue;
    await fs.mkdir(path.dirname(target), {recursive: true});
    await fs.writeFile(target, data);
}
// Reuse the exact Solar bitmap assets generated for the existing capture UI.
const iconNames = ['select','region','cover','overflow','gif','saveAs','undo','redo','pin','save','confirm','cancel','ocr','translate','scroll','video','rectangle','ellipse','arrow','pen','text','step','mosaic','blur'];
const iconRoot = path.join(root,'modules/capture/NativeUI/Assets/Icons');
const generated = path.join(output,'winone');
await fs.mkdir(generated,{recursive:true});
const resourceLines = ['#include <windows.h>'];
const headerLines = ['#pragma once','#include <string_view>','namespace winone::icons { struct Resource { std::string_view name; int id; }; inline constexpr Resource resources[] = {'];
for (const [index,name] of iconNames.entries()) {
    const id = 200 + index*2;
    headerLines.push(`{"${name}",${id}},`);
    for (const [offset,suffix] of ['', '-dark'].entries()) {
        const file = path.join(iconRoot,`${name}${suffix}-48.png`);
        await fs.access(file);
        resourceLines.push(`${id+offset} RCDATA "${file.replaceAll('\\','/')}"`);
    }
}
// The existing toolbar uses the confirmation glyph for copying.
headerLines.push(`{"copy",${200+iconNames.indexOf('confirm')*2}},`);
headerLines.push('}; }');
resourceLines.push(`1 ICON "${path.join(root,'internal/branding/icon.ico').replaceAll('\\','/')}"`);
for (const [name,content] of [['winone_icons.rc',resourceLines.join('\n')+'\n'],['winone_icon_resources.h',headerLines.join('\n')+'\n']]) {
    const destination=path.join(generated,name);
    let old='';try{old=await fs.readFile(destination,'utf8');}catch(error){if(error.code!=='ENOENT')throw error;}
    if(old!==content)await fs.writeFile(destination,content,'utf8');
}
await fs.writeFile(path.join(output, 'winone-source.json'), JSON.stringify({version: lock.version, commit: lock.commit,
    purpose: 'WinOne native capture source with verified host integration seams'}, null, 2) + '\n');
console.log(`Prepared ${lock.files.length} verified community files with WinOne host seams`);
