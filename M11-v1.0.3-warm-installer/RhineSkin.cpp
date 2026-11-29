#include "RhinePlugin.h"
#include <commctrl.h>
#include <objidl.h>
#include <gdiplus.h>
#include <shobjidl.h>
#include <windowsx.h>
#include <algorithm>
#include <atomic>
#include <cmath>
#include <cwchar>
#include <cwctype>
#include <memory>

using namespace Gdiplus;

namespace {

enum Page { Start, Installing, Installed, Confirm, Removing, Removed, Failed };
enum Control {
    Close = 7100, Primary, Secondary, Toggle, Browse, DesktopLink, StartLink, RunAfter,
    KeepData, PathEdit
};
constexpr UINT UpdateProgress = WM_APP + 61;
constexpr UINT ShowFailure = WM_APP + 62;
#ifdef RHINE_QA
constexpr UINT SaveFrame = WM_APP + 63;
#endif
constexpr wchar_t SkinClass[] = L"RhineSetupSurface";
constexpr int Width = 560, MainHeight = 350, DrawerHeight = 170;
constexpr DWORD Orange1 = 0xFF8A5B, Orange2 = 0xFF5A36, Ink = 0x2B2A2E, Muted = 0x8A8790;
constexpr DWORD Drawer = 0xF6F4F1;
constexpr wchar_t YaHei[] = L"Microsoft YaHei UI";
constexpr wchar_t DefaultPath[] = L"%LOCALAPPDATA%\\Programs\\Rhine-M11";

struct Box { float x, y, w, h; };
struct Progress { int percent; std::wstring detail; };
Color color(DWORD rgb, BYTE alpha = 255) { return Color(alpha, BYTE(rgb >> 16), BYTE(rgb >> 8), BYTE(rgb)); }

void roundPath(GraphicsPath& path, Box box, float radius) {
    float d = 2 * radius;
    path.AddArc(box.x, box.y, d, d, 180, 90);
    path.AddArc(box.x + box.w - d, box.y, d, d, 270, 90);
    path.AddArc(box.x + box.w - d, box.y + box.h - d, d, d, 0, 90);
    path.AddArc(box.x, box.y + box.h - d, d, d, 90, 90);
    path.CloseFigure();
}

void gradient(Graphics& g, Box box, float radius, Color start, Color end, LinearGradientMode mode) {
    LinearGradientBrush brush(RectF(box.x, box.y, box.w, box.h), start, end, mode);
    if (radius == 0) {
        g.FillRectangle(&brush, box.x, box.y, box.w, box.h);
        return;
    }
    GraphicsPath path;
    roundPath(path, box, radius);
    g.FillPath(&brush, &path);
}

void roundFill(Graphics& g, Box box, float radius, Color fill, Color border = Color(0,0,0,0)) {
    if (box.w <= 0 || box.h <= 0) return;
    GraphicsPath path;
    roundPath(path, box, radius);
    SolidBrush brush(fill);
    g.FillPath(&brush, &path);
    if (border.GetAlpha()) {
        Pen pen(border, 1);
        g.DrawPath(&pen, &path);
    }
}

void shadow(Graphics& g, Box box, float radius, float offset, int blur, DWORD tint, float opacity) {
    // Concentric translucent fills approximate the CSS shadow without scaling a bitmap.
    for (int i = blur; i >= 0; --i) {
        float spread = static_cast<float>(i);
        float falloff = 1.0f - spread / (blur + 1.0f);
        auto alpha = static_cast<BYTE>(std::lround(255 * opacity * falloff / ((blur + 2) / 2.0f)));
        if (alpha) roundFill(g, {box.x - spread, box.y + offset - spread,
                                 box.w + 2 * spread, box.h + 2 * spread},
                            radius + spread, color(tint, alpha));
    }
}

void text(Graphics& g, const std::wstring& value, Box box, float pixels, DWORD tint,
          bool bold = false, bool centered = true, const wchar_t* face = YaHei) {
    Font font(face, pixels, bold ? FontStyleBold : FontStyleRegular, UnitPixel);
    if (font.GetLastStatus() != Ok) return;
    SolidBrush brush(color(tint));
    StringFormat format(StringFormat::GenericTypographic());
    format.SetAlignment(centered ? StringAlignmentCenter : StringAlignmentNear);
    format.SetLineAlignment(StringAlignmentCenter);
    format.SetFormatFlags(StringFormatFlagsNoWrap);
    format.SetTrimming(StringTrimmingEllipsisCharacter);
    g.DrawString(value.c_str(), static_cast<INT>(value.size()), &font,
                 RectF(box.x, box.y, box.w, box.h), &format, &brush);
}

void strokes(Graphics& g, const PointF* points, int count, DWORD tint, float width) {
    Pen pen(color(tint), width);
    g.DrawLines(&pen, points, count);
}

std::wstring windowText(HWND window) {
    int length = GetWindowTextLengthW(window);
    std::wstring value(length + 1, L'\0');
    value.resize(GetWindowTextW(window, value.data(), length + 1));
    return value;
}

std::wstring fullPath(std::wstring path) {
    wchar_t expanded[1024], full[1024];
    DWORD count = ExpandEnvironmentStringsW(path.c_str(), expanded, 1024);
    if (!count || count > 1024) return {};
    const auto length = std::wcslen(expanded);
    const bool drive = length > 3 && iswalpha(expanded[0]) && expanded[1] == L':' &&
        (expanded[2] == L'\\' || expanded[2] == L'/');
    const bool unc = length > 4 && expanded[0] == L'\\' && expanded[1] == L'\\' &&
        expanded[2] != L'.' && expanded[2] != L'?';
    if ((!drive && !unc) || std::wcspbrk(expanded + 2, L"<>:\"|?*")) return {};
    count = GetFullPathNameW(expanded, 1024, full, nullptr);
    if (count < 4 || count >= 1024) return {};
    std::wstring result(full);
    while (result.size() > 3 && result.back() == L'\\') result.pop_back();
    if (unc && std::count(result.begin() + 2, result.end(), L'\\') < 2) return {};
    return result.size() > 3 ? result : L"";
}

std::wstring folderDestination(std::wstring folder, const std::wstring& installPath) {
    const auto normalized = fullPath(folder);
    if (!normalized.empty() &&
        CompareStringOrdinal(normalized.c_str(), -1, installPath.c_str(), -1, TRUE) == CSTR_EQUAL)
        return normalized;
    // The folder picker selects a parent, but an explicit Rhine-M11 folder
    // is already a destination. The editable path accepts any full path.
    const auto last = folder.find_last_not_of(L'\\');
    if (last == std::wstring::npos) return {};
    folder.resize(last + 1);
    const auto leaf = folder.substr(folder.find_last_of(L'\\') + 1);
    if (CompareStringOrdinal(leaf.c_str(), -1, L"Rhine-M11", -1, TRUE) != CSTR_EQUAL)
        folder += L"\\Rhine-M11";
    return fullPath(folder);
}

struct Skin {
    HWND wizard, window = nullptr, controls[10]{};
    Page page = Start;
    int dpi = 96, testDpi = 0, progress = 0, hover = 0;
    bool opened = false, fixedPath = false, desktop = true, start = true, launch = false, keep = true;
    bool sizing = false;
    HFONT editFont = nullptr;
    HBRUSH white = nullptr;
    std::wstring version, detail, required, available, installPath;
    std::unique_ptr<Bitmap> logo;
    HWND control(Control id) const { return controls[id - Close]; }
    explicit Skin(HWND parent) : wizard(parent), white(CreateSolidBrush(RGB(255,255,255))) {}
    ~Skin() {
        logo.reset();
        if (editFont) DeleteObject(editFont);
        DeleteObject(white);
    }

    int px(float logical) const { return int(std::lround(logical * dpi / 96.0)); }
    int height() const { return MainHeight + (page == Start && opened ? DrawerHeight : 0); }
    bool inProgress() const { return page == Installing || page == Removing; }

    Box bounds(Control id) const {
        switch (id) {
        case Close: return {518, 12, 30, 30};
        case Primary: return page == Confirm ? Box{287,238,200,44} : Box{160,238,240,44};
        case Secondary: return page == Confirm ? Box{73,238,200,44} : Box{263,304,34,20};
        case Toggle: return {451,304,75,20};
        case Browse: return {466,382,60,20};
        case DesktopLink: return {34,449,128,22};
        case StartLink: return {188,449,115,22};
        case RunAfter: return {329,449,115,22};
        case KeepData: return {218,303,124,22};
        case PathEdit: return {50,381,396,21};
        }
        return {};
    }

    bool visible(Control id) const {
        switch (id) {
        case Close: return true;
        case Primary: return !inProgress() && page != Failed;
        case Secondary: return page == Confirm || page == Installed;
        case Toggle: return page == Start;
        case KeepData: return page == Confirm;
        case PathEdit: case Browse: case DesktopLink: case StartLink: case RunAfter:
            return page == Start && opened;
        }
        return false;
    }

    void resize(POINT position) {
        if (sizing) return;
        sizing = true;
        const int w = px(Width), h = px(height());
        RECT screen{};
        MONITORINFO info{sizeof(info)};
        if (GetMonitorInfoW(MonitorFromPoint(position, MONITOR_DEFAULTTONEAREST), &info)) {
            screen = info.rcWork;
            position.x = std::clamp(position.x, screen.left, std::max(screen.left, screen.right - w));
            position.y = std::clamp(position.y, screen.top, std::max(screen.top, screen.bottom - h));
        }
        SetWindowPos(wizard, nullptr, position.x, position.y, w, h,
                     SWP_FRAMECHANGED | SWP_NOZORDER | SWP_NOACTIVATE);
        HRGN rounded = CreateRoundRectRgn(0, 0, w + 1, h + 1, px(20), px(20));
        if (!SetWindowRgn(wizard, rounded, TRUE)) DeleteObject(rounded);
        SetWindowPos(window, HWND_TOP, 0, 0, w, h, SWP_NOACTIVATE);
        for (int id = Close; id <= PathEdit; ++id) {
            auto b = bounds(Control(id));
            auto child = control(Control(id));
            SetWindowPos(child, nullptr, px(b.x), px(b.y), px(b.w), px(b.h),
                         SWP_NOZORDER | SWP_NOACTIVATE);
            ShowWindow(child, visible(Control(id)) ? SW_SHOWNA : SW_HIDE);
        }
        EnableWindow(control(Browse), !fixedPath);
        SendMessageW(control(PathEdit), EM_SETREADONLY, fixedPath, 0);
        auto font = CreateFontW(-px(13), 0, 0, 0, FW_NORMAL, FALSE, FALSE, FALSE,
                                DEFAULT_CHARSET, OUT_DEFAULT_PRECIS, CLIP_DEFAULT_PRECIS,
                                ANTIALIASED_QUALITY, DEFAULT_PITCH, L"Segoe UI");
        SendMessageW(control(PathEdit), WM_SETFONT, WPARAM(font), TRUE);
        if (editFont) DeleteObject(editFont);
        editFont = font;
        InvalidateRect(window, nullptr, FALSE);
        sizing = false;
    }

    void resizeHere() {
        RECT rect{};
        GetWindowRect(wizard, &rect);
        resize({rect.left, rect.top});
    }

    void updateSpace() {
        auto path = fullPath(windowText(control(PathEdit)));
        ULARGE_INTEGER bytes{};
        bool found = false;
        while (path.size() >= 3) {
            if (GetDiskFreeSpaceExW(path.c_str(), &bytes, nullptr, nullptr)) {
                found = true;
                break;
            }
            const size_t boundary = path.starts_with(L"\\\\") ? 2 : 3;
            const size_t split = path.find_last_of(L'\\');
            if (path.size() <= boundary || split == std::wstring::npos) break;
            path.resize(std::max(boundary, split));
        }
        wchar_t value[48];
        if (found) {
            swprintf(value, 48, L"%.1f GB", double(bytes.QuadPart) / 1073741824.0);
            available = value;
        } else {
            available = L"—";
        }
        RECT area{0, px(412), px(Width), px(447)};
        InvalidateRect(window, &area, FALSE);
    }

    bool checked(Control id) const {
        switch (id) {
        case DesktopLink: return desktop;
        case StartLink: return start;
        case RunAfter: return launch;
        default: return keep;
        }
    }

    void check(Graphics& g, Control id, const wchar_t* label) const {
        auto bounds = this->bounds(id);
        const float y = bounds.y + (bounds.h - 16) / 2;
        const Box square{bounds.x, y, 16, 16};
        float radius = id == KeepData ? 8 : 4;
        if (checked(id)) {
            gradient(g, square, radius, color(Orange1), color(Orange2), LinearGradientModeForwardDiagonal);
            const PointF tick[]{{square.x + 5, y + 8.2f}, {square.x + 7, y + 10.2f},
                                {square.x + 11, y + 5.8f}};
            strokes(g, tick, 3, 0xFFFFFF, 2.2f);
        } else {
            roundFill(g, {square.x + .75f, y + .75f, 14.5f, 14.5f}, radius - .75f,
                      color(Drawer, 0), color(Muted, 115));
        }
        text(g, label, {bounds.x + 24, bounds.y, bounds.w - 20, bounds.h}, 13,
             checked(id) ? (id == KeepData ? Muted : 0x3A383D) : Muted, false, false);
    }

    void button(Graphics& g, Control id, bool pressed) const {
        auto b = bounds(id);
        if (pressed) b.y += 1;
        const bool primary = id == Primary;
        const bool over = hover == id;
        const wchar_t* label = L"完成";
        if (primary) {
            if (page == Start) label = L"立即安装";
            if (page == Installed) label = L"打开 Rhine";
            if (page == Confirm) label = L"卸载";
        } else if (page == Confirm) {
            label = L"再想想";
        }
        if (primary) {
            shadow(g, b, 22, 6, 12, Orange2, .28f);
            gradient(g, b, 22, color(over ? 0xFF9067 : Orange1), color(over ? 0xFF6240 : Orange2),
                     LinearGradientModeHorizontal);
            text(g, label, b, 15, 0xFFFFFF, true);
        } else if (page == Confirm) {
            roundFill(g, {b.x + .5f, b.y + .5f, b.w - 1, b.h - 1}, 21.5f,
                      color(0xFFFFFF), color(0xE6E2DE));
            text(g, label, b, 15, 0x3A383D, true);
        } else {
            text(g, label, b, 13, Muted);
        }
    }

    void paint(Graphics& g, int offsetX = 0, int offsetY = 0, int active = 0, UINT flags = 0) const {
        g.SetSmoothingMode(SmoothingModeAntiAlias);
        g.SetPixelOffsetMode(PixelOffsetModeHalf);
        g.SetTextRenderingHint(TextRenderingHintAntiAliasGridFit);
        g.TranslateTransform(static_cast<float>(offsetX), static_cast<float>(offsetY));
        const auto scale = dpi / 96.0f;
        g.ScaleTransform(scale, scale);

        LinearGradientBrush warm(RectF(0, 0, Width, float(height())), color(0xFFEDE2), color(0xFFFFFF),
                                 LinearGradientModeVertical);
        const Color stops[]{color(0xFFEDE2), color(0xFFF6F0), color(0xFFFFFF), color(0xFFFFFF)};
        const REAL positions[]{0, .42f, .78f, 1};
        warm.SetInterpolationColors(stops, positions, 4);
        g.FillRectangle(&warm, 0, 0, Width, height());

        const Box mark{242, 60, 76, 76};
        shadow(g, mark, 18, 10, 16, 0x28140A, .18f);
        if (logo) {
            GraphicsPath mask;
            roundPath(mask, mark, 18);
            auto saved = g.Save();
            g.SetClip(&mask, CombineModeIntersect);
            g.SetInterpolationMode(InterpolationModeHighQualityBicubic);
            g.DrawImage(logo.get(), RectF(mark.x, mark.y, mark.w, mark.h), 0, 0,
                        float(logo->GetWidth()), float(logo->GetHeight()), UnitPixel);
            g.Restore(saved);
        }

        const wchar_t* title = L"Rhine M11";
        const wchar_t* subtitle = L"";
        switch (page) {
        case Start: break;
        case Installing: subtitle = L"正在安装，请稍候"; break;
        case Installed: title = L"安装完成"; subtitle = L"Rhine M11 已准备就绪"; break;
        case Confirm: title = L"确定要卸载 Rhine M11 吗？"; subtitle = L"你的歌单和设置可以保留"; break;
        case Removing: title = L"正在卸载"; break;
        case Removed: title = L"已卸载"; subtitle = L"感谢你使用 Rhine"; break;
        case Failed: title = L"操作未完成"; subtitle = L"点击右上角关闭"; break;
        }
        text(g, title, {0,154,560,25}, 20, Ink, true);
        text(g, subtitle, {0,185,560,18}, 13, Muted);

        if (hover == Close) roundFill(g, bounds(Close), 6, color(0, 13));
        DWORD closeTint = (inProgress() && (page == Removing || progress >= 90)) ? 0xCCC7C7 : 0xA3A0A8;
        const PointF down[]{{527.6f,21.6f},{538.4f,32.4f}};
        const PointF up[]{{538.4f,21.6f},{527.6f,32.4f}};
        strokes(g, down, 2, closeTint, 1.4f);
        strokes(g, up, 2, closeTint, 1.4f);

        if (visible(Primary)) button(g, Primary, active == Primary && (flags & ODS_SELECTED));
        if (visible(Secondary)) button(g, Secondary, active == Secondary && (flags & ODS_SELECTED));
        if (page == Start) {
            text(g, L"v" + version + L" · Windows x64", {34,304,220,20}, 12.5f, Muted, false, false);
            text(g, L"安装选项", {451,304,60,20}, 13, Muted);
            const float edge = opened ? 315.65f : 312.35f;
            const PointF chevron[]{{513.2f,edge},{516.5f,opened ? 312.35f : 315.65f},{519.8f,edge}};
            strokes(g, chevron, 3, Muted, 1.6f);
            if (opened) {
                SolidBrush fill(color(Drawer));
                g.FillRectangle(&fill, 0, MainHeight, Width, DrawerHeight);
                gradient(g, {0,350,560,10}, 0, color(0x000000, 12), color(0x000000, 0),
                         LinearGradientModeVertical);
                roundFill(g, {34.5f,374.5f,418,35}, 17.5f, color(0xFFFFFF), color(0xE8E4DF));
                text(g, L"更改位置", bounds(Browse), 13, fixedPath ? 0x9A979E : 0xE8603C);
                text(g, L"所需空间 " + required + L"　·　可用空间 " + available,
                     {38,419,484,15}, 12, 0x9A979E, false, false);
                check(g, DesktopLink, L"创建桌面快捷方式");
                check(g, StartLink, L"添加到开始菜单");
                check(g, RunAfter, L"安装完成后启动");
            }
        }
        if (page == Confirm) check(g, KeepData, L"保留我的用户数据");
        if (inProgress()) {
            SolidBrush track(color(0xF1ECE8));
            g.FillRectangle(&track, 0, 260, Width, 4);
            if (progress) {
                float end = Width * progress / 100.0f;
                gradient(g, {-3,260,end + 3,4}, 2, color(Orange1), color(Orange2),
                         LinearGradientModeHorizontal);
            }
            const wchar_t* verb = page == Installing ? L"正在安装 " : L"正在卸载 ";
            text(g, verb + std::to_wstring(progress) + L"%", {0,272,560,18}, 13.5f, Muted);
            text(g, detail, {24,296,512,14}, 11.5f, 0xADAAB1, false, true, L"Consolas");
        }

        if (active && (flags & ODS_FOCUS) && !(flags & ODS_NOFOCUSRECT)) {
            auto b = bounds(Control(active));
            Pen focus(color(0x9B533A), 1);
            focus.SetDashStyle(DashStyleDot);
            g.DrawRectangle(&focus, b.x + 3, b.y + 3, b.w - 6, b.h - 6);
        }
    }

    void draw(HDC target, int x = 0, int y = 0, int width = 0, int height = 0,
              int active = 0, UINT flags = 0) const {
        if (!width) width = px(Width);
        if (!height) height = px(this->height());
        HDC buffer = CreateCompatibleDC(nullptr);
        BITMAPINFO info{};
        info.bmiHeader = {sizeof(BITMAPINFOHEADER), width, -height, 1, 32, BI_RGB};
        void* pixels = nullptr;
        auto bitmap = CreateDIBSection(buffer, &info, DIB_RGB_COLORS, &pixels, nullptr, 0);
        if (bitmap) {
            auto prior = SelectObject(buffer, bitmap);
            Bitmap backing(width, height, width * 4, PixelFormat32bppRGB, static_cast<BYTE*>(pixels));
            {
                Graphics graphics(&backing);
                paint(graphics, -x, -y, active, flags);
            }
            BitBlt(target, 0, 0, width, height, buffer, 0, 0, SRCCOPY);
            SelectObject(buffer, prior);
            DeleteObject(bitmap);
        }
        DeleteDC(buffer);
    }

#ifdef RHINE_QA
    void saveFrame(UINT_PTR frame) const {
        wchar_t dir[1024]{};
        if (!GetEnvironmentVariableW(L"RHINE_QA_FRAMES", dir, 1024)) return;
        Bitmap bitmap(px(Width), px(height()), PixelFormat32bppARGB);
        {
            Graphics graphics(&bitmap);
            paint(graphics);
        }
        if (visible(PathEdit)) {
            Graphics graphics(&bitmap);
            graphics.SetTextRenderingHint(TextRenderingHintAntiAliasGridFit);
            graphics.ScaleTransform(dpi / 96.0f, dpi / 96.0f);
            text(graphics, windowText(control(PathEdit)), bounds(PathEdit), 13, 0x444444,
                 false, false, L"Segoe UI");
        }
        const CLSID png{0x557cf406, 0x1a04, 0x11d3, {0x9a,0x73,0,0,0xf8,0x1e,0xf3,0x2e}};
        const std::wstring path = std::wstring(dir) + L"\\frame-" + std::to_wstring(frame) + L".png";
        bitmap.Save(path.c_str(), &png, nullptr);
    }
#endif
};

Skin* skin = nullptr;
HWND progressWindow = nullptr;
ULONG_PTR gdiplus = 0;
// 0 staging, 1 confirmation open, 2 cancelled, 3 committing.
std::atomic<int> cancelPhase{3};

void close(Skin& s) {
    if (s.page == Installing) {
        int expected = 0;
        if (!cancelPhase.compare_exchange_strong(expected, 1)) return;
        bool yes = MessageBoxW(s.wizard, L"确定要中止安装吗？", L"Rhine M11",
                               MB_YESNO | MB_ICONQUESTION | MB_DEFBUTTON2) == IDYES;
        cancelPhase.store(yes ? 2 : 0);
        return;
    }
    if (s.page != Removing) {
        PostMessageW(s.wizard, WM_COMMAND, s.page == Installed || s.page == Removed ? IDOK : IDCANCEL, 0);
    }
}

void browse(Skin& s) {
    HRESULT init = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
    if (FAILED(init)) return;
    IFileOpenDialog* dialog = nullptr;
    if (SUCCEEDED(CoCreateInstance(CLSID_FileOpenDialog, nullptr, CLSCTX_INPROC_SERVER,
                                   IID_IFileOpenDialog, reinterpret_cast<void**>(&dialog)))) {
        dialog->SetOptions(FOS_PICKFOLDERS | FOS_FORCEFILESYSTEM | FOS_PATHMUSTEXIST);
        dialog->SetTitle(L"选择 Rhine M11 的安装位置");
        auto path = fullPath(windowText(s.control(PathEdit)));
        IShellItem* initial = nullptr;
        if (SUCCEEDED(SHCreateItemFromParsingName(path.c_str(), nullptr, IID_IShellItem,
                                                 reinterpret_cast<void**>(&initial)))) {
            dialog->SetFolder(initial);
            initial->Release();
        }
        if (SUCCEEDED(dialog->Show(s.wizard))) {
            IShellItem* item;
            if (SUCCEEDED(dialog->GetResult(&item))) {
                PWSTR location;
                if (SUCCEEDED(item->GetDisplayName(SIGDN_FILESYSPATH, &location))) {
                    const auto destination = folderDestination(location, s.installPath);
                    if (!destination.empty()) SetWindowTextW(s.control(PathEdit), destination.c_str());
                    CoTaskMemFree(location);
                }
                item->Release();
            }
        }
        dialog->Release();
    }
    CoUninitialize();
}

LRESULT CALLBACK ButtonProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp, UINT_PTR id, DWORD_PTR data) {
    auto& s = *reinterpret_cast<Skin*>(data);
    if (msg == WM_GETDLGCODE && lp && reinterpret_cast<MSG*>(lp)->wParam == VK_RETURN)
        return DLGC_WANTMESSAGE;
    if (msg == WM_KEYDOWN && wp == VK_RETURN) {
        SendMessageW(hwnd, BM_CLICK, 0, 0);
        return 0;
    }
    if (msg == WM_MOUSEMOVE && s.hover != id) {
        s.hover = static_cast<int>(id);
        TRACKMOUSEEVENT track{sizeof(track), TME_LEAVE, hwnd, 0};
        TrackMouseEvent(&track);
        InvalidateRect(hwnd, nullptr, FALSE);
    } else if (msg == WM_MOUSELEAVE && s.hover == id) {
        s.hover = 0;
        InvalidateRect(hwnd, nullptr, FALSE);
    }
    return DefSubclassProc(hwnd, msg, wp, lp);
}

LRESULT CALLBACK SurfaceProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    if (msg == WM_NCCREATE) {
        auto create = reinterpret_cast<CREATESTRUCTW*>(lp);
        SetWindowLongPtrW(hwnd, GWLP_USERDATA, reinterpret_cast<LONG_PTR>(create->lpCreateParams));
    }
    auto* s = reinterpret_cast<Skin*>(GetWindowLongPtrW(hwnd, GWLP_USERDATA));
    if (!s) return DefWindowProcW(hwnd, msg, wp, lp);
    switch (msg) {
    case WM_ERASEBKGND: return 1;
    case WM_PAINT: {
        PAINTSTRUCT ps{};
        HDC target = BeginPaint(hwnd, &ps);
        s->draw(target);
        EndPaint(hwnd, &ps);
        return 0;
    }
    case WM_PRINT:
    case WM_PRINTCLIENT: {
        HDC dc = reinterpret_cast<HDC>(wp);
        s->draw(dc);
        if (s->visible(PathEdit)) {
            auto b = s->bounds(PathEdit);
            int saved = SaveDC(dc);
            SetViewportOrgEx(dc, s->px(b.x), s->px(b.y), nullptr);
            SendMessageW(s->control(PathEdit), WM_PRINT, wp, PRF_CLIENT | PRF_ERASEBKGND);
            RestoreDC(dc, saved);
        }
        return 0;
    }
    case WM_DRAWITEM: {
        auto* item = reinterpret_cast<DRAWITEMSTRUCT*>(lp);
        auto b = s->bounds(Control(item->CtlID));
        s->draw(item->hDC, s->px(b.x), s->px(b.y), s->px(b.w), s->px(b.h),
                item->CtlID, item->itemState);
        return TRUE;
    }
    case WM_CTLCOLORSTATIC:
    case WM_CTLCOLOREDIT:
        SetTextColor(reinterpret_cast<HDC>(wp), RGB(68,68,68));
        SetBkColor(reinterpret_cast<HDC>(wp), RGB(255,255,255));
        return reinterpret_cast<LRESULT>(s->white);
    case WM_LBUTTONDOWN:
        ReleaseCapture();
        SendMessageW(s->wizard, WM_NCLBUTTONDOWN, HTCAPTION,
                     MAKELPARAM(GET_X_LPARAM(GetMessagePos()), GET_Y_LPARAM(GetMessagePos())));
        return 0;
    case UpdateProgress: {
        std::unique_ptr<Progress> update(reinterpret_cast<Progress*>(lp));
        s->progress = update->percent;
        s->detail = std::move(update->detail);
        RECT region{0, s->px(250), s->px(Width), s->px(320)};
        InvalidateRect(hwnd, &region, FALSE);
        return 0;
    }
    case ShowFailure:
        s->page = Failed;
        s->resizeHere();
        SetFocus(s->control(Close));
        return 0;
#ifdef RHINE_QA
    case SaveFrame:
        s->saveFrame(wp);
        return 0;
#endif
    case WM_COMMAND:
        if (LOWORD(wp) == PathEdit && HIWORD(wp) == EN_CHANGE) {
            s->updateSpace();
            break;
        }
        if (HIWORD(wp) != BN_CLICKED) break;
        switch (LOWORD(wp)) {
        case Close: close(*s); break;
        case Primary:
            if (s->page == Start && fullPath(windowText(s->control(PathEdit))).empty()) {
                s->opened = true;
                s->resizeHere();
                MessageBoxW(s->wizard, L"请选择一个有效的安装文件夹。", L"Rhine M11", MB_OK | MB_ICONEXCLAMATION);
                SetFocus(s->control(PathEdit));
                break;
            }
            if (s->page == Installed) s->launch = true;
            PostMessageW(s->wizard, WM_COMMAND, IDOK, 0);
            break;
        case Secondary:
            PostMessageW(s->wizard, WM_COMMAND, s->page == Confirm ? IDCANCEL : IDOK, 0);
            break;
        case Toggle:
            s->opened = !s->opened;
            s->resizeHere();
            break;
        case Browse: browse(*s); break;
        case DesktopLink: s->desktop = !s->desktop; break;
        case StartLink: s->start = !s->start; break;
        case RunAfter: s->launch = !s->launch; break;
        case KeepData: s->keep = !s->keep; break;
        }
        InvalidateRect(hwnd, nullptr, FALSE);
        return 0;
    }
    return DefWindowProcW(hwnd, msg, wp, lp);
}

LRESULT CALLBACK WizardProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp, UINT_PTR id, DWORD_PTR data) {
    auto& s = *reinterpret_cast<Skin*>(data);
    if (msg == WM_CLOSE || (msg == WM_SYSCOMMAND && (wp & 0xFFF0) == SC_CLOSE)) {
        close(s);
        return 0;
    }
    if (msg == WM_COMMAND && LOWORD(wp) == IDCANCEL && s.inProgress()) {
        close(s);
        return 0;
    }
    if (msg == WM_PRINT || msg == WM_PRINTCLIENT)
        return SendMessageW(s.window, WM_PRINT, wp, lp);
    if (msg == WM_ERASEBKGND) return 1;
    if (msg == WM_PAINT) {
        ValidateRect(hwnd, nullptr);
        return 0;
    }
    if (msg == WM_DPICHANGED && lp && !s.testDpi) {
        auto rect = reinterpret_cast<RECT*>(lp);
        s.dpi = HIWORD(wp);
        s.resize({rect->left, rect->top});
        return 0;
    }
    if (msg == WM_NCDESTROY) {
        RemoveWindowSubclass(hwnd, WizardProc, id);
        auto result = DefSubclassProc(hwnd, msg, wp, lp);
        delete skin;
        skin = nullptr;
        return result;
    }
    return DefSubclassProc(hwnd, msg, wp, lp);
}

LRESULT CALLBACK StockProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp, UINT_PTR, DWORD_PTR) {
    if (msg == WM_WINDOWPOSCHANGING) {
        auto position = reinterpret_cast<WINDOWPOS*>(lp);
        position->flags &= ~SWP_SHOWWINDOW;
    }
    if (msg == WM_PRINT || msg == WM_PRINTCLIENT) return 0;
    return DefSubclassProc(hwnd, msg, wp, lp);
}

BOOL CALLBACK hideStock(HWND window, LPARAM wizard) {
    if (GetParent(window) == reinterpret_cast<HWND>(wizard) && window != skin->window) {
        SetWindowSubclass(window, StockProc, 1, 0);
        SetWindowPos(window, HWND_BOTTOM, 0, 0, 0, 0,
                     SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_HIDEWINDOW);
    }
    return TRUE;
}

} // namespace

NSIS_EXPORT(View) {
    Stack stack{size, top};
    Page page = static_cast<Page>(_wtoi(stack.pop().c_str()));
    auto icon = stack.pop();
    auto version = stack.pop();
    auto path = stack.pop();
    bool fixed = stack.pop() == L"1";
    auto required = stack.pop();
    if (!skin) {
        GdiplusStartupInput startup;
        if (GdiplusStartup(&gdiplus, &startup, nullptr) != Ok) {
            stack.result(false);
            return;
        }
        skin = new Skin(parent);
#ifdef RHINE_QA
        wchar_t overrideDpi[12]{};
        GetEnvironmentVariableW(L"RHINE_QA_DPI", overrideDpi, 12);
        skin->testDpi = _wtoi(overrideDpi);
#endif
        skin->dpi = skin->testDpi ? skin->testDpi : GetDpiForWindow(parent);
        if (!skin->dpi) skin->dpi = 96;
        skin->version = std::move(version);
        skin->required = std::move(required);
        skin->installPath = fullPath(path);
        skin->fixedPath = fixed;
        auto module = GetModuleHandleW(L"RhineSkin.dll");
        WNDCLASSW wc{};
        wc.hInstance = module;
        wc.lpfnWndProc = SurfaceProc;
        wc.hCursor = LoadCursorW(nullptr, IDC_ARROW);
        wc.lpszClassName = SkinClass;
        RegisterClassW(&wc);
        skin->window = CreateWindowExW(WS_EX_CONTROLPARENT, SkinClass, L"Rhine",
                        WS_CHILD | WS_VISIBLE | WS_CLIPCHILDREN, 0,0,0,0, parent, nullptr, module, skin);
        if (!skin->window) {
            delete skin;
            skin = nullptr;
            stack.result(false);
            return;
        }
        skin->logo = std::make_unique<Bitmap>(icon.c_str());
        if (skin->logo->GetLastStatus() != Ok) skin->logo.reset();
        SetWindowLongPtrW(parent, GWL_STYLE, (GetWindowLongPtrW(parent, GWL_STYLE) &
                          ~(WS_CAPTION | WS_THICKFRAME | WS_BORDER | WS_DLGFRAME)) | WS_POPUP | WS_CLIPCHILDREN);
        SetWindowLongPtrW(parent, GWL_EXSTYLE, GetWindowLongPtrW(parent, GWL_EXSTYLE) &
                          ~(WS_EX_DLGMODALFRAME | WS_EX_WINDOWEDGE | WS_EX_CLIENTEDGE));
        SetWindowSubclass(parent, WizardProc, 1, reinterpret_cast<DWORD_PTR>(skin));
        const wchar_t* labels[]{L"关闭", L"立即安装", L"完成", L"安装选项", L"更改位置", L"创建桌面快捷方式",
                               L"添加到开始菜单", L"安装完成后启动", L"保留我的用户数据", L""};
        for (int id = Close; id <= PathEdit; ++id) {
            const bool edit = id == PathEdit;
            auto child = CreateWindowExW(0, edit ? L"EDIT" : L"BUTTON", labels[id - Close],
                            WS_CHILD | WS_TABSTOP | (edit ? ES_AUTOHSCROLL : BS_OWNERDRAW),
                            0,0,0,0,skin->window, reinterpret_cast<HMENU>(id), module, nullptr);
            skin->controls[id - Close] = child;
            if (!edit) SetWindowSubclass(child, ButtonProc, id, reinterpret_cast<DWORD_PTR>(skin));
        }
        SendMessageW(skin->control(PathEdit), EM_SETLIMITTEXT, 1000, 0);
        auto displayed = fullPath(DefaultPath) == path ? std::wstring(DefaultPath) : path;
        SetWindowTextW(skin->control(PathEdit), displayed.c_str());
        progressWindow = skin->window;
    }
    auto& s = *skin;
    s.page = page;
    s.hover = 0;
    if (page == Installing || page == Removing) {
        s.progress = 0;
        s.detail.clear();
        cancelPhase.store(page == Installing ? 0 : 3);
    }
    SetWindowTextW(s.control(Primary), page == Start ? L"立即安装" : page == Confirm ? L"卸载" :
                   page == Installed ? L"打开 Rhine" : L"完成");
    SetWindowTextW(s.control(Secondary), page == Confirm ? L"再想想" : L"完成");
    EnumChildWindows(parent, hideStock, reinterpret_cast<LPARAM>(parent));
    s.resizeHere();
    // Keep the NSIS navigation controls hidden and give Tab a real child HWND.
    SetFocus(s.control(page == Failed || s.inProgress() ? Close : Primary));
    SendMessageW(s.window, WM_CHANGEUISTATE, MAKEWPARAM(UIS_SET, UISF_HIDEFOCUS), 0);
    stack.result(true);
}

NSIS_EXPORT(Choice) {
    Stack stack{size, top};
    if (!skin) return;
    switch (skin->page) {
    case Start:
        stack.push(fullPath(windowText(skin->control(PathEdit))).c_str());
        stack.result(skin->desktop);
        stack.result(skin->start);
        stack.result(skin->launch);
        break;
    case Confirm: stack.result(skin->keep); break;
    case Installed: stack.result(skin->launch); break;
    default: break;
    }
}

NSIS_EXPORT(NormalizePath) {
    Stack stack{size, top};
    stack.push(fullPath(stack.pop()).c_str());
}

NSIS_EXPORT(ProgressFile) {
    Stack stack{size, top};
    int percent = _wtoi(stack.pop().c_str());
    auto detail = stack.pop();
    if (progressWindow) {
        auto update = std::make_unique<Progress>(Progress{percent, std::move(detail)});
        if (PostMessageW(progressWindow, UpdateProgress, 0, reinterpret_cast<LPARAM>(update.get())))
            update.release();
    }
#ifdef RHINE_QA
    wchar_t delay[12]{};
    GetEnvironmentVariableW(L"RHINE_QA_STEP_MS", delay, 12);
    Sleep(std::clamp(_wtoi(delay), 0, 500));
#endif
}

NSIS_EXPORT(AbortView) {
    if (progressWindow) PostMessageW(progressWindow, ShowFailure, 0, 0);
}

NSIS_EXPORT(CheckCancel) {
    Stack stack{size, top};
    bool commit = stack.pop() == L"commit";
    for (;;) {
        int phase = cancelPhase.load();
        if (phase == 2) {
            stack.result(false);
            return;
        }
        if (phase == 1) {
            Sleep(15);
            continue;
        }
        if (commit && phase == 0 && !cancelPhase.compare_exchange_strong(phase, 3)) continue;
        stack.result(true);
        return;
    }
}
