# System Architecture (`ARCHITECTURE.md`)
How `Server Manager` currently fulfills `docs/PRODUCT.md` intent: system overview, tech stack rationale, core subsystems and visual flows, `file :: symbol` code anchors, safe extension recipes, and ecosystem interop boundaries. *(Build and test commands live in root `AGENTS.md`.)*

## 1. High-Level System Overview
`ServerManager.exe` runs a loopback-only Go HTTP + SSE server on `127.0.0.1:8790` paired with a native Win32 System Tray icon (`internal/tray/tray_windows.go :: Start`) and an embedded Material 3 dashboard. The backend scans configured project folders and `ecosystem-registry.json`, tracks live TCP ports and child process trees via Windows Job Objects, lets users start/stop services or toggle Windows Startup from either the Web UI, the tray submenus, or the `server-manager` CLI, and queries local `CLIProxyAPI` (`127.0.0.1:8317`) on demand for plain-English script reports and AI-assisted onboarding.

```mermaid
flowchart TB
    classDef startNode fill:#1d4ed8,stroke:#1e3a8a,color:#ffffff
    classDef processNode fill:#0f766e,stroke:#115e59,color:#ffffff
    classDef outputNode fill:#15803d,stroke:#14532d,color:#ffffff
    classDef aiNode fill:#7c3aed,stroke:#4c1d95,color:#ffffff

    User(["Tray Submenus / Web UI / --json CLI"]):::startNode -->|"Host + Origin + Bearer guard"| API["Go HTTP + SSE Server (127.0.0.1:8790)"]:::processNode
    API -->|"discovers"| Disc["Discovery, Grouping & Conflict Engine"]:::processNode
    API -->|"resolves"| Icons["Service Icon Resolver & Cache"]:::processNode
    API -->|"controls"| Sup["Supervisor (Job Objects + Ring Logs)"]:::processNode
    API -->|"toggles"| Boot["Windows Startup Manager (.lnk)"]:::processNode
    API -->|"requests report"| AI["CLIProxyAPI Client (127.0.0.1:8317)"]:::aiNode

    Disc -->|"reads roots + registry"| FS[("Projects, Registry & Config JSON")]:::outputNode
    Sup -->|"starts / stops / streams"| Proc(["Managed .bat / .cmd / .ps1 Trees"]):::outputNode
    Boot -->|"creates / removes .lnk"| StartupDir[("Startup Folder & Registry")]:::outputNode
    AI -->|"auto-starts when offline"| Proxy(["CLIProxyAPI Antigravity Pool"]):::aiNode

    subgraph Legend["Legend (Color Guide)"]
        L1(["Blue = User Entry / Tray / CLI"]):::startNode
        L2["Teal = Core Go Backend"]:::processNode
        L3[("Green = Storage & Running Services")]:::outputNode
        L4(["Purple = Local AI Proxy"]):::aiNode
    end
```

## 2. Tech Stack & Why We Chose It

| Layer | Tool / Library | Plain-English Reason Why |
| :--- | :--- | :--- |
| Core & Tray | Go 1.24+ and `golang.org/x/sys/windows` | Compiles to one fast portable `.exe` with zero CGO, reliable Job Objects, and a native Win32 tray. |
| Frontend | Embeddable HTML5 + Material 3 CSS + ES Modules | No `node_modules` bloat; shared `m3-tokens` load from `SharedLibraries` with embedded offline fallbacks. |
| AI Bridge | `CLIProxyAPI` HTTP `/v1` on `127.0.0.1:8317` | Reuses configured Antigravity accounts locally without bundling API keys or extra SDKs. |
| Persistence | UTF-8 no-BOM atomic JSON under `%LOCALAPPDATA%\ServerManager\` | Human-inspectable, crash-safe writes for settings, custom projects, stacks, and cached reports. |

## 3. Core Subsystems & Feature Flows

### Script Discovery & Conflict Engine
* **Overview:** Discovery walks each enabled root to its configured `MaxDepth` (3 for Agentic Harness, 2 for User Services and SillyTavern, 1 for CLIProxyAPI, 2 for the optional Cryptomator `D:` drive) while pruning dependency and media folders. Each script is parsed statically for commands, ports, and URLs, grouped with sibling `stop*` scripts and multi-script app variants, merged with custom catalog entries and `ecosystem-registry.json` endpoints, then checked for duplicate ports and registry mismatches.

```mermaid
flowchart LR
    classDef startNode fill:#1d4ed8,stroke:#1e3a8a,color:#ffffff
    classDef processNode fill:#0f766e,stroke:#115e59,color:#ffffff
    classDef outputNode fill:#15803d,stroke:#14532d,color:#ffffff
    classDef trapNode fill:#b91c1c,stroke:#7f1d1d,color:#ffffff

    Roots(["Roots + Registry + Custom JSON"]):::startNode -->|"bounded depth walk"| Filter["Prune Noise & Media Dirs"]:::processNode
    Filter -->|"parse ports & commands"| Pair["Pair Start & Stop Scripts"]:::processNode
    Pair -->|"cross-check TCP ports"| Conflict{"Duplicate or Mismatch?"}:::processNode
    Conflict -->|"no"| Ready(["Clean Service Catalog"]):::outputNode
    Conflict -->|"yes"| Warn["Attach Warning Badges"]:::trapNode

    subgraph Legend["Legend (Color Guide)"]
        L1(["Blue = Inputs"]):::startNode
        L2["Teal = Discovery Pipeline"]:::processNode
        L3(["Green = Catalog Output"]):::outputNode
        L4["Red = Port / Registry Warning"]:::trapNode
    end
```

* **Code Anchors:**
  * `internal/discovery/scanner.go :: Scan`, `internal/discovery/scanner.go :: isUtilityScript`
  * `internal/discovery/scanner.go :: buildRegistryFallbacks`, `internal/discovery/scanner.go :: extractYAMLConfigPorts`
  * `internal/discovery/grouping.go :: applyGroupingAndDeduplication`, `internal/discovery/conflicts.go :: DetectConflicts`

### Service Icon Resolver & Cache
* **Overview:** On each rescan the icon manager checks custom overrides, curated preset SVGs, targeted asset filenames, Windows `.exe` resources, disk-cached favicons, and Start Menu shortcuts. When a running loopback service still lacks an icon, an async probe caches it and emits an SSE `status` event so the card refreshes without blocking the page.

```mermaid
flowchart LR
    classDef startNode fill:#1d4ed8,stroke:#1e3a8a,color:#ffffff
    classDef processNode fill:#0f766e,stroke:#115e59,color:#ffffff
    classDef outputNode fill:#15803d,stroke:#14532d,color:#ffffff

    Svc(["Service Entry"]):::startNode -->|"check override"| Ov{"Custom Override?"}:::processNode
    Ov -->|"yes"| Cache["Validate & Serve /service-icons/id"]:::outputNode
    Ov -->|"no"| Loc{"Local Asset or .exe?"}:::processNode
    Loc -->|"found"| Cache
    Loc -->|"none"| Live{"Running Loopback UI?"}:::processNode
    Live -->|"async probe ok"| Cache
    Live -->|"offline"| Mono(["Deterministic M3 Monogram"]):::outputNode

    subgraph Legend["Legend (Color Guide)"]
        L1(["Blue = Catalog Service"]):::startNode
        L2["Teal = Priority Icon Pipeline"]:::processNode
        L3(["Green = Same-Origin Image / Monogram"]):::outputNode
    end
```

* **Code Anchors:**
  * `internal/icons/icons.go :: Manager`, `internal/icons/icons.go :: ProbeWebFaviconAsync`
  * `internal/icons/builtins.go :: resolvePresetSVG`, `internal/icons/extract_windows.go :: extractExecutableIconPNG`
  * `internal/server/server.go :: serveServiceIcon`

### Supervised Process Runtime & System Tray Controls
* **Overview:** When managed by the running daemon (`:8790`), `Start` builds a hidden-window command with closed stdin, assigns the PID to a Windows Job Object, and streams output into a 600-line per-service ring buffer broadcast over SSE. Both the dashboard and the Win32 System Tray (`Running Services`, `All Services`, and `Start with Windows` submenus) share the same supervisor and startup callbacks, while offline CLI `server-manager start` calls delegate to `LaunchDetached` so processes survive CLI exit without broken stdout pipes.

```mermaid
flowchart LR
    classDef startNode fill:#1d4ed8,stroke:#1e3a8a,color:#ffffff
    classDef processNode fill:#0f766e,stroke:#115e59,color:#ffffff
    classDef outputNode fill:#15803d,stroke:#14532d,color:#ffffff
    classDef trapNode fill:#b91c1c,stroke:#7f1d1d,color:#ffffff

    Req(["Web UI / Tray Submenu / CLI"]):::startNode -->|"daemon online"| Spawn["Supervisor Start + Job Object"]:::processNode
    Req -->|"daemon offline (CLI)"| Detach["LaunchDetached + File Log"]:::processNode
    Spawn -->|"stdout / stderr"| Ring["600-Line Log Ring Buffer"]:::processNode
    Ring -->|"broadcast"| SSE(["SSE State + Log Stream"]):::outputNode
    Spawn -->|"stop request"| Tree["Paired Stop Script + Tree Kill"]:::processNode
    Tree -.->|"force path"| Kill["taskkill /T /F Fallback"]:::trapNode

    subgraph Legend["Legend (Color Guide)"]
        L1(["Blue = Trigger / Input"]):::startNode
        L2["Teal = Supervision Mechanics"]:::processNode
        L3(["Green = Output to UI / Tray"]):::outputNode
        L4["Red = Force-Kill Fallback"]:::trapNode
    end
```

* **Code Anchors:**
  * `internal/supervisor/manager.go :: Start`, `internal/supervisor/manager.go :: Stop`, `internal/supervisor/manager.go :: LaunchDetached`
  * `internal/supervisor/manager.go :: Logs`, `internal/supervisor/manager.go :: StatusFor`
  * `internal/supervisor/process_windows.go :: terminatePIDTree`, `internal/supervisor/process_windows.go :: configureDetachedCmd`
  * `internal/security/job_windows.go :: JobSupervisor`
  * `internal/tray/tray_windows.go :: showContextMenu`, `internal/tray/tray_types.go :: ServiceMenuItem`
  * `internal/server/server.go :: BuildTrayMenuItems`, `internal/server/server.go :: TrayMenuItems`

### Options AI Report & Add Project Flow
* **Overview:** Clicking Options or Add with AI checks for a SHA-256 cached report; on a miss or Refresh it probes `/v1/models`, silently launches `start-cliproxy-hidden.vbs` when auto-start is enabled, sends redacted script or project metadata to the first healthy model, falls back across models on `429` cooldowns, and caches the structured plain-English result.

```mermaid
flowchart LR
    classDef startNode fill:#1d4ed8,stroke:#1e3a8a,color:#ffffff
    classDef processNode fill:#0f766e,stroke:#115e59,color:#ffffff
    classDef outputNode fill:#15803d,stroke:#14532d,color:#ffffff
    classDef trapNode fill:#b91c1c,stroke:#7f1d1d,color:#ffffff

    Click(["Options / AI Add Clicked"]):::startNode -->|"lookup"| Cache{"SHA-256 Cache Hit?"}:::processNode
    Cache -->|"yes"| Render(["Render Instant Report"]):::outputNode
    Cache -->|"no"| Probe["Probe /v1/models"]:::processNode
    Probe -->|"offline + auto-start"| Boot["Start CLIProxyAPI Hidden"]:::processNode
    Boot -->|"retry probe"| Probe
    Probe -->|"online"| Call["Redact Secrets + Chat Completions"]:::processNode
    Call -->|"200 ok"| Save(["Cache & Display Result"]):::outputNode
    Call -.->|"429 / offline"| Fallback["Next Model or Offline Banner"]:::trapNode

    subgraph Legend["Legend (Color Guide)"]
        L1(["Blue = User Action"]):::startNode
        L2["Teal = Cache & Proxy Orchestration"]:::processNode
        L3(["Green = Rendered Result"]):::outputNode
        L4["Red = Quota / Offline Fallback"]:::trapNode
    end
```

* **Code Anchors:**
  * `internal/aiproxy/client.go :: EnsureRunning`, `internal/aiproxy/client.go :: GenerateReport`
  * `internal/aiproxy/client.go :: AnalyzeProjectFolder`, `internal/server/server.go :: handleServiceAIReport`

### Supervised Start, Stop & Port Probe Flow
* **Overview:** Starting a service executes its command with non-blocking stdin so trailing `pause` lines never freeze shutdown, assigns the PID to a Job Object, and streams output into the ring buffer broadcast over SSE. Stopping runs any paired `stop*` script first, terminates the spawned tree, and confirms the TCP port is released.

```mermaid
flowchart LR
    classDef startNode fill:#1d4ed8,stroke:#1e3a8a,color:#ffffff
    classDef processNode fill:#0f766e,stroke:#115e59,color:#ffffff
    classDef outputNode fill:#15803d,stroke:#14532d,color:#ffffff

    Start(["User / Tray Presses Start"]):::startNode -->|"spawn hidden"| Spawn["Job Object Tracks PID"]:::processNode
    Spawn -->|"stream output"| Logs["Ring Buffer + SSE Tail"]:::processNode
    Spawn -->|"probe every state read"| Port{"Port Open?"}:::processNode
    Port -->|"yes"| Running(["Shows Running"]):::outputNode
    Port -->|"no"| Stopped(["Shows Stopped"]):::outputNode
    Stop(["User / Tray Presses Stop"]):::startNode -->|"paired stop script"| Spawn

    subgraph Legend["Legend (Color Guide)"]
        L1(["Blue = User Action"]):::startNode
        L2["Teal = Supervision Mechanics"]:::processNode
        L3(["Green = Live State"]):::outputNode
    end
```

* **Code Anchors:**
  * `internal/supervisor/manager.go :: Start`, `internal/supervisor/manager.go :: Stop`
  * `internal/supervisor/manager.go :: StatusMap`, `internal/server/server.go :: handleServiceSubroute`

### Windows Startup & Task Manager Sync Flow
* **Overview:** On state reads the startup manager hashes the shortcut directory signature so PowerShell COM inspection only runs when shortcuts actually change. It adopts pre-existing shortcuts such as `CLIProxyAPI.lnk` and reads `StartupApproved\StartupFolder` binary values to flag entries disabled in Task Manager. Enabling writes a `.lnk` pointing at an existing `*-hidden.vbs` launcher or at `ServerManager.exe --launch-service <id>`, which starts the service detached with `CREATE_NO_WINDOW` and exits.

```mermaid
flowchart LR
    classDef startNode fill:#1d4ed8,stroke:#1e3a8a,color:#ffffff
    classDef processNode fill:#0f766e,stroke:#115e59,color:#ffffff
    classDef outputNode fill:#15803d,stroke:#14532d,color:#ffffff
    classDef warnNode fill:#b91c1c,stroke:#7f1d1d,color:#ffffff

    Toggle(["Web UI / Tray / CLI Toggles Startup"]):::startNode -->|"inspect folder"| Check{"Hidden .vbs Exists?"}:::processNode
    Check -->|"yes"| VBS["Write .lnk -> wscript.exe hidden.vbs"]:::processNode
    Check -->|"no"| Runner["Write .lnk -> --launch-service"]:::processNode
    VBS -->|"clear override"| ClearReg["Clear StartupApproved Disabled Flag"]:::processNode
    Runner -->|"clear override"| ClearReg
    ClearReg -->|"next login"| Boot(["Silent Launch on Login"]):::outputNode
    RegWatch["Read StartupApproved Bytes"]:::processNode -.->|"unexpected first byte"| Warn(["Flag Disabled in Task Manager"]):::warnNode

    subgraph Legend["Legend (Color Guide)"]
        L1(["Blue = Trigger"]):::startNode
        L2["Teal = Shortcut & Registry Logic"]:::processNode
        L3(["Green = Silent Boot"]):::outputNode
        L4(["Red = Task Manager Warning"]):::warnNode
    end
```

* **Code Anchors:**
  * `internal/startup/startup.go :: Manager`, `internal/startup/startup.go :: Snapshot`
  * `internal/startup/startup_windows.go :: ListShortcuts`, `internal/startup/startup_windows.go :: IsStartupApproved`
  * `internal/cli/cli.go :: LaunchService`, `internal/server/server.go :: ToggleTrayServiceStartup`

## 4. Recipes: How to Add New Things Safely
* **To add a new scan root or custom service:**
  1. Use `+ Add Project` in the Web UI, or edit `scanRoots` / `customServices` in `config.json` under `%LOCALAPPDATA%\ServerManager\`.
  2. Keep any new root's `MaxDepth` small and confirm its folders are not already covered by the skip-list in `internal/discovery/scanner.go :: shouldSkipDir`.
* **To customize Stack Presets:**
  1. Click `+ New Stack` or `Edit` on any stack chip and reorder the checklist. `Start` runs top-to-bottom and `Stop` runs bottom-to-top through `internal/server/server.go :: handleStackItem`.
* **To develop with live hot-reload (no `.exe` rebuilds):**
  1. Launch `Desktop\Server Manager (Hot-Reload).lnk`, or run `start-dev-hidden.vbs` / `start-dev.bat`. It builds and runs `ServerManager-dev.exe` from source, rebuilding when passed `--restart`, and watches `internal/webui/static`. Setting `SERVER_MANAGER_WEBUI_DIR=embed` forces embedded-only assets.
* **To add a new API endpoint, tray callback, or CLI verb:**
  1. Register the route with `d.withGuard(...)` in `internal/server/server.go :: Handler` (and add any tray callback to `internal/tray/tray_types.go :: Callbacks` + `internal/tray/tray_windows.go :: showContextMenu`).
  2. Add the matching subcommand in `internal/cli/cli.go :: Run`, emitting clean JSON under `--json`.
  3. Add the `Verified By:` test anchor to the owning feature in `docs/PRODUCT.md` before committing.

## 5. Productizable Interop Standard (Ports & Adapters)
* **Open Loopback HTTP & `--json` CLI Contract:** Exposes standard loopback REST endpoints (`/health`, `/api/v1/state`, `/api/v1/services/<id>/{start,stop,restart,ready}`, `/api/v1/events` SSE) and structured `--json` CLI output (`server-manager list|status|health|start|stop|conflicts --json`).
* **Zero Hardcoded Personal Paths in Core:** Path discovery (`internal/config/config.go :: DiscoverPaths`), registry ingestion (`ecosystem-registry.json`), and shared secrets (`ecosystem-secrets.json`) resolve dynamically from user environment/registry paths so `Server Manager` ships as a standalone portable binary.
