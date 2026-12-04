# Architectural Decisions, Waivers & Landmines (`DECISIONS_AND_TRAPS.md`)
Records locked design choices for `Server Manager`, rejected approaches, and non-obvious Windows engineering landmines. *(1-line trap pointers live in root `AGENTS.md`; implementation anchors live in `docs/ARCHITECTURE.md`.)*

## 1. Architectural Decisions, Pivots & Waivers

### Go Single Binary Over Python Venv
* **Decision Maker:** Human
* **Rejected / Waived:** Python local web server — requires `.venv` resolution from a Desktop shortcut and lacks zero-dependency native Win32 tray and Job Object bindings.
* **Chosen:** Go 1.24+ backend (`ServerManager.exe` with `-H=windowsgui`, plus `server-manager.exe` CLI) embedding a lightweight Material 3 HTML/CSS/ES-module frontend via `//go:embed`.
* **Code Anchors:**
  * `cmd/ServerManager/main.go :: main`
  * `internal/webui/embed.go :: FileServer`

```mermaid
flowchart LR
    classDef failedNode fill:#b91c1c,stroke:#7f1d1d,color:#ffffff
    classDef activeNode fill:#15803d,stroke:#14532d,color:#ffffff

    subgraph Failed["Python / Node Wrapper (Rejected)"]
        A1["Desktop Shortcut"]:::failedNode -->|"depends on venv / PATH"| A2["Slow boot and fragile child kills"]:::failedNode
    end

    subgraph Active["Pure-Go Single Binary (Chosen)"]
        B1["ServerManager.exe (-H=windowsgui)"]:::activeNode -->|"embedded Web UI + Win32 Job Objects"| B2["Instant tray and reliable start/stop"]:::activeNode
    end

    subgraph Legend["Legend (Color Guide)"]
        L1["Red = Rejected Approach"]:::failedNode
        L2["Green = Active Architecture"]:::activeNode
    end
```

### Auto-Start CLIProxyAPI & Cache Reports
* **Decision Maker:** Human
* **Rejected / Waived:** Hardcoding one model name and failing immediately whenever `127.0.0.1:8317` is not already running.
* **Chosen:** Probe the port, launch `~/.cli-proxy-api/start-cliproxy-hidden.vbs` on demand when enabled, query `/v1/models`, rotate across candidate models on `429` cooldowns, and cache AI reports by script SHA-256 in `ai-cache.json`.
* **Code Anchors:**
  * `internal/aiproxy/client.go :: EnsureRunning`
  * `internal/aiproxy/client.go :: GenerateReport`

### Windows Startup Folder `.lnk` & Hidden Runner
* **Decision Maker:** Human
* **Rejected / Waived:** `emersion/go-autostart` (pulls external COM wrappers without native `WorkingDirectory` or hidden-window fields) and Registry `HKCU\...\Run` keys (invisible in the Windows Startup folder and missing working-directory metadata).
* **Chosen:** Extend `internal/startup` over Windows Startup-folder `.lnk` files, preferring an existing `*-hidden.vbs` launcher or `ServerManager.exe --launch-service <id>` (with `-H=windowsgui` and `CREATE_NO_WINDOW`), paired with `StartupApproved\StartupFolder` audit via `golang.org/x/sys/windows/registry`.
* **Code Anchors:**
  * `internal/startup/startup.go :: SetServiceEnabled`
  * `internal/startup/startup.go :: SetSelfEnabled`
  * `internal/supervisor/manager.go :: LaunchDetached`

```mermaid
flowchart LR
    classDef failedNode fill:#b91c1c,stroke:#7f1d1d,color:#ffffff
    classDef activeNode fill:#15803d,stroke:#14532d,color:#ffffff

    subgraph Rejected["Direct .bat .lnk or External Wrapper (Rejected)"]
        F1["Startup .lnk -> cmd.exe / .bat"]:::failedNode -->|"flashes console / misses WorkDir"| F2["Noisy login and orphaned shortcuts"]:::failedNode
    end

    subgraph Active["Native .lnk + Hidden Runner (Chosen)"]
        A1["Startup .lnk -> ServerManager.exe --launch-service"]:::activeNode -->|"detached CREATE_NO_WINDOW + StartupApproved sync"| A2["Silent boot and Task Manager parity"]:::activeNode
    end

    subgraph Legend["Legend (Color Guide)"]
        L1["Red = Rejected Approach"]:::failedNode
        L2["Green = Active Architecture"]:::activeNode
    end
```

### Multi-Source Service Icons & Non-Destructive Grouping
* **Decision Maker:** Human
* **Rejected / Waived:** Rewriting external project `.bat` files into merged scripts, grouping strictly by top-level folder, or scanning arbitrary `.png`/`.jpg` files for icons.
* **Chosen:** Non-destructive `discovery.applyGroupingAndDeduplication` grouping by shared ports, compatible working directory, Electron wrapper pairing, or command signature, persisted through `PreferredScripts`, `UngroupedIDs`, and `ManualGroups`, plus strict filename-targeted icon discovery, `.exe` extraction, cached favicon probes, custom overrides, and monograms.
* **Code Anchors:**
  * `internal/discovery/grouping.go :: applyGroupingAndDeduplication`
  * `internal/discovery/grouping.go :: shouldAutoGroup`
  * `internal/icons/icons.go :: Manager`
  * `internal/webui/static/app.js :: renderIconTile`

### Disk-Static Hot-Reload & Dual Desktop Shortcuts
* **Decision Maker:** Human
* **Rejected / Waived:** Installing an external Go file watcher such as `air` that restarts the Go backend on every edit (interrupting managed child processes), or overwriting the production Desktop shortcut.
* **Chosen:** Auto-resolve `internal/webui/static`, serve disk assets with `Cache-Control: no-store`, poll mtime every 450 ms emitting `ui-reload` over SSE, and add a second `Server Manager (Hot-Reload).lnk` running `start-dev-hidden.vbs` -> `start-dev.bat`.
* **Code Anchors:**
  * `internal/server/server.go :: resolveLiveWebUIDir`
  * `internal/server/server.go :: watchLiveWebUIDir`
  * `internal/tray/tray_windows.go :: InstallDevDesktopShortcut`

### Native Tray Submenus & Detached Offline CLI Starts
* **Decision Maker:** Human
* **Rejected / Waived:** Spawning per-app tray icons for every background service or letting offline `server-manager start` attach an `io.Pipe()` inside a short-lived CLI process that dies on exit.
* **Chosen:** Keep one lightweight `ServerManager.exe` System Tray icon (`:8790`) with dynamic `Running Services`, `All Services`, and `Start with Windows` submenus, and route offline `server-manager start` calls through `LaunchDetached` (attempting `CREATE_BREAKAWAY_FROM_JOB` with fallback when nested inside a restricted Job Object).
* **Code Anchors:**
  * `internal/tray/tray_windows.go :: showContextMenu`
  * `internal/server/server.go :: BuildTrayMenuItems`
  * `internal/cli/cli.go :: Run`
  * `internal/supervisor/manager.go :: LaunchDetached`

---

## 2. Do-Not-Touch Engineering Landmines (Traps)

### Loopback Binding & CSRF Guard
* **Strict Rule:** **NEVER** change `DefaultBindHost` away from `127.0.0.1`, and never allow arbitrary `Origin` headers on control routes under `/api/v1/`.
* **Why This Trap Exists:** Any web page open in the user's browser could otherwise trigger local `.bat`/`.ps1` execution through CSRF or DNS rebinding.
* **Protected Code Anchors:**
  * `internal/security/security.go :: IsLoopbackBind`
  * `internal/security/security.go :: ValidateLoopbackHost`
  * `internal/security/security.go :: ValidateOrigin`
  * `internal/server/server.go :: withGuard`

### Bat Child Orphan Process Tree & Offline Pipe Exit
* **Strict Rule:** **NEVER** kill only the outer `cmd.exe` PID, leave an interactive stdin that stalls on a trailing `pause`, or route offline CLI `start` through `Supervisor.Start` (`io.Pipe()` in a dying CLI process).
* **Why This Trap Exists:** Many project `.bat` files launch `cmd.exe -> python/uvicorn/node` and end with `pause`, so killing only `cmd.exe` leaves zombie port listeners; conversely, attaching `io.Pipe()` inside a short-lived `server-manager start` process closes stdout/stderr when the CLI exits, crashing the child unless `LaunchDetached` is used.
* **Protected Code Anchors:**
  * `internal/supervisor/manager.go :: Start`
  * `internal/supervisor/manager.go :: Stop`
  * `internal/supervisor/manager.go :: LaunchDetached`
  * `internal/supervisor/process_windows.go :: terminatePIDTree`
  * `internal/security/job_windows.go :: JobSupervisor`

### CLIProxyAPI Dynamic Model Selection & Secret Redaction
* **Strict Rule:** **NEVER** remove `security.RedactSecrets` before sending script or README snippets to `CLIProxyAPI`, and always query `/v1/models` (filtering out image and embedding models) with cold-start `auth_unavailable` warmup retry plus fallback across returned models.
* **Why This Trap Exists:** `CLIProxyAPI` opens its port ~1.5 seconds before finishing cold-start OAuth refresh (causing transient `503 auth_unavailable` if called immediately), Antigravity accounts hit per-model `429` quota cooldowns, and project files can contain secrets.
* **Protected Code Anchors:**
  * `internal/aiproxy/client.go :: EnsureRunning`
  * `internal/aiproxy/client.go :: pickCandidateModels`
  * `internal/aiproxy/client.go :: chatJSONWithFallback`
  * `internal/security/security.go :: RedactSecrets`

### Unbounded Media & VirtualDrive Crawl
* **Strict Rule:** **NEVER** remove the directory skip-list (`node_modules`, `.venv`, `.git`, `images`, `comics`, `steamlibrary`, `calibre`, `books`, `nippon`) or the per-root `MaxDepth` guard.
* **Why This Trap Exists:** Unbounded `WalkDir` across `D:\Images` or `E:\Books` stalls for minutes over virtual WinFsp and large media trees.
* **Protected Code Anchors:**
  * `internal/discovery/scanner.go :: shouldSkipDir`
  * `internal/discovery/scanner.go :: Scan`

### UTF-8 No-BOM Atomic Writes
* **Strict Rule:** **NEVER** bypass `config.WriteJSONAtomic` when saving configs (`config.json`, `ecosystem-registry.json`, `ai-cache.json`).
* **Why This Trap Exists:** PowerShell, Node, and Python tools choke on unexpected UTF-8 BOM bytes, and partial writes during a crash corrupt the catalog.
* **Protected Code Anchors:**
  * `internal/config/config.go :: WriteAtomicNoBOM`
  * `internal/config/config.go :: WriteJSONAtomic`

### Startup Shortcut Single-Array & Console Flash
* **Strict Rule:** **NEVER** parse `ConvertTo-Json` output as array-only, **NEVER** bypass the `computeDirSignature` cache in `snapshotShortcuts`, and **NEVER** start `.bat`/`.ps1` boot shortcuts directly without `-H=windowsgui` or a `wscript.exe` hidden `.vbs` wrapper.
* **Why This Trap Exists:** Windows PowerShell 5.1 unwraps a single-element pipeline into a JSON object instead of an array, so a lone shortcut silently disappears; spawning PowerShell on every UI refresh burns CPU; and direct `.bat` shortcuts pop up console windows at login.
* **Protected Code Anchors:**
  * `internal/startup/startup.go :: snapshotShortcuts`
  * `internal/startup/startup.go :: computeDirSignature`
  * `internal/startup/startup_windows.go :: parseShortcutListJSON`
  * `internal/supervisor/manager.go :: LaunchDetached`

### Service Icon CSP, Same-Origin & Media Noise
* **Strict Rule:** Keep the `Sec-Fetch-Site: cross-site` block plus `Cross-Origin-Resource-Policy: same-origin` and `default-src 'none'` headers on `serveServiceIcon`, restrict local icon matching to explicit icon/logo/favicon filenames, and keep the `.search-wrap input[type="search"]` rule more specific than the modal form rule in `internal/webui/static/app.css`.
* **Why This Trap Exists:** Media projects such as `Doujin Manager` and `SillyTavern` hold hundreds of attachment and character images that look like app icons to a naive scanner; cross-origin `<img>` requests cannot carry Bearer headers; and equal CSS specificity once let the generic search rule crush the search box padding over the magnifying-glass icon.
* **Protected Code Anchors:**
  * `internal/icons/icons.go :: findProjectIconFile`
  * `internal/icons/icons.go :: strictIconFileRe`
  * `internal/server/server.go :: serveServiceIcon`
