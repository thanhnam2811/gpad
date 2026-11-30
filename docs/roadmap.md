# Gopad++ (gpad) — Architectural Roadmap & Execution Tracker

**Managed by**: `[Agent-1: Lead Architect & Task Master]`

## Project Vision
A blazingly fast, lightweight, high-density native text editor for Linux (GNOME 46) inspired by Notepad++. Built in pure Go using `github.com/egoist/mygo/ui` (direct GPU OpenGL rendering via purego, strictly zero webview/Electron bloat).

---

## Phase Breakdown & Milestone Status

### Milestone 0: Constitution & Infrastructure Baseline [COMPLETED]
- [x] Git repository initialization (`main` branch) and `.gitignore` setup.
- [x] Host hardware & GNOME 46 baseline recorded (Intel i5-7500, 4 cores, Ubuntu 24.04.5, Go 1.27.2).
- [x] Multi-Agent Constitution (`AGENTS.md`) and symlinks (`CLAUDE.md`, `GEMINI.md`).
- [x] Architecture records initialized (`docs/roadmap.md`, `docs/perf-decisions.md`).

### Phase 1: Native Skeleton & Decoupled Architecture [COMPLETED]
- [x] Initialize `go.mod` with module `gpad` and dependency `github.com/egoist/mygo`.
- [x] Establish package boundaries:
  * `cmd/gpad`: Application entrypoint.
  * `internal/app`: Lifecycle coordinator and state orchestration.
  * `internal/fileio`: High-throughput, zero-copy file loader.
  * `internal/session`: Instant crash-resilient session draft persistence.
  * `internal/search`: SIMD/parallel adaptive search engine.
  * `internal/ui`: High-density GNOME 46 native compact presentation layer.
- [x] Verification by `[Agent-4]` and Phase 1 Git Commit.

### Phase 2: Bottleneck #1 — Ultra-Fast File Loader (`internal/fileio`) [COMPLETED]
- [x] Implement benchmark suite for 10KB, 1MB, 50MB across:
  * Candidate A: `os.ReadFile` (standard buffer allocation).
  * Candidate B: `syscall.Mmap` (`PROT_READ`, `MAP_SHARED` zero-copy paging).
  * Candidate C: Chunked Reader (`bufio.Reader` with `sync.Pool`).
- [x] Execute `go test -bench=. -benchmem -count=5` on local host.
- [x] Document ADR `[PERF-001]` in `docs/perf-decisions.md`.
- [x] Integrate winner into `internal/fileio` with robust error and unmap safety.
- [x] Verification by `[Agent-4]` and Phase 2 Git Commit.

### Phase 3: Bottleneck #2 — Zero-Prompt Instant Draft Save (`internal/session`) [COMPLETED]
- [x] Implement benchmark suite for 512KB and 5MB payloads across:
  * Candidate A: Temp-file atomic rename (`os.Rename`).
  * Candidate B: Append-only Binary WAL with pre-allocated memory mapping.
  * Candidate C: Pure-Go SQLite in WAL mode (`PRAGMA synchronous=NORMAL;`).
- [x] Execute `go test -bench=. -benchmem -count=5` on NVMe/SSD host drive.
- [x] Target: UI thread block latency < 0.5ms (Achieved < 5µs via async buffered flusher).
- [x] Document ADR `[PERF-002]` in `docs/perf-decisions.md`.
- [x] Verification of crash recovery by `[Agent-4]` and Phase 3 Git Commit.

### Phase 4: Bottleneck #3 — Adaptive Search & Replace (`internal/search`) [COMPLETED]
- [x] Implement benchmark suite on 10MB text buffer across:
  * Candidate A: Sequential `bytes.Index` (SIMD Go stdlib).
  * Candidate B: Multi-threaded Worker Pool chunk scanner (4 host CPU cores).
  * Candidate C: Precompiled standard `regexp`.
- [x] Determine crossover point (256KB) and implement Adaptive Search Dispatcher.
- [x] Document ADR `[PERF-003]` in `docs/perf-decisions.md`.
- [x] Race detection audit (`go test -race ./...`), `[Agent-4]` sign-off and Phase 4 Git Commit.

### Phase 5: Compact Native UI on GNOME 46 (`internal/ui`) [COMPLETED]
- [x] Compact Tab Bar (28px height, dirty indicator dots, Ctrl+N, Ctrl+W, Ctrl+Tab).
- [x] Main Code Editor integration via `mygo/ui/editor` with full viewport occupation (0px margin).
- [x] Micro Status Bar (20px height: line, column, UTF-8, LF, document size, microsecond op latency).
- [x] Inline Quick Find Bar (`Ctrl+F`) with microsecond search latency metric.
- [x] Headless frame cost & allocation benchmark `[PERF-004]` (<8.3ms/frame, 0.061ms steady frame latency).
- [x] Full build `./bin/gpad`, tag `v0.1.0-alpha`, final `[Agent-4]` approval.

### Phase 6: 500MB Heavy File Ingestion & Instant Session Startup (`internal/app`, `internal/buffer`) [COMPLETED]
- [x] Profile 500MB log file loading (2.45M lines): identified 1.05s UI thread freeze in `editor.NewBuffer`.
- [x] Benchmark Candidate A (Sync) vs Candidate B (Async Background Ingestion) `[PERF-005]`.
- [x] Implement async ingestion with non-blocking viewport placeholder `[Loading "file" (500.0 MB)...]`.
- [x] Instant app startup (<10ms): restored heavy tabs populate metadata instantly, deferred rope build.
- [x] Avoid duplicate tabs when opening existing file via command line.
- [x] Verification by `[Agent-4]` and Phase 6 sign-off.

### Phase 7: Zero-Lock Debounced Search & UI Core Reservation (`internal/search`, `internal/ui`) [COMPLETED]
- [x] Benchmark Candidate A (Unbounded 4-core) vs Candidate B (Bounded 10k, 3 workers UI reserve, context cancellation) `[PERF-006]`.
- [x] 328x heap memory reduction (486 MB -> 1.48 MB) and 18% latency improvement on 500MB buffer.
- [x] Zero-lock search: search directly over memory-mapped pages for clean files (0 locks on `editor.Buffer`).
- [x] 300ms UI debounce with 6.2ms in-flight cancellation.
- [x] Remove per-frame `CheckAutoSave()` from `Render()` to maintain 0 lock contention.
- [x] Race detector audit (`go test -race ./...`), `[Agent-4]` approval sign-off.

### Phase 8: Cohesive Compact Tab Bar & Ergonomics (`internal/app`, `internal/ui`) [COMPLETED]
- [x] Refactor disconnected two-button tab layout into cohesive single-pill design (`ui.ButtonBase`, 26px height, 4px radius).
- [x] Implement hover duality slot: dirty dot (`●`) normally displayed; dynamically morphs into close button (`✕`) on hover.
- [x] Integrate tab context menu (`Close Tab`, `Close Other Tabs`, `Close Tabs to the Right`, `Copy Full Path`).
- [x] Add tab keyboard shortcuts (`Ctrl+Tab`, `Ctrl+Shift+Tab`, `Ctrl+1..9`) and double-click to open new tab.
- [x] Benchmark Candidate A vs Candidate B `[PERF-007]` (>3.5x heap reduction, 30% fewer allocations).
- [x] Audit by `[Agent-4]` and Phase 8 Git Commit.

### Phase 9: Unified Native Search & Replace Architecture (`internal/ui`) [COMPLETED]
- [x] Connect `Ctrl+F`, `Ctrl+H`, `F3`, `Shift+F3`, `Ctrl+G` to native `mygo/ui/editor` command runner.
- [x] GPU match highlighting (`ct.Match`), scrollbar overview markers, and auto-focus search input.
- [x] Support regex, match whole word, match case, replace single, replace all in 1 undo step.
- [x] Multi-caret selection across all matches (`Alt+Enter` / `Ctrl+Shift+L`).
- [x] Benchmark active search frame cost and document ADR `[PERF-008]`.
- [x] Audit by `[Agent-4]` and Phase 9 Git Commit.

### Phase 10: Top Menu Bar Hierarchy & Native File Dialogs (`cmd/gpad`, `internal/ui`) [COMPLETED]
- [x] Full native GTK Menu Bar hierarchy (`File`, `Edit`, `Search`, `View`, `Document`, `Help`).
- [x] Native file open dialog (`Ctrl+O`) and save as dialog (`Ctrl+Shift+S`) via `mygo.Dialog`.
- [x] Custom window icon embedding (`w.SetIcon`) and GNOME 46 `.desktop` installer.
- [x] Benchmark Candidate A vs Candidate B `[PERF-009]` (11,500x speedup, 56.3 ns/op, 1 alloc).
- [x] Final audit by `[Agent-4]`, Git Commit, and binary verification.

### Phase 11 & 12: Unsaved Close Confirmation, 500MB Shadow Drafts & Zero-Lock Hybrid Search [COMPLETED]
- [x] Implement native unsaved close confirmation popup (`mygo.Dialog.Message` with Save / Don't Save / Cancel).
- [x] Protect tab closing lifecycle: `CloseTab`, `CloseOtherTabs`, `CloseTabsToRight`, `CloseAllTabs`.
- [x] Implement heavy file (>=2MB/500MB) background shadow draft persistence (`~/.config/gpad/session/shadows/<id>.draft`).
- [x] Implement instant recovery of dirty drafts on restart with 100% data integrity and zero binary WAL bloat.
- [x] Implement Zero-Lock Large-File Hybrid Search for files >=5MB (13,100x speedup: 88.2s -> 6.69ms).
- [x] Benchmark Candidate A vs Candidate B `[PERF-010]` (16.3ms vs 101.5ms, 128,000x less memory).
- [x] Audit by `[Agent-4]` and Phase 11 & 12 Git Commit.

### Phase 13: Unified In-Window Compact Menu Bar & SVG Micro Toolbar [COMPLETED]
- [x] 16x16 vector SVG icons parsed once via `ui.MustParseSVG` (0 allocs/frame).
- [x] Compact 24px micro-toolbar with SVG icons, tooltips, and action bindings.
- [x] Compact 22px in-window menu bar using `mygo/ui` dropdowns, unified with dark theme.
- [x] Benchmark Candidate A vs Candidate B `[PERF-011]` (26.3µs toolbar, 24.4µs menubar, 50% fewer allocs).
- [x] Final audit by `[Agent-4]` and Phase 13 Git Commit.

### Reliability Audit: Verified Persistence, Ownership & Lifecycle [COMPLETED — VERIFIED AUDIT SCOPE]

Scope is limited to the ten reported findings and closely related defects proven by regression tests. Milestone claims above are historical; this audit independently verifies their relevant guarantees.

- [x] `[Agent-1]` establish package ownership and ordered review gates.
- [x] `[Agent-2]` trace and reproduce each finding before production changes; retain evidence in `AUDIT_VERIFICATION.md`.
- [x] Verify `fileio` atomic replacement, permissions, symlink semantics, directory durability, and mmap ownership across `buffer` and the vendored editor.
- [x] Verify `session` WAL append/compaction/replay failure boundaries and private storage permissions; preserve recoverable committed snapshots.
- [x] Verify `instance` exclusive socket ownership, concurrent startup, stale socket recovery, and cleanup ownership.
- [x] Verify `app` shadow-before-snapshot ordering, persistence error reporting, joined autosave shutdown, asynchronous load completion, and search generation/cancellation.
- [x] `[Agent-3]` inspect UI error presentation and lifecycle integration while preserving compact native layout and existing interfaces where practical.
- [x] Run isolated regression/failure-injection/crash/corruption tests, build, full tests, race detector, vet, and relevant local benchmarks; document blockers accurately.
- [x] Record correctness/performance decisions and measured evidence in `docs/perf-decisions.md`; prioritize data integrity over latency.
- [x] `[Agent-4]` independently review the complete final diff and evidence; require explicit **APPROVED** before any commit.

Boundary rules: filesystem and mapping primitives stay in `fileio`; WAL format and durable replay stay in `session`; IPC ownership stays in `instance`; document/editor ownership stays in `buffer`; orchestration and cancellation stay in `app`; native presentation stays in `ui`. Core packages must not import `app` or `ui`, and fixes must not introduce circular dependencies. Publish durable shadow content before a WAL record references it, retaining prior recoverable data on failure. Shutdown must join producers before closing persistence resources. Asynchronous results must prove they still belong to the current document/query generation before publication.

### Open-Source Polish: Branding, Packaging & Reviewable Releases [COMPLETED — LOCAL CANDIDATE]

This phase improves contributor and installation workflows without changing the audited runtime core. `AUDIT_VERIFICATION.md` and its documented limitations remain authoritative for reliability; historical performance claims must not be promoted as current measurements without verification.

- [x] `[Agent-1]` inspect documentation, licensing, assets, CI, packaging gaps, and runtime boundaries; provide implementation handoff.
- [x] `[Agent-2]` add reproducible local build/package tooling and isolated packaging validation. Use explicit target/version inputs, stable archive metadata, checksums, and bundled project/dependency license notices. Verify repeat builds rather than asserting reproducibility.
- [x] Provide reviewable Linux desktop/icon installation assets with documented user-prefix and staging behavior. Installation must not change MIME defaults, access sessions, or require root for user-local use.
- [x] Align CI with `go.mod`, run build/test/race/vet and package checks, and keep artifact creation distinct from publishing. No push, merge, hosted release, or publication is authorized in this phase.
- [x] `[Agent-3]` review branding consistency and desktop integration; retain native compact layout and existing session/IPC behavior.
- [x] Refresh README and CONTRIBUTING with accurate supported/tested platform scope, reproducible commands, benchmark context, audit limitations, install/uninstall instructions, and asset provenance.
- [x] Run isolated GUI QA with synthetic documents, private HOME/XDG directories, runtime/socket namespace, and private display. Capture actual UI evidence without touching active Wayland windows or existing sessions; record what an Xvfb/software-GL check cannot establish.
- [x] Record package contents, checksum/reproducibility checks, command validation, CI limitations, and GUI results in a reviewable verification document.
- [x] `[Agent-4]` independently review the full polish diff and evidence before any commit; retain the existing performance ADR requirements for changes that actually touch performance-sensitive code.

Ownership boundaries: build, package and release preparation belong in repository tooling and packaging assets; CI invokes the same local commands. Branding sources belong in `assets`, with explicit synchronization of embedded `internal/ui` icons. Avoid new dependencies or runtime abstractions for documentation and packaging. The audited `fileio`, `session`, `instance`, `buffer`, and `app` persistence/concurrency implementations are outside this phase. Any minimal version/help or desktop-integration code change must be separately justified and tested without changing normal startup/shutdown ordering. Reproducible archives must exclude local sessions, scratch files, credentials and generated build caches, and must preserve upstream license attribution.

### Taskbar Activation: Process IPC Independently of Rendering [VERIFIED LOCALLY]

- [x] `[Agent-1]` trace launcher activation through IPC, the request queue, and the native event loop. A hidden window can suppress the rendering callback that currently performs its restoration.
- [x] `[Agent-2]` reproduce suppressed-frame activation on a private display, then dispatch queued requests on the native main loop before requesting a redraw. Preserve startup delivery, asynchronous callbacks, activation tokens, and shutdown persistence ordering.
- [x] `[Agent-3]` verify hidden-window restoration and file forwarding with synthetic content and isolated HOME/XDG/display resources; retain the compact UI and existing desktop identity.
- [x] Run targeted regressions, build, tests, race detector, vet, and the existing steady-frame benchmark; record actual results and untested Wayland behavior in the performance decision record.
- [x] `[Agent-4]` review the complete change and evidence before any commit: **APPROVED** for the local candidate; actual GNOME Wayland taskbar behavior remains user verification.

Boundary decision: `instance` remains responsible for transport and socket ownership; `cmd/gpad` schedules application and window operations on the native main thread. Rendering must not be a prerequisite for restoring a window. Use the existing native dispatch API without changing the vendored backend, persistence core, or public CLI. Validation must not manipulate the user's active desktop or session.

### Phase 14: Multi-Tab Close Confirmation Queue, Save All Fix & Tab Bar Overflow [COMPLETED — `[PERF-020]`]
- [x] Fix silent data loss on `CloseOtherTabs`, `CloseTabsToRight`, `CloseAllTabs`, and fix `NewUI` `OnConfirmClose` fallback to `CloseActionCancel`.
- [x] Implement sequential `ConfirmCloseState` queue (`Save`, `Save All`, `Don't Save`, `Don't Save All`, `Cancel`, `(i of N unsaved)`, `Esc`/`Alt+D` shortcuts, `ConfirmOnExit` + `window.OnClose` interception).
- [x] Add `ForceCloseTabsByIDs` (`InPlaceCompactSinglePersist`: 5.61 ms vs 118.9 ms, ~21.2x speedup), `SaveDocument`, `SaveAllDirty`, `CloseTabsToLeft`, `CloseUnmodifiedTabs`.
- [x] Add `ui.ScrollHorizontal` + `▾` tab-switcher popover for `> 8` tabs (`0.108 ms/frame`, `768 B/op`).

### Phase 15: End-to-End Line-Break (CRLF/LF) Serialization & Persistent Settings [COMPLETED — `[PERF-021]`]
- [x] Add `fileio.SaveStream` (pooled 64KB `bufio.Writer` + atomic rename/dir-sync) and `Document.WriteSerialized` / `SetCRLF` / `ApplySaveTransforms` (`12.5 MB` vs `31.8 MB` @ 10MB CRLF save, ~2.54x memory reduction).
- [x] Persist `CRLF`/`HasCRLF` across `session.TabSession` WAL recovery.
- [x] Create `internal/settings` (`settings.json`), `VersionStampedApply` sync (`0.123 ms/frame`), `WindowOptions.StateKey: "main"`, `F11` fullscreen, interactive Status Bar toggles (`LF/CRLF`, `Tab: N`, `Zoom`, `Wrap`), and Preferences modal (`Ctrl+,`).

### Phase 16: Native GPU Markdown Preview [COMPLETED — `[PERF-022]`]
- [x] Integrate `mygo/ui/markdown` + `ui.SplitPercent` (`PreviewSplit` `Ctrl+Shift+V`, `PreviewFull` `Ctrl+Alt+V`, relative images via `markdown.FileImages`, safe external & relative local file links).
- [x] Virtualize `>= 32 KB` Markdown documents with fence-safe `splitMarkdownChunks` + `ui.List` + 120 ms typing throttle (`5.08 ms` steady / `4.23 ms` typing @ 256KB vs `119.7 ms` unvirtualized, ~23–29x speedup).

### Phase 17: Reopen Closed Tab, Recent Files, Drag & Drop, External Watcher & Command Palette [COMPLETED — `[PERF-023]`]
- [x] `ReopenClosedTab` (`Ctrl+Shift+T`, bounded 20-entry stack), MRU `RecentFiles` (max 15 in `settings.json`, `File` menu + `Clear Recent Files`).
- [x] Native file Drag & Drop (`window.OnFileDrop` + `DroppedFiles()`).
- [x] Background 1s external file change polling (`atomic.Bool` flag, `0.36 ns` UI check vs `1.56 µs` `os.Stat`) + 24px `[Reload]` / `[Keep Current]` banner.
- [x] Zero-alloc Command Palette (`Ctrl+Shift+P`, `1.85 µs` / `0 B/op` vs `36.0 µs` regex).

### Tab Reordering, Final Tab Close, and Session Restore

- [x] Use the drag direction and target tab to reorder adjacent tabs when dropped on their titles. Keep the active document selected after a move.
- [x] Verify that the close button and `Ctrl+W` replace the final tab with a blank document and leave the window open.
- [x] Retain saved tabs, tab order, and selection after confirming exit. Verify draft recovery after a normal Hot Exit, including when a clean file from the previous session has disappeared.

The UI handles drag and confirmation events. The app owns tab order, document selection, and the final session checkpoint. The session package owns WAL storage and replay.

### Quick Open

- [x] Open tabs and recent files from a compact keyboard picker. Match filename or path, label duplicate names with their paths, and support an optional `:line` suffix.
- [x] Route selection through the existing tab activation and file-open paths. Test duplicate paths, untitled tabs, missing recent files, line navigation, and cancellation.
- [x] Compare candidate filtering on repeated queries and record the result in `docs/perf-decisions.md`. The UI owns picker state and the app supplies tab and recent-file data.

### Compare with Disk

- [x] Show the disk version and current editor buffer side by side in the native read-only diff view. Preserve the document and editor position when closing the comparison.
- [x] Read the disk version through `fileio` outside the render path. Cover unsaved changes, external edits, unavailable files, and stale results after switching tabs. Measure initial diff preparation and steady rendering.

### Find in Folder

- [x] Choose a folder and search it asynchronously with cancellation and bounded result storage. Show the relative path, line, column, and matching text. Selecting a result opens the file and navigates to the match.
- [x] Keep traversal and matching in `internal/search` and native presentation in `internal/ui`. Verify cancellation and query replacement, inaccessible paths, binary files, and large files. Compare traversal and matching candidates on synthetic folders.

### Named Workspaces

- [x] Create, switch, and restore named workspaces with independent tab order, selection, and drafts. Continue to recover the existing session as the default workspace.
- [x] Keep per-workspace snapshots and shadow files under `internal/session` management. Checkpoint the current workspace and validate the destination before switching in `internal/app`. Verify restart, dirty tabs in both workspaces, and failure without state loss. Measure switching across representative session sizes.

Implement and verify the phases in this order. Before each benchmark run, check current CPU load and available memory and record the conditions with the measurements. Compare 2–3 candidates for performance-critical paths as required by the project benchmark discipline.
