# Project Operating Instructions (`AGENTS.md`)
> **Scope:** Repo-specific facts only (inherits universal workflow from global `AGENTS.md` — never duplicate it here).

## 1. Run & Recover (Quickstart for Humans & Low-Quota Models)
* **Start Tray / Dashboard:** `ServerManager.exe` (opens UI) or `ServerManager.exe --tray` (silent Windows System Tray on `http://127.0.0.1:8790`)
* **Dev Hot-Reload Mode:** `.\start-dev.bat` (or `Desktop\Server Manager (Hot-Reload).lnk` via `start-dev-hidden.vbs`)
* **Health & Status CLI:** `server-manager health --json`, `server-manager list --json`, `server-manager conflicts --json`
* **Start / Stop Any Service:** `server-manager start <id> --json` | `server-manager stop <id> --json` (or right-click the **Server Manager** System Tray icon -> **Running Services** / **All Services** / **Start with Windows**)
* **If Broken:** Check `server-manager health --json` and `server-manager conflicts --json` first; review Section 5 traps and `docs/DECISIONS_AND_TRAPS.md` before changing code.

## 2. Repository Identity & Stack
* **Project Name:** Server Manager (`server-manager`)
* **Verification Mode:** `[GitHub-First (Remote Configured)]` — `https://github.com/Mostakim2005/server-manager`, authoritative runner `.github/workflows/ci.yml`
* **Runtime / Language:** Go 1.24+ (zero CGO; pure-Go Win32 System Tray, Job Objects, and Windows registry access via `golang.org/x/sys/windows`)
* **Framework / Host:** Embedded HTML5 + Material 3 CSS + ES-module Web UI (`//go:embed`) served on loopback `http://127.0.0.1:8790`
* **Target OS / Build Output:** Windows 10/11 x64 portable binaries — `ServerManager.exe` (`-H=windowsgui` tray/app launcher) and `server-manager.exe` (CLI) — installed to `%USERPROFILE%\.local\bin` plus Desktop `.lnk` shortcuts
* **Shared Libraries & Local Ports:**
  * Material 3 tokens and icons resolve from `%LOCALAPPDATA%\SharedLibraries` (`LOCAL_COMMON_LIBRARIES`) with embedded offline fallbacks
  * Ports and app lookups come from `%USERPROFILE%\.local\share\ecosystem-registry.json` (`LOCAL_ECOSYSTEM_REGISTRY`), mirrored at `%LOCALAPPDATA%\SharedLibraries\ecosystem-registry.json`
  * Secrets are read from `%USERPROFILE%\.local\share\ecosystem-secrets.json` (`LOCAL_ECOSYSTEM_SECRETS`, key `tokens.serverManager`)
  * Loopback service port: `127.0.0.1:8790`
  * Optional AI dependency: `CLIProxyAPI` on `127.0.0.1:8317`, auto-started through `~/.cli-proxy-api/start-cliproxy-hidden.vbs` when offline and enabled
* **Integrates With:** Local ecosystem apps and services (`RAG Manager`, `Ollama`, `Cloud Manager`, `Obsidian Agent Manager`, `DeepTutor`, `Paradee TTS`, `AnkiConnect`, `CLIProxyAPI`) via `ecosystem-registry.json`, `ecosystem-secrets.json`, and `http://127.0.0.1:8790/api/v1/services/<id>/{start,stop}`

## 3. Verification & Build Commands
* **Format & Lint:** `gofmt -l cmd internal` and `go vet ./cmd/... ./internal/...`
* **Unit & Integration Tests:** `go test -race ./cmd/... ./internal/...` (CI runs `-race` on Linux and `go test -v` on Windows)
* **Windows Portable Build:**
  * `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o build/ServerManager.exe ./cmd/ServerManager`
  * `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/server-manager.exe ./cmd/server-manager`
* **Smoke Test:** `server-manager health --json` and `server-manager list --json`
* **Structure & Hygiene:** `python scripts/validate-repo.py`
* **Doc Impact Check:** `python "%USERPROFILE%\.agent-framework\skills\repo-sync\scripts\doc_graph.py" impact --git-diff .`

## 4. Repository Layout
* `cmd/ServerManager/` — windowless (`-H=windowsgui`) tray/GUI entrypoint, `--launch-service` hidden boot runner, and `--app=` launcher
* `cmd/server-manager/` — headless CLI entrypoint (`health`, `list`, `status`, `conflicts`, `start`, `stop`, `ai-report`, `install-shortcut`, `startup`, `sync-registry`, `quit`) emitting `--json`
* `internal/branding/` — embedded SVG icon plus programmatic PNG and multi-size Windows `.ico` renderer
* `internal/config/` — path discovery, UTF-8 no-BOM atomic writers, settings, custom entries, stack presets, AI report cache, and registry/secrets helpers
* `internal/security/` — loopback bind check, Host/Origin CSRF checks, constant-time bearer auth, confined shared-lib path resolution, secret redaction, and Windows Job Objects
* `internal/discovery/` — multi-root `.bat`/`.cmd`/`.ps1` scanner, noise filter, paired stop-script matcher, grouping and wrapper deduplication, static command/port parser, and conflict detector
* `internal/icons/` — multi-source icon lookup (`favicon.*`/`logo.*`/`icon.*`), Win32 `.exe` extraction, Start Menu shortcut icons, cached loopback favicon probing, and custom overrides
* `internal/startup/` — Windows Startup folder `.lnk` manager, shortcut adoption, silent launcher routing, and `StartupApproved` Task Manager disabled-state sync
* `internal/supervisor/` — process-tree launcher, detached hidden launcher (`LaunchDetached`), graceful/force stop, 600-line log ring buffer, live TCP port probe, and SSE event hub
* `internal/aiproxy/` — `CLIProxyAPI` client, model discovery, hidden auto-start, report prompt builder, and folder-based AI project analyzer
* `internal/tray/` — pure-Go Win32 System Tray (with live `Running Services`, `All Services`, and `Start with Windows` submenus) and Desktop shortcut `.lnk` generator
* `internal/server/` — loopback HTTP REST + SSE server and proxy/discovery/supervisor orchestration
* `internal/webui/` — embedded static Web UI (`static/index.html`, `app.css`, `app.js`, `logo.svg`), optionally served live from disk with SSE hot-reload via `SERVER_MANAGER_WEBUI_DIR`
* `scripts/` — `validate-repo.py` and `report-ci-failure.py` (shared Agents Framework CI helpers)
* `start-dev.bat` / `start-dev-hidden.vbs` — silent build-and-run dev launcher behind `Desktop\Server Manager (Hot-Reload).lnk`
* `docs/` — `PRODUCT.md` (Intent), `DECISIONS_AND_TRAPS.md` (Choices & Traps), `ARCHITECTURE.md` (Execution)
* `preview/` — optional on-demand HTML previews; HTML must never sit inside `docs/`

## 5. Critical Trap Warnings (1-Line Pointers)
*(Full rationale and `file :: symbol` anchors live in `docs/DECISIONS_AND_TRAPS.md`.)*
* **Loopback Binding & CSRF Guard:** Never bind outside `127.0.0.1` or skip Host/Origin/Bearer guards — the server executes local launcher scripts.
* **Bat Child Orphan Process Tree:** Never kill only the outer `cmd.exe` PID; use Job Objects and process-tree termination with child stdin closed, and use `LaunchDetached` for offline CLI `start` calls.
* **CLIProxyAPI Dynamic Model & Redaction:** Never hardcode a model ID, skip the cold-start warmup retry, or send unredacted secrets to the proxy.
* **Unbounded Media & VirtualDrive Crawl:** Never crawl media folders (`D:\Images`, `D:\Comics`, `node_modules`, `.venv`) or drop per-root `MaxDepth`.
* **UTF-8 No-BOM Atomic Writes:** Never write JSON configs with a UTF-8 BOM or a non-atomic `os.WriteFile`.
* **Startup Shortcut Single-Array & Console Flash:** Never assume PowerShell `ConvertTo-Json` returns an array for one `.lnk`, poll PowerShell every refresh, or omit `CREATE_NO_WINDOW`.
* **Service Icon CSP & Media Noise:** Never relax same-origin guards on `/service-icons/`, scan media subfolders for icons, or let generic search CSS beat `.search-wrap` padding.

<!-- gitnexus:start -->
# GitNexus — Code Intelligence

This project is indexed by GitNexus as **server-manager** (1186 symbols, 4010 relationships, 103 execution flows).

> Index stale? Run `node .gitnexus/run.cjs analyze --index-only` from the project root — it auto-selects an available runner. No `.gitnexus/run.cjs` yet? Bootstrap with `npx`, `bunx`, or `pnpm dlx` — e.g. `bunx gitnexus@latest analyze` (npm 11 npx crash; #1939).

## Always Do

- **MUST run impact before editing.** Use `impact({target: "symbolName", direction: "upstream"})` or `node .gitnexus/run.cjs impact "symbolName" --direction upstream --repo .`; report callers, processes, and risk. Never substitute grep for graph analysis.
- **MUST analyze graph changes before committing.** Use `detect_changes({scope: "all"})` (MCP) or `node .gitnexus/run.cjs detect-changes --scope all --repo .` (CLI fallback). `partial: true` or `truncated: true` is not a clean check — a zero means unseen, not unaffected; re-run it. For regression review: `detect_changes({scope: "compare", base_ref: "main"})` or `node .gitnexus/run.cjs detect-changes --scope compare --base-ref "main" --repo .`.
- MUST warn on HIGH/CRITICAL `risk` pre-edit; never use `riskSharedAxes` to waive a HIGH/CRITICAL `risk` warning. Compare File/symbol: MCP File omits axes; Graph-RAG expands File.
- **MUST treat `risk: UNKNOWN` as unresolved, not as low.** An empty caller set is not evidence the symbol is unused — it can also mean the callers are not resolvable by the index (plain-object property access, dynamic dispatch, cross-language calls). `impact` pairs `UNKNOWN` with a `riskNote` saying so. Confirm with a text search before treating the symbol as safe to change or delete; do not proceed on the strength of a zero.
- **MUST use `query({search_query: "concept"})` for concepts/flows, `context({name: "symbolName"})` for a named symbol, or `impact` for blast radius, on read-only callers, dependencies, imports, or execution flow.** Graph first; text search only for empty/`UNKNOWN`/literals.
- For security review, `explain({target: "fileOrSymbol"})` lists taint findings (source→sink flows; needs `analyze --pdg`).

## Never Do

- NEVER edit a function, class, or method before MCP/CLI impact analysis.
- NEVER ignore HIGH or CRITICAL risk warnings from impact analysis, and never read `UNKNOWN` as an all-clear — it means the walk could not answer, which is the one verdict that requires confirming by other means.
- NEVER rename symbols with find-and-replace — use `rename` which understands the call graph.
- NEVER commit before MCP/CLI graph change analysis.

## Resources

| Resource | Use for |
| --- | --- |
| `gitnexus://repo/server-manager/context` | Codebase overview, check index freshness |
| `gitnexus://repo/server-manager/clusters` | All functional areas |
| `gitnexus://repo/server-manager/processes` | All execution flows |
| `gitnexus://repo/server-manager/process/{name}` | Step-by-step execution trace |

## CLI

| Task | Read this skill file |
| --- | --- |
| Understand architecture / "How does X work?" | `.claude/skills/gitnexus-exploring/SKILL.md` |
| Blast radius / "What breaks if I change X?" | `.claude/skills/gitnexus-impact-analysis/SKILL.md` |
| Trace bugs / "Why is X failing?" | `.claude/skills/gitnexus-debugging/SKILL.md` |
| Rename / extract / split / refactor | `.claude/skills/gitnexus-refactoring/SKILL.md` |
| Tools, resources, schema reference | `.claude/skills/gitnexus-guide/SKILL.md` |
| Index, status, clean, wiki CLI commands | `.claude/skills/gitnexus-cli/SKILL.md` |

<!-- gitnexus:end -->
