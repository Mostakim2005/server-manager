# Product Intent & Feature Map (`PRODUCT.md`)
Permanent source of truth for `Server Manager`, a single Go Web GUI, Windows System Tray, and `--json` CLI hub for discovering, explaining, starting, stopping, and adding local project servers. *(Implementation code anchors live in `docs/ARCHITECTURE.md`.)*

## 1. Core Vision & User Experience Intent
* **What This App Does:** Automatically scans local project folders and `ecosystem-registry.json` for `.bat`, `.cmd`, `.ps1`, and registered service launchers, explains in plain English what each script and port does (both statically and via local `CLIProxyAPI` AI), detects port conflicts, and lets you start, stop, view logs, group stacks, toggle Windows Startup, and add future projects from one Web UI, System Tray, or CLI.
* **How It Must Feel to Use:** Instant launch from a custom-icon Desktop shortcut or System Tray (a sub-20 MB Go binary), crisp Light/Dark Material 3 tonal UI with WCAG AA contrast, zero cluttered build-script noise by default, and reliable process-tree Stop controls even for servers started outside the app.

## 2. Active Features (Do Not Break)

### Multi-Root Launcher Discovery
* **User Intention:** Surface real web GUI and local service launchers immediately without drowning the user in `node_modules`, `gradlew.bat`, or `local-ci.ps1` files, and never hang crawling huge media trees.
* **Visual / UI Behavior:** The dashboard shows service cards with category chips, detected ports (including YAML-configured ports such as `SillyTavern`), and live status (`Running`, `Running (External)`, `Stopped`). Clicking `Start & Web UI ↗` on a stopped service auto-starts it before opening the UI, and a `Show Utility/Build Scripts` toggle reveals filtered noise.
* **Verified By:** `internal/discovery/scanner_test.go :: TestScanDiscoveryPairingAndConflicts`, `internal/discovery/scanner_test.go :: TestUtilityHelpersAndCamelCaseRegistryMatching`

### Service Icons & Smart Script Grouping
* **User Intention:** Keep cards neat and immediately recognizable without modifying external repo `.bat`/`.ps1` files, breaking existing Stack Presets or Startup `.lnk` IDs, or grabbing non-icon media images (`catalog/attachments`, character portraits).
* **Visual / UI Behavior:** Every card shows a `38×38` rounded icon tile (and `42×42` in the Options drawer header), falling back to a tinted letter monogram. Multi-script apps (`AV Manager`, `SillyTavern`, `DeepTutor`, `GPT MoE 3D Explainer`) merge into one card with a `Script:` dropdown marking `● Running` / `● Active` / `★ Startup`, defaulting to working server launchers and flagging Electron wrappers that are missing `node_modules`. Options adds custom icon path/URL overrides and `Split to Separate Card` / `Re-join Project Group` / `Group Together` controls.
* **Verified By:** `internal/icons/icons_test.go :: TestResolveLocalProjectIconSkipsNoiseImages`, `internal/discovery/scanner_test.go :: TestSmartProjectGroupingAndWrapperDeduplication`

### Process-Tree Supervision & Live Logs
* **User Intention:** Stopping a `.bat` server must reliably terminate the entire spawned tree (`cmd.exe -> python.exe / uvicorn / node.exe`) without leaving zombie port listeners, headless `server-manager start` calls must survive CLI exit even when the tray daemon is offline, and live output must be visible without separate terminal windows.
* **Visual / UI Behavior:** Each card has `Start` / `Stop` / `Restart` / `Open UI` / `Logs` / `Options`. The log drawer tails colour-formatted lines in real time with `Copy Command` and `Open Folder` quick actions. When the daemon is offline, `server-manager start <id>` launches the service detached (`LaunchDetached`) with log redirection to `%LOCALAPPDATA%\ServerManager\logs\`.
* **Verified By:** `internal/supervisor/manager_test.go :: TestStartStopAndLogsLifecycle`, `internal/supervisor/manager_test.go :: TestLaunchDetachedWritesLogAndReturnsPID`

### Options Drawer Script Viewer & AI Report
* **User Intention:** Understand at a glance what a script runs, which ports and URLs it touches, what it depends on, and any risks before clicking Start — auto-starting `CLIProxyAPI` silently if `127.0.0.1:8317` is offline.
* **Visual / UI Behavior:** The inspector drawer shows Overview, AI Report (auto-loaded with cached fallback and a Refresh button), line-numbered read-only Script Source tabs for both the start and paired stop script, and a per-service note field.
* **Verified By:** `internal/aiproxy/client_test.go :: TestGenerateReportWith429Fallback`

### AI-Assisted Project Addition
* **User Intention:** Adding future web GUIs or local scripts must take seconds without hand-writing JSON or hunting down ports manually.
* **Visual / UI Behavior:** The `+ Add Project` modal accepts a folder or script path with an optional `Analyze with AI` button, then populates name, command, stop command, working directory, port, URL, autostart, and summary for one-click saving.
* **Verified By:** `go test ./internal/aiproxy/...` *(the analyzer package is covered end-to-end by that suite; `AnalyzeProjectFolder` itself has no dedicated test yet, so add one before changing its prompt schema)*

### Port Conflict & Registry Audit
* **User Intention:** Prevent confusing collisions (for example two services binding `:8000`) and keep ports aligned with `ecosystem-registry.json` without false warnings on split backend/frontend launchers such as `DeepTutor` (`:8001` API plus `:3782` Web UI).
* **Visual / UI Behavior:** Amber and red warning badges on conflicting cards, plus a compact `Conflicts & Registry` summary banner and drawer.
* **Verified By:** `internal/discovery/scanner_test.go :: TestMultiEndpointRegistryPortsAndIdempotentConflicts`

### Stack Presets, System Tray Controls, Desktop Shortcut & CLI
* **User Intention:** Launch and control every service from the Windows System Tray or Desktop in one click—without opening a browser tab or Task Manager—create or reorder grouped Stack Presets (for example *DeepTutor + Paradee TTS*) with deterministic Start (forward) and Stop (reverse) order, or drive everything from scripts and agents via `--json` CLI.
* **Visual / UI Behavior:** The header bar carries Stack Preset quick chips with live `active/total` badges, `Start`, `Stop`, `Edit`, and `✕` actions opening an ordered checklist modal, plus a Light/Dark/System theme toggle. Right-clicking the Windows System Tray icon shows live **Running Services (N)** (1-click `Stop <service>` and `Stop All`), **All Services (N)** (`Start` / `Stop` + `Start All` / `Stop All`), and **Start with Windows** submenus alongside Desktop shortcut and self-startup actions.
* **Verified By:** `internal/cli/cli_test.go :: TestCLIHelpAndHealthJSON`, `internal/server/server_test.go :: TestDaemonSecurityAndStateEndpoints`, `internal/server/server_test.go :: TestBuildTrayMenuItemsFilteringAndState`, `internal/branding/logo_test.go :: TestPNGAndICOGen`

### Live Web UI Hot-Reload & Dev Shortcut
* **User Intention:** Edit Web UI HTML/CSS/JS with zero `.exe` rebuilds and without killing running child servers, launch the latest Go backend from source in one Desktop click, and jump to a normal browser tab from the topbar.
* **Visual / UI Behavior:** The topbar shows a green `Hot-Reload On · Browser ↗` pill while live disk serving is active. Saving any file in `internal/webui/static` reloads open tabs while preserving the active search, filter, and drawer state.
* **Verified By:** `internal/server/server_test.go :: TestDaemonSecurityAndStateEndpoints`, `internal/webui/embed_test.go :: TestEmbeddedStaticAssets`

### Windows Startup & Task Manager Audit
* **User Intention:** Turn Windows Startup on or off for any discovered, custom, or registry service (plus Server Manager itself) from the dashboard, tray submenu, or CLI, without flashing console windows at login and without losing sync with existing shortcuts such as `CLIProxyAPI.lnk`.
* **Visual / UI Behavior:** Cards show an `Autostart` badge or an amber `Startup (Task Mgr Off)` warning. A `Startup` filter tab lists autostart services, the Options drawer has a `Run automatically on Windows Startup` toggle plus a `Re-enable in Windows` button, the tray provides a `Start with Windows` submenu, and Settings offers a self-startup toggle and `Open Startup Folder`.
* **Verified By:** `internal/startup/startup_test.go :: TestFindHiddenVBSAndStartupLifecycle`, `internal/startup/startup_test.go :: TestParseStartupApprovedBytes`, `internal/startup/startup_windows_test.go :: TestWindowsRealShortcutRoundTripInTempDir`

## 3. Planned Features & Wishlist

### Scheduled Health Checks & Autostart Profiles
* **User Intention:** Optional periodic health checks and automatic crash-recovery restarts when a pinned background daemon exits mid-session. Named autostart profiles would complement Windows Startup `.lnk` entries so one login profile can start a chosen subset of stacks.
