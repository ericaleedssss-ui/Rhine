# AGENTS.md

## 当前交接点

先阅读仓库根目录的 `ARCHITECTURE.md` 和 `AGENTS.md`。若本地有未跟踪的 `SESSION-HANDOFF.md`，也可读取作为历史背景；它不是构建依赖。用户已于 2026-11-16 明确结束详情播放页修改；等待下一项明确任务，不自动继续调整该页。

## Tests

Only write a test for behaviour that can actually break. If the code under test could change without the test noticing, or the test would fail on a harmless rewording, don't write it.

**Write tests for:**

- What input does: clicks, keys, drags, gestures and scrolling, and the state or effect they lead to (seeking when the progress bar is let go, Space after opening Now Playing, back and forward, flinging the cover, liking a song, leaving a radio).
- Logic that doesn't need a view: parsing lyrics, formatting times and counts, the player's queue, seeking, fading and cache, decoding streams and images.
- A regression you just fixed. Say in the test's comment what went wrong.
- Frame budgets, in `perf_test.go`, so idle views don't start asking for frames they don't need.

**Don't write tests that:**

- Check that a list of labels shows on screen. That repeats the view code and breaks whenever the wording changes.
- Check default settings or the order of rows in a form.
- Test MyGo itself, for example that `AnimateTo` or a spring moves from 0 to 1.
- Depend on the wall clock. `ui.NewTester` starts its clock at the current time, so anything with a phase taken from the clock passes or fails depending on when the test runs. Also, `FramePending` ignores frames waiting on `After` or `Painter.After`.

**How:**

- Build views with `ui.NewTester` and set up the app with `newTestApp` (in `internal/app/helpers_test.go`). Find elements by their accessibility label, then `Click`, `RightClick`, `Press`/`Move`/`Release` or `Key`, and check the app's state afterwards.
- Swap out the network and the clipboard through package variables such as `likeSong` and `copyText`, and restore the real one with `defer`.
- Live tests that call NetEase skip unless `LIVE` is set.
- Look at visuals instead of asserting on them. The `NM_FRAMES` tests save PNGs into that directory and skip when it isn't set. Check pixels only for coverage, such as whether a layer still covers the window.
- Start each test with a one-sentence comment saying the behaviour it checks, in the style of the code.
- Run the touched packages and directly affected behaviour tests before committing. Use `-count=5` for newly added UI tests only; do not retry a flaky test in place of fixing it. Record any known baseline failure separately.

## Build and ownership

From this application directory, use Go matching `release.mod` and set `GOWORK=off`, `CGO_ENABLED=0` for the Windows release configuration. Leave `LIVE` unset. Examples (PowerShell):

```powershell
go test '-modfile=release.mod' '-tags=mygo_noinspector' ./internal/app -run '<directly affected tests>'
# Final integration pass, not after every edit:
go test '-modfile=release.mod' '-tags=mygo_noinspector' ./... -count=1 -timeout 120s
go build '-modfile=release.mod' '-tags=mygo_noinspector' ./...
```

- Start with the owning package or feature files listed in the architecture map. Use feature methods/commands and avoid writing another feature's fields.
- Keep feature I/O out of the paint path; apply background results through `app.post`. Check the relevant lifetime (account, view, task or playback selection) before applying a response.
- Use temp directories and fakes for persistence, network, capture and playback effects. Preserve existing file formats, permissions, and migration rules unless the task explicitly changes them.
- Reuse the existing dialog, paint and motion primitives; keep idle views idle. Treat current timing, easing, rendering, refresh rates and interaction as contracts, not incidental details. Don't run an installed build against the user's live profile just to verify an internal refactor.
- For a whole-app test on Windows, use temporary `APPDATA`, `LOCALAPPDATA` and `USERPROFILE` for the test process; resolve and reuse the existing `GOCACHE` and `GOMODCACHE` before changing those variables. Clean only the verified temporary test profile afterward.
