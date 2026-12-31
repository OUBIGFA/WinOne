// WinOne visual pass for the pinned community capture UI. It maps the
// community's slate, emerald, rose and glass styling onto the shared WinOne
// tokens in docs/界面设计规范.md: neutral surfaces, one near-black (dark: near-
// white) accent, semantic danger/warning/success, no gradients. Annotation
// colors, beauty-shell presets and other user content are left unchanged.

// Values mirror modules/nativeui/design/theme.go; the specification lists this
// file among the surfaces that are synchronized by hand.
const tokens = `#pragma once
#include <d2d1.h>
namespace winone::visual {
inline D2D1_COLOR_F accent(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0xececec : 0x181818, a); }
inline D2D1_COLOR_F accentHover(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0xffffff : 0x333333, a); }
inline D2D1_COLOR_F onAccent(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0x161616 : 0xffffff, a); }
inline D2D1_COLOR_F danger(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0xff99a4 : 0xc42b1c, a); }
inline D2D1_COLOR_F dangerHover(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0xffb3bb : 0xa82316, a); }
inline D2D1_COLOR_F warning(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0xfce100 : 0x9d5d00, a); }
inline D2D1_COLOR_F success(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0x6ccb5f : 0x0f7b0f, a); }
inline D2D1_COLOR_F panel(bool dark, float a = 1.f) { return D2D1::ColorF(dark ? 0x1f1f1f : 0xffffff, a); }
inline D2D1_COLOR_F hairline(bool dark) { return dark ? D2D1::ColorF(1.f, 1.f, 1.f, .12f) : D2D1::ColorF(0.f, 0.f, 0.f, .13f); }
}
`;

const excluded = /^src\/capture\/(Studio|OcrResult)/;

// Slate-tinted neutrals (Tailwind slate and the community's "obsidian")
// become grays of the same luminance; chromatic colors are left alone.
function neutralize(text) {
    const channel = value => {
        const v = value.trim().replace(/f$/, '');
        return v.includes('/') ? v.split('/').map(Number.parseFloat).reduce((a, b) => a / b) : Number.parseFloat(v);
    };
    const gray = (r, g, b) => {
        const sat = Math.max(r, g, b) - Math.min(r, g, b);
        if (sat < 4 || sat > 48 || b < r) return null;
        return Math.round(0.2126 * r + 0.7152 * g + 0.0722 * b);
    };
    const part = String.raw`(\d+(?:\.\d+)?f?(?:\s*\/\s*255(?:\.0)?f)?)`;
    text = text.replace(new RegExp(String.raw`ColorF\(\s*${part}\s*,\s*${part}\s*,\s*${part}(?=\s*[,)])`, 'g'), (all, a, b, c) => {
        let [r, g, bl] = [a, b, c].map(channel);
        const scaled = [a, b, c].some(x => x.includes('/'));
        if (!scaled && (r > 1 || g > 1 || bl > 1)) return all;
        if (!scaled) [r, g, bl] = [r, g, bl].map(x => x * 255);
        else [r, g, bl] = [r, g, bl].map(x => x * 255);
        const v = gray(r, g, bl);
        return v === null ? all : `ColorF(${v}.0f / 255.0f, ${v}.0f / 255.0f, ${v}.0f / 255.0f`;
    });
    const unit = String.raw`(0?\.\d+f|1\.0+f|0\.0+f|\d+(?:\.\d+)?f\s*\/\s*255(?:\.0)?f)`;
    text = text.replace(new RegExp(String.raw`\{\s*${unit}\s*,\s*${unit}\s*,\s*${unit}\s*,\s*(\d?\.\d+f)\s*\}`, 'g'), (all, a, b, c, alpha) => {
        const [r, g, bl] = [a, b, c].map(x => channel(x) * 255);
        const v = gray(r, g, bl);
        return v === null ? all : `{ ${(v / 255).toFixed(3)}f, ${(v / 255).toFixed(3)}f, ${(v / 255).toFixed(3)}f, ${alpha} }`;
    });
    return text;
}

// One flat color for every stop of a declared gradient: the community draws
// most surfaces as two- or three-stop gradients.
function flatten(text, file, names) {
    for (const name of names) {
        const start = text.search(new RegExp(String.raw`D2D1_GRADIENT_STOP ${name}\[\d*\]\s*=\s*\{`));
        if (start < 0) throw Error(`Capture visual anchor changed: ${file}: ${name}`);
        const end = text.indexOf('};', start);
        const head = text.slice(0, start).replace(/const\s*$/, '');
        text = head + text.slice(start, end + 2) +
            ` for (auto& winoneStop : ${name}) winoneStop.color = ${name}[0].color;` + text.slice(end + 2);
    }
    return text;
}

export async function applyCaptureVisual({prepared, adapt}) {
    prepared.set('winone/visual_tokens.h', Buffer.from(tokens));
    const include = '#include "visual_tokens.h"\n';
    const mark = file => {
        const text = prepared.get(file).toString('utf8');
        if (!text.startsWith(include)) prepared.set(file, Buffer.from(include + text));
    };
    const edit = async (file, pairs) => { await adapt(file, pairs); mark(file); };
    const change = (file, fn) => {
        prepared.set(file, Buffer.from(fn(prepared.get(file).toString('utf8').replace(/\r\n/g, '\n'))));
        mark(file);
    };

    // v1.7 shares the accent between toolbar, pin and recording windows.
    change('src/capture/FloatingGlassBar.cpp', text => {
        const section = (start, end, body, count = 1) => {
            if (text.split(start).length !== count + 1) throw Error('Glass bar section changed: ' + start);
            let offset = 0;
            for (let i = 0; i < count; i++) {
                const first = text.indexOf(start, offset);
                const last = text.indexOf(end, first + start.length);
                if (last < 0) throw Error('Glass bar section end changed: ' + end);
                text = text.slice(0, first) + body + text.slice(last);
                offset = first + body.length;
            }
        };
        section('    const std::string id = accentId.empty()', '\n}',
            '    (void)accentId;\n    const auto color = winone::visual::accent(dark);\n    return {color.r, color.g, color.b};');
        section('    D2D1_COLOR_F bodyTop{};', '    D2D1_GRADIENT_STOP bodyStops',
            '    const auto bodyTop = winone::visual::panel(isDark), bodyBottom = bodyTop;\n', 2);
        section('        D2D1_GRADIENT_STOP rimStops[3]', '\n    }',
            '        ComPtr<ID2D1SolidColorBrush> rim;\n        rt->CreateSolidColorBrush(winone::visual::hairline(isDark), rim.GetAddressOf());\n        if (rim) rt->DrawRoundedRectangle(D2D1::RoundedRect(innerRimRect, innerRimR, innerRimR), rim.Get(), 1.0f);', 2);
        section('    if (isConfirm) {', '    if (isDanger) {', `    if (isConfirm) {
        ComPtr<ID2D1SolidColorBrush> fill;
        rt->CreateSolidColorBrush(isHovered ? winone::visual::accentHover(isDark, alpha) : winone::visual::accent(isDark, alpha), fill.GetAddressOf());
        if (fill) rt->FillRoundedRectangle(rr, fill.Get());
        return;
    }
`);
        section('    D2D1_GRADIENT_STOP stops[2] = {', '\n}\n\nvoid FloatingGlassBar::drawSeparator', `    ComPtr<ID2D1SolidColorBrush> fill;
    rt->CreateSolidColorBrush(isHovered ? winone::visual::dangerHover(false, alpha) : winone::visual::danger(false, alpha), fill.GetAddressOf());
    if (fill) rt->FillRoundedRectangle(rr, fill.Get());`);
        return text;
    });
    await edit('src/capture/FloatingGlassBar.cpp', [
        ['D2D1::ColorF(0.95f, 0.25f, 0.36f, a)', 'winone::visual::danger(isDark, a)'],
        ['D2D1::ColorF(0.95f, 0.30f, 0.40f, (isHovered ? 0.34f : 0.20f) * alpha)', 'winone::visual::danger(isDark, (isHovered ? 0.34f : 0.20f) * alpha)'],
        ['    p.accentSubtle = p.accentSoftBg;\n    p.panelOuterBorder', '    p.onAccent = winone::visual::onAccent(isDark);\n    p.accentSubtle = p.accentSoftBg;\n    p.panelOuterBorder'],
    ]);

    await edit('src/capture/CaptureHudPalette.h', [
        ['kMintToastBg         = { 0.063f, 0.725f, 0.506f, 0.30f };', 'kMintToastBg         = { 0.094f, 0.094f, 0.094f, 0.92f };'],
        ['kMintToastBorder     = { 0.133f, 0.827f, 0.596f, 0.68f };', 'kMintToastBorder     = { 0.227f, 0.227f, 0.227f, 1.00f };'],
        ['kMintToastText       = { 0.720f, 0.980f, 0.855f, 1.00f };', 'kMintToastText       = { 0.980f, 0.980f, 0.980f, 1.00f };'],
        ['kRecordCoralPrimary  = { 0.937f, 0.267f, 0.267f, 0.98f };', 'kRecordCoralPrimary  = { 0.769f, 0.169f, 0.110f, 1.00f };'],
        ['kRecordCoralHover    = { 0.863f, 0.149f, 0.149f, 1.00f };', 'kRecordCoralHover    = { 0.659f, 0.137f, 0.086f, 1.00f };'],
        ['kRecordCoralSoftBg   = { 0.937f, 0.267f, 0.267f, 0.12f };', 'kRecordCoralSoftBg   = { 0.769f, 0.169f, 0.110f, 0.08f };'],
    ]);
    // The community's white specular inner rim is a gradient; the outer hairline remains.
    await edit('src/capture/CaptureHudRimStyle.h', [
        ['    cTop.a *= op;\n    cMid.a *= op;\n    cBot.a *= op;', '    cTop.a = cMid.a = cBot.a = 0.0f * op;'],
    ]);
    await edit('src/capture/CaptureRendererMarkup.cpp', [
        ['                    ? D2D1::ColorF(0.06f, 0.72f, 0.50f, 0.96f)\n                    : D2D1::ColorF(0.23f, 0.51f, 0.96f, 0.80f);',
         '                    ? winone::visual::accent(FloatingGlassBar::isEffectiveDarkMode())\n                    : winone::visual::accent(FloatingGlassBar::isEffectiveDarkMode(), 0.6f);'],
        ['    m_renderTarget->CreateSolidColorBrush(D2D1::ColorF(0.06f, 0.73f, 0.51f, 0.26f), dotGlowBrush.GetAddressOf());\n    m_renderTarget->CreateSolidColorBrush(D2D1::ColorF(0.13f, 0.85f, 0.60f, 1.0f), dotBrush.GetAddressOf());',
         '    m_renderTarget->CreateSolidColorBrush(D2D1::ColorF(1.0f, 1.0f, 1.0f, 0.0f), dotGlowBrush.GetAddressOf());\n    m_renderTarget->CreateSolidColorBrush(winone::visual::success(isDark), dotBrush.GetAddressOf());'],
        ['                    ? D2D1::ColorF(0.16f, 0.78f, 0.56f, 0.16f)\n                    : D2D1::ColorF(0.20f, 0.52f, 0.96f, 0.14f),',
         '                    ? D2D1::ColorF(0x181818, 0.16f)\n                    : D2D1::ColorF(0x181818, 0.14f),'],
    ]);
    // The confirm glyph sits on the accent, so it takes the opposite theme's icon.
    await edit('src/capture/CaptureRendererMarkup.cpp', [
        ['        FloatingGlassBar::isEffectiveDarkMode(), winoneRect, brush->GetOpacity())) return;',
         '        FloatingGlassBar::isEffectiveDarkMode() != (button.command == ToolbarCommand::Confirm), winoneRect, brush->GetOpacity())) return;'],
    ]);
    change('src/capture/CaptureRendererMarkup.cpp', text => {
        const blue = 'm_renderTarget->CreateSolidColorBrush(D2D1::ColorF(59.0f / 255.0f, 130.0f / 255.0f, 246.0f / 255.0f, 1.0f), blueFill.GetAddressOf());';
        const white = 'm_renderTarget->CreateSolidColorBrush(D2D1::ColorF(1.0f, 1.0f, 1.0f, 1.0f), whiteCheck.GetAddressOf());';
        if (text.split(blue).length !== 3 || text.split(white).length !== 3) throw Error('Capture visual anchor changed: markup check boxes');
        return text.replaceAll(blue, 'm_renderTarget->CreateSolidColorBrush(winone::visual::accent(FloatingGlassBar::isEffectiveDarkMode()), blueFill.GetAddressOf());')
            .replaceAll(white, 'm_renderTarget->CreateSolidColorBrush(winone::visual::onAccent(FloatingGlassBar::isEffectiveDarkMode()), whiteCheck.GetAddressOf());');
    });
    await edit('src/capture/CaptureRendererHud.cpp', [
        ['D2D1::ColorF(0.23f, 0.56f, 0.98f, 0.98f), handleAccentBr.GetAddressOf());', 'D2D1::ColorF(0x181818, 0.98f), handleAccentBr.GetAddressOf());'],
    ]);
    await edit('src/capture/CornerRadiusHelper.cpp', [
        ['                    ? D2D1::ColorF(139.0f / 255.0f, 92.0f / 255.0f, 246.0f / 255.0f, 0.99f)\n                    : D2D1::ColorF(124.0f / 255.0f, 58.0f / 255.0f, 237.0f / 255.0f, 0.97f),',
         '                    ? D2D1::ColorF(0x333333, 0.99f)\n                    : D2D1::ColorF(0x181818, 0.97f),'],
    ]);
    // A click-through pin is a caution state; the alignment guide is a neutral rule.
    await edit('src/capture/PinWindowRender.cpp', [
        ['borderChromeReq.color = D2D1::ColorF(0.0f, 0.85f, 1.0f, 0.84f);', 'borderChromeReq.color = winone::visual::warning(pal.isDark, 0.85f);'],

        ['                            ov.darkBackground ? D2D1::ColorF(0.20f, 0.86f, 0.68f, 0.72f)\n                                              : D2D1::ColorF(0.06f, 0.65f, 0.50f, 0.72f),',
         '                            ov.darkBackground ? D2D1::ColorF(1.0f, 1.0f, 1.0f, 0.72f)\n                                              : D2D1::ColorF(0x181818, 0.72f),'],
    ]);
    await edit('src/capture/PinZoomStage.h', [
        ['m_sharedBrush->SetColor(D2D1::ColorF(0.0f, 0.85f, 1.0f, 0.65f * borderAlphaMul));', 'm_sharedBrush->SetColor(winone::visual::warning(false, 0.85f * borderAlphaMul));'],
    ]);
    change('src/capture/PinContextMenuModel.h', text => {
        const blue = '{0.23f, 0.51f, 0.96f, 1.0f}';
        if (text.split(blue).length !== 4) throw Error('Capture visual anchor changed: pin group accent');
        return text.replaceAll(blue, '{0.094f, 0.094f, 0.094f, 1.0f}');
    });
    await edit('src/capture/PinGroupBarOverlay.cpp', [
        ['D2D1::ColorF(244.0f / 255.0f, 63.0f / 255.0f, 94.0f / 255.0f, pal.isDark ? 0.18f : 0.11f), dangerHoverBrush.GetAddressOf());', 'winone::visual::danger(pal.isDark, pal.isDark ? 0.12f : 0.08f), dangerHoverBrush.GetAddressOf());'],
        ['pal.isDark ? D2D1::ColorF(1.0f, 0.42f, 0.52f, 0.98f)\n                                                     : D2D1::ColorF(225.0f / 255.0f, 29.0f / 255.0f, 72.0f / 255.0f, 0.96f), dangerTextBrush.GetAddressOf());', 'winone::visual::danger(pal.isDark), dangerTextBrush.GetAddressOf());'],
    ]);
    change('src/capture/PinPasteCoordinator.cpp', text => flatten(text, 'PinPasteCoordinator.cpp', ['bgStops']));

    // Recording: danger while recording, warning while paused, success when done.
    await edit('src/capture/RecordingIndicator.cpp', [
        ['D2D1::ColorF(0.95f, 0.2f, 0.2f, 1.0f), m_redDotBrush.GetAddressOf());', 'winone::visual::danger(false), m_redDotBrush.GetAddressOf());'],
        ['D2D1::ColorF(0.95f, 0.2f, 0.2f, 0.28f), m_recordingAuraBrush.GetAddressOf());', 'winone::visual::danger(false, 0.0f), m_recordingAuraBrush.GetAddressOf());'],
        ['D2D1::ColorF(0.96f, 0.62f, 0.04f, 0.28f), m_pausedAuraBrush.GetAddressOf());', 'winone::visual::warning(false, 0.0f), m_pausedAuraBrush.GetAddressOf());'],
        ['D2D1::ColorF(0.96f, 0.62f, 0.04f, 1.0f), m_pausedDotBrush.GetAddressOf());', 'winone::visual::warning(true), m_pausedDotBrush.GetAddressOf());'],
        ['D2D1::ColorF(0.2f, 0.85f, 0.55f, 1.0f), m_audioBrush.GetAddressOf());', 'winone::visual::success(true), m_audioBrush.GetAddressOf());'],
        ['D2D1::ColorF(0.06f, 0.72f, 0.44f, 0.24f), doneAuraBrush.GetAddressOf());', 'winone::visual::success(true, 0.0f), doneAuraBrush.GetAddressOf());'],
        ['D2D1::ColorF(0.06f, 0.72f, 0.44f, 1.0f), doneDotBrush.GetAddressOf());', 'winone::visual::success(true), doneDotBrush.GetAddressOf());'],
        ['                ? D2D1::ColorF(245.0f / 255.0f, 158.0f / 255.0f, 11.0f / 255.0f, isDark ? 0.18f : 0.12f)', '                ? winone::visual::warning(isDark, isDark ? 0.12f : 0.10f)'],
        ['                    : D2D1::ColorF(244.0f / 255.0f, 63.0f / 255.0f, 94.0f / 255.0f, isDark ? 0.18f : 0.10f));', '                    : winone::visual::danger(isDark, isDark ? 0.12f : 0.08f));'],

        ['                ? (isDark ? D2D1::ColorF(253.0f / 255.0f, 224.0f / 255.0f, 130.0f / 255.0f, 0.98f)\n                          : D2D1::ColorF(180.0f / 255.0f, 83.0f / 255.0f, 9.0f / 255.0f, 0.98f))', '                ? winone::visual::warning(isDark)'],
        ['                                  : (isDark ? D2D1::ColorF(254.0f / 255.0f, 195.0f / 255.0f, 205.0f / 255.0f, 0.98f)\n                                            : D2D1::ColorF(190.0f / 255.0f, 18.0f / 255.0f, 60.0f / 255.0f, 0.98f)));', '                                  : winone::visual::danger(isDark));'],
        [`                        { 0.0f, D2D1::ColorF(244.0f / 255.0f, 63.0f / 255.0f, 94.0f / 255.0f, 1.0f) },
                        { 0.45f, D2D1::ColorF(251.0f / 255.0f, 191.0f / 255.0f, 36.0f / 255.0f, 1.0f) },
                        { 1.0f, D2D1::ColorF(16.0f / 255.0f, 185.0f / 255.0f, 129.0f / 255.0f, 1.0f) }`,
         `                        { 0.0f, winone::visual::success(true) },
                        { 0.45f, winone::visual::success(true) },
                        { 1.0f, winone::visual::success(true) }`],

    ]);
    // Long capture: neutral live state; warning only when the user must act.
    await edit('src/capture/ScrollCaptureOverlay.cpp', [
        ['baseCol = D2D1::ColorF(0.96f, 0.62f, 0.04f, 0.96f);', 'baseCol = winone::visual::warning(pal.isDark);'],
        ['baseCol = D2D1::ColorF(0.13f, 0.77f, 0.37f, 1.0f);', 'baseCol = pal.accent;'],
    ]);
    await edit('src/capture/ScrollCaptureOverlayControlBar.cpp', [
        ['D2D1_COLOR_F dotColor = D2D1::ColorF(0.22f, 0.74f, 0.97f, 1.0f);', 'const auto dotPalette = FloatingGlassBar::resolveThemePalette();\n    D2D1_COLOR_F dotColor = dotPalette.accent;'],
        ['        dotColor = D2D1::ColorF(0.22f, 0.74f, 0.97f, 1.0f);', '        dotColor = dotPalette.accent;'],
        ['dotColor = D2D1::ColorF(0.96f, 0.62f, 0.04f, 1.0f);', 'dotColor = winone::visual::warning(dotPalette.isDark);'],
        ['dotColor = D2D1::ColorF(0.13f, 0.80f, 0.44f, 0.72f + 0.07f * static_cast<float>(pulseStep));', 'dotColor.a = 0.72f + 0.07f * static_cast<float>(pulseStep);'],
    ]);
    // Spacing on the 4 DIP grid and the shared radius scale.
    await edit('src/capture/CaptureToolbarLayout.cpp', [
        ['    const float gapX = (state.mode == OverlayMode::RecordRegion ? 5.0f : 2.5f) * scale;\n    const float sepWidth = 11.5f * scale;\n    const float paddingX = 8.5f * scale;\n    const float paddingY = 6.0f * scale;\n    const float tierGap = 7.5f * scale;',
         '    const float gapX = 4.0f * scale;\n    const float sepWidth = 8.0f * scale;\n    const float paddingX = 8.0f * scale;\n    const float paddingY = 8.0f * scale;\n    const float tierGap = 8.0f * scale;'],
        ['    const float secGapX = 4.0f * scale;\n    const float secPaddingX = 10.0f * scale;', '    const float secGapX = 8.0f * scale;\n    const float secPaddingX = 12.0f * scale;'],
    ]);
    await edit('src/capture/CaptureRendererToolbar.cpp', [
        ['            const float btnRadius = (button.isSecondary ? 6.5f : 7.5f) * scale;', '            const float btnRadius = 8.0f * scale;'],
    ]);
    // Tooltips and badges 8, menus and pills 12, toolbars and panels 16.
    const radius = n => n <= 7 ? 8 : n < 11.5 ? 12 : 16;
    for (const file of ['src/capture/CaptureRendererToolbar.cpp', 'src/capture/CaptureRenderer.cpp', 'src/capture/CaptureRendererHud.cpp',
        'src/capture/PinWindowRender.cpp', 'src/capture/PinGroupBarOverlay.cpp']) {
        change(file, text => text.replace(/drawGlassPanel\(([^;]*?), (\d+(?:\.\d+)?)f \* (scale|dpiScale)(, [^;]*?\);)/g,
            (all, head, n, unit, tail) => `drawGlassPanel(${head}, ${radius(Number(n))}.0f * ${unit}${tail}`));
    }
    change('src/capture/CaptureRenderer.cpp', text => text
        .replace('    const float pillRadius = 10.0f * scale;', '    const float pillRadius = 12.0f * scale;')
        .replace('    const float menuRadius = 11.0f * scale;', '    const float menuRadius = 12.0f * scale;'));

    for (const [file, data] of prepared) {
        if (!file.startsWith('src/capture/') || excluded.test(file) || !/\.(cpp|h)$/.test(file)) continue;
        const text = data.toString('utf8');
        const next = neutralize(text);
        if (next !== text) prepared.set(file, Buffer.from(next));
    }
}
