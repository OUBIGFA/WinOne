#include "draft_store.h"
#include "capture_settings.h"
#include "capture/MarkupEngine.h"
#include "capture/CaptureToolbarLayout.h"
#include "capture/CaptureInteractionPolicy.h"
#include "capture/PinInputController.h"
#include "capture/ScrollCapture.h"
#include "scroll_fixture.h"
#include "animated_pin.h"
#include "barcode.h"
#include "hint_style.h"
#include "number_label.h"
#include "markup_preferences.h"
#include <opencv2/imgcodecs.hpp>
#include <iostream>
#include <fstream>

int wmain(int argc, wchar_t** argv) {
    using namespace tools3000::capture;
    try {
        if (argc != 2) throw std::invalid_argument("Pass a repository temporary PNG path");
        const std::filesystem::path destination = argv[1];
        if (!destination.is_absolute() || destination.wstring().find(L"_temp") == std::wstring::npos || std::filesystem::exists(destination))
            throw std::invalid_argument("Choose a new task-owned image path");
        if (!initializeMarkupTextRenderer()) throw std::runtime_error("Community text renderer did not initialize");
        for (const auto &[sample, expected] : {std::pair{"qrcode-1/1.png", "When we at WRT"}, std::pair{"code128-1/1.png", "168901"}}) {
            std::ifstream input(std::filesystem::path(WINONE_CODE_SAMPLES) / sample, std::ios::binary);
            const std::vector<uchar> bytes(std::istreambuf_iterator<char>{input}, {});
            if (bytes.empty()) throw std::runtime_error(std::string("Missing barcode fixture: ") + sample);
            const auto symbols = winone::capture::readBarcodes(cv::imdecode(bytes, cv::IMREAD_COLOR), true);
            if (symbols.empty() || !symbols.front().text.starts_with(expected) || symbols.front().boundingBox.empty())
                throw std::runtime_error(std::string("Barcode mismatch: ") + sample);
        }
        for (const auto *extension : {".gif", ".webp", ".png"}) {
            cv::Animation animation;
            animation.frames.emplace_back(64, 64, CV_8UC4, cv::Scalar(0, 0, 255, 255));
            animation.frames.emplace_back(64, 64, CV_8UC4, cv::Scalar(0, 255, 0, 255));
            animation.durations = {100, 200};
            std::vector<uchar> bytes;
            if (!cv::imencodeanimation(extension, animation, bytes)) throw std::runtime_error(std::string("Animation encoding failed: ") + extension);
            const auto decoded = winone::capture::decodePinAnimation(bytes);
            if (decoded.frames.size() != 2 || decoded.durations != animation.durations || decoded.frames[1].at<cv::Vec4b>(0,0)[1] < 180)
                throw std::runtime_error(std::string("Animated pin mismatch: ") + extension);
        }
        for (const auto staging : {1u, 32u * 1024 * 1024}) {
            const std::vector<int> positions{160, 80, 0, 80, 160, 240, 160, 240, 320};
            setCaptureBackendFactoryForTesting([positions] { return std::make_unique<ScrollPageFixture>(positions); });
            ScrollCaptureOptions options;
            options.mode = ScrollMode::Manual;
            options.captureRect = {0, 0, 480, 320};
            options.stagingDirectory = destination.parent_path();
            options.maxInMemoryStagingBytes = staging;
            auto &scroll = ScrollCapture::instance();
            cv::Mat output;
            scroll.setCompletionCallback([&](const ScrollCaptureResult &result) { output = result.stitchedImage.clone(); });
            scroll.start(options);
            for (size_t index = 0; index < positions.size(); ++index) scroll.captureCurrentFrame();
            scroll.stop();
            scroll.setCompletionCallback({});
            setCaptureBackendFactoryForTesting({});
            cv::Mat page(1280, 480, CV_8UC3);
            cv::RNG random(0x57494e4f);
            random.fill(page, cv::RNG::UNIFORM, 20, 235);
            if (output.size() != cv::Size(480, 640) || cv::norm(output, page.rowRange(0, 640), cv::NORM_INF) > 1)
                throw std::runtime_error("Bidirectional capture differs from source page: " + std::to_string(output.rows));
        }
        // Both native toolbar layouts must consume the shared hint spacing,
        // including when the surface is scaled for a different display.
        for (const float scale : {1.f, 1.5f, 2.f}) {
            const auto button = D2D1::RectF(100 * scale, 200 * scale, 130 * scale, 230 * scale);
            const auto tip = calculateTooltipRect(button, 100 * scale, 28 * scale, scale,
                D2D1::SizeF(800 * scale, 600 * scale), {}, {}, {}, false);
            if (std::abs(button.top - tip.bottom - winone::hint::offset * scale) > .01f)
                throw std::runtime_error("Capture tooltip ignores shared anchor spacing");
            const auto pin = PinInputController::computeTooltipRect(button, 115 * scale,
                800 * scale, 600 * scale, scale);
            if (std::abs(pin.top - button.bottom - winone::hint::offset * scale) > .01f)
                throw std::runtime_error("Pin tooltip ignores shared anchor spacing");
            const float height = std::ceil(winone::hint::fontSize * winone::hint::lineHeight * scale) +
                2 * winone::hint::paddingY * scale;
            if (std::abs(pin.bottom - pin.top - height) > .01f)
                throw std::runtime_error("Pin tooltip ignores shared text height and padding");
        }
        // Exercise the production layout for capture, recording setup, and the
        // number tool. Edges may clamp, but an unconstrained bar must center.
        for (const auto mode : {OverlayMode::Screenshot, OverlayMode::RecordRegion}) {
            CaptureState state;
            state.mode = mode;
            state.options.showShortcutHints = false;
            state.currentTool = MarkupTool::Number;
            state.isMarkupToolActive = mode != OverlayMode::RecordRegion;
            const auto selection = D2D1::RectF(600, 120, 1800, 650);
            rebuildCaptureToolbar(state, selection, D2D1::SizeF(2400, 1200));
            const auto primary = state.primaryToolbarRect;
            if (std::abs((primary.left + primary.right) / 2 - 1200) > 1)
                throw std::runtime_error("Capture/recording toolbar is not centered on the picture");
            if (mode != OverlayMode::RecordRegion) {
                const auto trigger = std::find_if(state.toolbarButtons.begin(), state.toolbarButtons.end(), [](const auto& b) {
                    return !b.isSecondary && b.command == ToolbarCommand::SelectTool && b.tool == MarkupTool::Number;
                });
                if (trigger == state.toolbarButtons.end()) throw std::runtime_error("Number tool missing");
                const auto secondary = state.secondaryToolbarRect;
                if (std::abs(secondary.left + secondary.right - trigger->rect.left - trigger->rect.right) > 2)
                    throw std::runtime_error("Number options are not centered on their trigger");
            }
        }
        const auto valid=winone::capture::normalizeCaptureSettings({{"outputDirectory","C:/captures"},{"toolbarTools",{"crop"}}});
        if(valid.at("toolbarTools")!=winone::capture::json::array({"crop","ocr","translate","step"})) throw std::runtime_error("Legacy toolbar did not adopt new tools exactly once");
        for(const auto& invalid:std::vector<winone::capture::json>{
            {{"outputDirectory","relative"}},{{"outputDirectory","C:/captures"},{"scrollDelay",1}},
            {{"outputDirectory","C:/captures"},{"toolbarTools",{"crop","crop"}}},
            {{"outputDirectory","C:/captures"},{"theme","unknown"}},{{"outputDirectory","C:/captures"},{"copyToClipboard","yes"}}}) {
            bool rejected=false;try{winone::capture::normalizeCaptureSettings(invalid);}catch(const std::exception&){rejected=true;}
            if(!rejected)throw std::runtime_error("Invalid capture preferences were accepted");
        }
        {
            // Rendering must honor the same fill/size options as the toolbar.
            const auto* handler = MarkupToolRegistry::instance().getHandler(MarkupTool::Number);
            MarkupElement number;
            number.tool = MarkupTool::Number; number.startPt = {70,70}; number.numberValue = 1;
            number.color = {16,185,129,255}; number.fontSize = 44; number.dpiScale = 1;
            number.thickness = 44; number.numberShape = NumberBadgeShape::Circle;
            cv::Mat hollow(140,140,CV_8UC4,cv::Scalar(240,240,240,255));
            number.fill = false; handler->render(hollow,number);
            cv::Mat filled(140,140,CV_8UC4,cv::Scalar(240,240,240,255));
            number.fill = true; handler->render(filled,number);
            if (cv::norm(hollow,filled,cv::NORM_L1) < 10000)
                throw std::runtime_error("Number renderer ignores hollow/filled style");
            const auto bounds = handler->getBoundingBox(number);
            handler->resize(number,24,-24,HitArea::RT);
            if (number.fontSize <= 44 || handler->getBoundingBox(number).width <= bounds.width)
                throw std::runtime_error("Number resize handle does not change the rendered size");
            CaptureState sizeState;
            const auto sizeBeforeWheel = number.fontSize;
            applyWheelAdjustmentToActiveElement(sizeState, number, 1, false, 1.f);
            if (number.fontSize <= sizeBeforeWheel)
                throw std::runtime_error("Wheel shrank a resized number to the old pen-width limit");
            number.numberShape = NumberBadgeShape::RoundedSquare; number.numberValue = 888;
            number.text = "说明";
            const auto wide = winone::number_label::layout(number);
            const auto badgeImage = winoneNumberBadgeBitmap(number);
            int rightmost = 0;
            for (int y = 0; y < badgeImage.rows; ++y) for (int x = 0; x < badgeImage.cols; ++x)
                if (badgeImage.at<cv::Vec4b>(y,x)[3]) rightmost = std::max(rightmost,x);
            if (wide.tipX <= number.startPt.x + rightmost - badgeImage.cols / 2)
                throw std::runtime_error("Wide number badge overlaps its note");
        }
        {
            MarkupEngine engine;
            engine.setBaseImage(cv::Mat(320, 640, CV_8UC4, cv::Scalar(245, 245, 245, 255)));
            auto* first = engine.drawNumberMark({50, 60}, MarkupColor::Red(), 1, NumberBadgeShape::Circle, NumberFormat::Arabic);
            first->fontSize = 20; first->fill = true; first->text = "中文说明 Native caption"; first->textMaxWidth = 300;
            const auto firstId = first->id;
            auto* middle = engine.drawNumberMark({50, 160}, MarkupColor::Red(), 1, NumberBadgeShape::Circle, NumberFormat::Arabic);
            const auto middleId = middle->id;
            engine.drawNumberMark({50, 260}, MarkupColor::Red(), 1, NumberBadgeShape::Circle, NumberFormat::Arabic);
            auto* edited = engine.getElementById(firstId);
            edited->isEditing = true;
            edited->winoneNumberEditorSize = {160, 26};
            edited->winoneNumberEditorLineHeight = 26;
            const auto bubble = winone::number_label::layout(*edited);
            if (bubble.textRect.x - bubble.boxRect.x < 8 || bubble.textRect.y - bubble.boxRect.y < 5 ||
                bubble.boxRect.br().x - bubble.textRect.br().x < 8 || bubble.boxRect.br().y - bubble.textRect.br().y < 5)
                throw std::runtime_error("Number input does not have safe inner spacing");
            const auto editingFrame = engine.getCompositeImage();
            edited->isEditing = false; edited->winoneNumberEditorSize = {}; edited->winoneNumberEditorLineHeight = 0;
            const auto committedFrame = engine.getCompositeImage();
            if (cv::norm(editingFrame, committedFrame, cv::NORM_L1) < 100)
                throw std::runtime_error("Confirming a number note left the cached empty editing bubble");
            const auto initial = engine.exportElements();
            if (initial[0].numberValue != 1 || initial[1].numberValue != 2 || initial[2].numberValue != 3)
                throw std::runtime_error("Native number sequence did not start at one");
            engine.removeElement(middleId);
            const auto removed = engine.exportElements();
            if (removed.size() != 2 || removed[1].numberValue != 2) throw std::runtime_error("Deleting a middle step left a numbering gap");
            if (!engine.undo()) throw std::runtime_error("Community undo did not restore the removed step");
            const auto restored = engine.exportElements();
            if (restored.size() != 3 || restored[2].numberValue != 3 || engine.getElementById(firstId)->text != "中文说明 Native caption")
                throw std::runtime_error("Undo changed numbering or explanation text");
            const auto rendered = engine.getCompositeImage();
            std::vector<uchar> png;
            if (!cv::imencode(".png", rendered, png)) throw std::runtime_error("Community image encoding failed");
            std::ofstream image(destination, std::ios::binary); image.write(reinterpret_cast<const char*>(png.data()), png.size());
            if (!image) throw std::runtime_error("Could not save native number rendering evidence");
            size_t badgeRed = 0, badgeWhite = 0, calloutGray = 0, calloutWhite = 0;
            for (int y = 40; y < 80; ++y) for (int x = 30; x < 70; ++x) {
                const auto pixel = rendered.at<cv::Vec4b>(y, x);
                if (pixel[2] > 220 && pixel[1] < 90 && pixel[0] < 120) ++badgeRed;
                if (pixel[0] > 240 && pixel[1] > 240 && pixel[2] > 240) ++badgeWhite;
            }
            for (int y = 35; y < 100; ++y) for (int x = 80; x < 410; ++x) {
                const auto pixel = rendered.at<cv::Vec4b>(y, x);
                if (std::abs(int(pixel[0]) - 47) <= 3 && std::abs(int(pixel[1]) - 47) <= 3 && std::abs(int(pixel[2]) - 47) <= 3) ++calloutGray;
                if (pixel[0] > 250 && pixel[1] > 250 && pixel[2] > 250) ++calloutWhite;
            }
            if (badgeRed < 200 || badgeWhite < 10 || calloutGray < 300 || calloutWhite < 10)
                throw std::runtime_error("Number explanation mismatch: badgeRed=" + std::to_string(badgeRed) +
                    " badgeWhite=" + std::to_string(badgeWhite) +
                    " calloutGray=" + std::to_string(calloutGray) +
                    " calloutWhite=" + std::to_string(calloutWhite));
        }
        {
            auto& config = tools3000::core::ConfigManager::instance();
            auto preferences = destination; preferences += L".preferences";
            if (!config.initialize(preferences)) throw std::runtime_error("Cannot initialize isolated preferences");
            // Existing text preferences must survive adopting per-tool styles.
            config.set("/capture/markup/text/outline", false);
            CaptureState state;
            winone::capture::markup_preferences::load(state, MarkupTool::Text);
            if (state.currentTextOutline) throw std::runtime_error("Legacy text outline preference was reset");
            state.currentTool = MarkupTool::Arrow; state.isMarkupToolActive = true;
            state.currentColor = {12, 34, 56, 200}; state.currentStrokeWidth = 11;
            state.currentLineStyle = LineStyle::Dashed; state.currentFillMode = true;
            state.currentElementCornerRadius = 9; state.currentArrowStyle = ArrowStyle::DoubleEnded;
            state.currentTextOutlineColor = MarkupColor::White(); state.currentOutlineWidth = 7;
            state.currentSmoothCurve = true; state.currentLineArrowEnabled = true;
            state.currentStartCap = LineCapStyle::SolidCircle; state.currentEndCap = LineCapStyle::BarStop;
            winone::capture::markup_preferences::save(state);
            if (!config.flush()) throw std::runtime_error("Annotation preferences did not reach disk");
            config.shutdown();
            if (!config.initialize(preferences)) throw std::runtime_error("Cannot reopen isolated preferences");
            CaptureState restored;
            winone::capture::markup_preferences::load(restored, MarkupTool::Arrow);
            if (restored.currentColor != MarkupColor{12,34,56,200} || restored.currentStrokeWidth != 11 ||
                restored.currentLineStyle != LineStyle::Dashed || !restored.currentFillMode ||
                restored.currentElementCornerRadius != 9 || restored.currentArrowStyle != ArrowStyle::DoubleEnded ||
                restored.currentTextOutline || restored.currentTextOutlineColor != MarkupColor::White() ||
                restored.currentOutlineWidth != 7 || !restored.currentSmoothCurve || !restored.currentLineArrowEnabled ||
                restored.currentStartCap != LineCapStyle::SolidCircle || restored.currentEndCap != LineCapStyle::BarStop)
                throw std::runtime_error("Saved annotation styles did not survive configuration restart");
            winone::capture::markup_preferences::load(restored, MarkupTool::Rectangle, true);
            if (restored.currentColor != MarkupColor::Black() || !restored.currentFillMode || restored.currentStrokeWidth != 4)
                throw std::runtime_error("Arrow preferences leaked into cover defaults");
            winone::capture::markup_preferences::load(restored, MarkupTool::Rectangle);
            if (restored.currentColor != MarkupColor::Red() || restored.currentFillMode)
                throw std::runtime_error("Cover preferences leaked into rectangle defaults");
            state.currentTool = MarkupTool::Number;
            state.currentNumberShape = NumberBadgeShape::RoundedSquare;
            state.currentNumberFormat = NumberFormat::Arabic; state.currentFillMode = false;
            winone::capture::markup_preferences::save(state);
            if (!config.flush()) throw std::runtime_error("Number style did not reach disk");
            config.shutdown();
            if (!config.initialize(preferences)) throw std::runtime_error("Cannot reopen number preferences");
            winone::capture::markup_preferences::load(restored, MarkupTool::Number);
            if (restored.currentNumberShape != NumberBadgeShape::RoundedSquare || restored.currentFillMode)
                throw std::runtime_error("Number shape/fill did not survive restart");
            config.shutdown();
        }
        shutdownMarkupTextRenderer();
        std::cout << "PASS: native number explanation rendering, middle deletion renumbering, undo and text retention\n";
        return 0;
    } catch (const std::exception& error) { std::cerr << error.what() << '\n'; return 1; }
}
