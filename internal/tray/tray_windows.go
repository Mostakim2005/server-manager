//go:build windows

package tray

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/Mostakim2005/server-manager/internal/branding"
	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procLoadIconW                = user32.NewProc("LoadIconW")
	procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon              = user32.NewProc("DestroyIcon")
	procGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procAppendMenuW              = user32.NewProc("AppendMenuW")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmDestroy      = 0x0002
	wmCommand      = 0x0111
	wmUser         = 0x0400
	wmTrayIcon     = wmUser + 1
	wmLButtonDbl   = 0x0203
	wmRButtonUp    = 0x0205
	nimAdd         = 0x00000000
	nimDelete      = 0x00000002
	nifMessage     = 0x00000001
	nifIcon        = 0x00000002
	nifTip         = 0x00000004
	mfString       = 0x00000000
	mfGrayed       = 0x00000001
	mfChecked      = 0x00000008
	mfPopup        = 0x00000010
	mfSeparator    = 0x00000800
	tpmBottomAlign = 0x0020
	tpmLeftAlign   = 0x0000
	idiApplication = 32512
	smCXIcon       = 11
	smCXSmIcon     = 49
	iconVersion    = 0x00030000

	cmdOpenUI        = 1001
	cmdInstallShort  = 1002
	cmdQuit          = 1003
	cmdToggleStartup = 1004
	cmdStopAll       = 1005
	cmdStartAll      = 1006
	cmdDynamicBase   = 2000
)

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type menuAction struct {
	kind      string // "start" | "stop" | "startup_toggle"
	serviceID string
	enable    bool
}

var (
	activeCallbacks   Callbacks
	activeMenuActions []menuAction
)

// Controller manages the Win32 System Tray message loop without CGO.
type Controller struct {
	mu   sync.Mutex
	hwnd uintptr
}

// OpenDashboard launches the Web UI in Edge/Chrome --app= standalone window, falling back to default browser.
func OpenDashboard(url string) error {
	if url == "" {
		return nil
	}
	for _, candidate := range []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
	} {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			cmd := exec.Command(candidate, "--app="+url)
			return cmd.Start()
		}
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// Start launches the hidden Win32 tray window in an OS-locked thread.
func Start(cb Callbacks) *Controller {
	ctrl := &Controller{}
	activeCallbacks = cb

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString("ServerManagerTrayWindow")
		smIcon, lgIcon, cleanupIcons := loadTrayIcons()
		defer cleanupIcons()

		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(wndProc),
			hInstance:     hInst,
			hIcon:         lgIcon,
			hIconSm:       smIcon,
			lpszClassName: className,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0, 0, hInst, 0)
		if hwnd == 0 {
			return
		}
		ctrl.mu.Lock()
		ctrl.hwnd = hwnd
		ctrl.mu.Unlock()

		var nid notifyIconData
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hWnd = hwnd
		nid.uID = 1
		nid.uFlags = nifMessage | nifIcon | nifTip
		nid.uCallbackMessage = wmTrayIcon
		nid.hIcon = smIcon
		tip, _ := syscall.UTF16FromString("Server Manager (:8790)")
		copy(nid.szTip[:], tip)
		procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))

		var m msg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}()

	return ctrl
}

// Stop removes the tray icon and exits the Win32 message loop.
func (c *Controller) Stop() {
	if c == nil {
		return
	}
	c.mu.Lock()
	hwnd := c.hwnd
	c.hwnd = 0
	c.mu.Unlock()
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmDestroy, 0, 0)
	}
}

func wndProc(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
	switch uMsg {
	case wmTrayIcon:
		switch lParam {
		case wmLButtonDbl:
			_ = OpenDashboard(activeCallbacks.DashboardURL)
		case wmRButtonUp:
			showContextMenu(hwnd)
		}
		return 0
	case wmCommand:
		cmdID := int(wParam & 0xffff)
		switch cmdID {
		case cmdOpenUI:
			_ = OpenDashboard(activeCallbacks.DashboardURL)
		case cmdInstallShort:
			if activeCallbacks.OnInstallDesktop != nil {
				go activeCallbacks.OnInstallDesktop()
			}
		case cmdToggleStartup:
			if activeCallbacks.OnToggleStartup != nil {
				enabled := activeCallbacks.IsStartupEnabled != nil && activeCallbacks.IsStartupEnabled()
				go activeCallbacks.OnToggleStartup(!enabled)
			}
		case cmdStopAll:
			if activeCallbacks.OnStopAllServices != nil {
				go activeCallbacks.OnStopAllServices()
			}
		case cmdStartAll:
			if activeCallbacks.OnStartAllServices != nil {
				go activeCallbacks.OnStartAllServices()
			}
		case cmdQuit:
			if activeCallbacks.OnQuit != nil {
				go activeCallbacks.OnQuit()
			}
			procDestroyWindow.Call(hwnd)
		default:
			if cmdID >= cmdDynamicBase {
				idx := cmdID - cmdDynamicBase
				if idx >= 0 && idx < len(activeMenuActions) {
					act := activeMenuActions[idx]
					switch act.kind {
					case "stop":
						if activeCallbacks.OnStopService != nil {
							go activeCallbacks.OnStopService(act.serviceID)
						}
					case "start":
						if activeCallbacks.OnStartService != nil {
							go activeCallbacks.OnStartService(act.serviceID)
						}
					case "startup_toggle":
						if activeCallbacks.OnToggleServiceStartup != nil {
							go activeCallbacks.OnToggleServiceStartup(act.serviceID, act.enable)
						}
					}
				}
			}
		}
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
	return ret
}

func appendMenuItem(menu uintptr, flags uintptr, id uintptr, text string) {
	ptr, _ := syscall.UTF16PtrFromString(text)
	procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
}

func showContextMenu(hwnd uintptr) {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	activeMenuActions = nil
	nextActionID := func(act menuAction) uintptr {
		id := cmdDynamicBase + len(activeMenuActions)
		activeMenuActions = append(activeMenuActions, act)
		return uintptr(id)
	}

	appendMenuItem(hMenu, mfString, cmdOpenUI, "Open Server Manager UI")

	if activeCallbacks.ListServices != nil {
		items := activeCallbacks.ListServices()
		var runningItems []ServiceMenuItem
		var startableCount int
		var startupItems []ServiceMenuItem
		for _, it := range items {
			if it.Running {
				runningItems = append(runningItems, it)
			} else if !it.MissingDeps {
				startableCount++
			}
			if it.StartupAllowed {
				startupItems = append(startupItems, it)
			}
		}

		procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

		// 1. Running Services submenu (1-click Stop + Stop All)
		hRunningSub, _, _ := procCreatePopupMenu.Call()
		if hRunningSub != 0 {
			if len(runningItems) == 0 {
				appendMenuItem(hRunningSub, mfString|mfGrayed, 0, "(No services running)")
			} else {
				for _, it := range runningItems {
					id := nextActionID(menuAction{kind: "stop", serviceID: it.ID})
					appendMenuItem(hRunningSub, mfString, id, "Stop "+it.Label)
				}
			}
			procAppendMenuW.Call(hRunningSub, mfSeparator, 0, 0)
			stopAllFlags := uintptr(mfString)
			if len(runningItems) == 0 || activeCallbacks.OnStopAllServices == nil {
				stopAllFlags |= mfGrayed
			}
			appendMenuItem(hRunningSub, stopAllFlags, cmdStopAll, fmt.Sprintf("Stop All Running Services (%d)", len(runningItems)))
			appendMenuItem(hMenu, mfString|mfPopup, hRunningSub, fmt.Sprintf("Running Services (%d)", len(runningItems)))
		}

		// 2. All Services submenu (Start / Stop individual + Start All / Stop All)
		hAllSub, _, _ := procCreatePopupMenu.Call()
		if hAllSub != 0 {
			startAllFlags := uintptr(mfString)
			if startableCount == 0 || activeCallbacks.OnStartAllServices == nil {
				startAllFlags |= mfGrayed
			}
			appendMenuItem(hAllSub, startAllFlags, cmdStartAll, fmt.Sprintf("Start All Stopped Services (%d)", startableCount))

			stopAllFlags := uintptr(mfString)
			if len(runningItems) == 0 || activeCallbacks.OnStopAllServices == nil {
				stopAllFlags |= mfGrayed
			}
			appendMenuItem(hAllSub, stopAllFlags, cmdStopAll, fmt.Sprintf("Stop All Running Services (%d)", len(runningItems)))
			procAppendMenuW.Call(hAllSub, mfSeparator, 0, 0)

			if len(items) == 0 {
				appendMenuItem(hAllSub, mfString|mfGrayed, 0, "(No services discovered)")
			} else {
				for _, it := range items {
					if it.Running {
						id := nextActionID(menuAction{kind: "stop", serviceID: it.ID})
						appendMenuItem(hAllSub, mfString|mfChecked, id, it.Label+"  (Click to Stop)")
					} else if it.MissingDeps {
						appendMenuItem(hAllSub, mfString|mfGrayed, 0, it.Label+"  (Missing Deps)")
					} else {
						id := nextActionID(menuAction{kind: "start", serviceID: it.ID})
						appendMenuItem(hAllSub, mfString, id, it.Label+"  (Click to Start)")
					}
				}
			}
			appendMenuItem(hMenu, mfString|mfPopup, hAllSub, fmt.Sprintf("All Services (%d)", len(items)))
		}

		// 3. Start with Windows submenu (enable/disable Windows Startup per service)
		hStartupSub, _, _ := procCreatePopupMenu.Call()
		if hStartupSub != 0 {
			if len(startupItems) == 0 {
				appendMenuItem(hStartupSub, mfString|mfGrayed, 0, "(No startup-capable services)")
			} else {
				for _, it := range startupItems {
					id := nextActionID(menuAction{
						kind:      "startup_toggle",
						serviceID: it.ID,
						enable:    !it.StartupEnabled,
					})
					flags := uintptr(mfString)
					if it.StartupEnabled {
						flags |= mfChecked
					}
					appendMenuItem(hStartupSub, flags, id, it.Label)
				}
			}
			appendMenuItem(hMenu, mfString|mfPopup, hStartupSub, "Start with Windows")
		}
	}

	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)

	var startupFlags uintptr = mfString
	if activeCallbacks.IsStartupEnabled != nil && activeCallbacks.IsStartupEnabled() {
		startupFlags |= mfChecked
	}

	appendMenuItem(hMenu, mfString, cmdInstallShort, "Create / Refresh Desktop Shortcut")
	if activeCallbacks.OnToggleStartup != nil {
		appendMenuItem(hMenu, startupFlags, cmdToggleStartup, "Run Server Manager at Windows Startup")
	}
	procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuItem(hMenu, mfString, cmdQuit, "Quit Server Manager")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	procTrackPopupMenu.Call(hMenu, tpmBottomAlign|tpmLeftAlign, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
}

func loadTrayIcons() (smIcon, lgIcon uintptr, cleanup func()) {
	smPx := metricClamped(smCXSmIcon, 32, 16, 64)
	lgPx := metricClamped(smCXIcon, 48, 32, 128)
	var destroyList []uintptr
	if ic := createPNGIcon(smPx); ic != 0 {
		smIcon = ic
		destroyList = append(destroyList, ic)
	}
	if ic := createPNGIcon(lgPx); ic != 0 {
		lgIcon = ic
		destroyList = append(destroyList, ic)
	}
	if smIcon == 0 {
		smIcon, _, _ = procLoadIconW.Call(0, uintptr(idiApplication))
	}
	if lgIcon == 0 {
		lgIcon = smIcon
	}
	return smIcon, lgIcon, func() {
		for _, ic := range destroyList {
			procDestroyIcon.Call(ic)
		}
	}
}

func metricClamped(index, fallback, minVal, maxVal int) int {
	val, _, _ := procGetSystemMetrics.Call(uintptr(index))
	n := int(val)
	if n < minVal || n > maxVal {
		return fallback
	}
	return n
}

func createPNGIcon(size int) uintptr {
	pngBytes, err := branding.PNG(size)
	if err != nil || len(pngBytes) == 0 {
		return 0
	}
	hIcon, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&pngBytes[0])),
		uintptr(len(pngBytes)),
		1,
		uintptr(iconVersion),
		uintptr(size),
		uintptr(size),
		0,
	)
	runtime.KeepAlive(pngBytes)
	return hIcon
}

// InstallDesktopShortcut writes ServerManager.ico and creates Desktop\Server Manager.lnk.
func InstallDesktopShortcut(desktopDir, icoPath, targetExe, workDir string) (string, error) {
	resolvedDesktop, err := ensureDesktopIconAndDir(desktopDir, icoPath)
	if err != nil {
		return "", err
	}
	lnkPath := filepath.Join(resolvedDesktop, "Server Manager.lnk")
	return lnkPath, writeWindowsShortcut(lnkPath, targetExe, "", workDir, icoPath, "Server Manager — Unified Local Server & Script Control Hub")
}

// InstallDevDesktopShortcut creates Desktop\Server Manager (Hot-Reload).lnk targeting hidden go-run dev launcher.
func InstallDevDesktopShortcut(desktopDir, icoPath, repoDir string) (string, error) {
	vbsPath := filepath.Join(repoDir, "start-dev-hidden.vbs")
	if st, err := os.Stat(vbsPath); err != nil || st.IsDir() {
		return "", fmt.Errorf("missing dev launcher script %s", vbsPath)
	}
	resolvedDesktop, err := ensureDesktopIconAndDir(desktopDir, icoPath)
	if err != nil {
		return "", err
	}
	wscriptExe := filepath.Join(os.Getenv("SystemRoot"), "System32", "wscript.exe")
	if _, err := os.Stat(wscriptExe); err != nil {
		wscriptExe = "wscript.exe"
	}
	lnkPath := filepath.Join(resolvedDesktop, "Server Manager (Hot-Reload).lnk")
	args := fmt.Sprintf(`"%s"`, vbsPath)
	return lnkPath, writeWindowsShortcut(lnkPath, wscriptExe, args, repoDir, icoPath, "Server Manager (Hot-Reload Dev Mode) — Latest Go & Live Web UI")
}

func ensureDesktopIconAndDir(desktopDir, icoPath string) (string, error) {
	icoBytes, err := branding.ICO()
	if err != nil {
		return "", fmt.Errorf("render ico: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(icoPath), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(icoPath, icoBytes, 0o600); err != nil {
		return "", err
	}
	if desktopDir == "" {
		home, _ := os.UserHomeDir()
		desktopDir = filepath.Join(home, "Desktop")
	}
	return desktopDir, nil
}

func writeWindowsShortcut(lnkPath, targetPath, args, workDir, icoPath, desc string) error {
	psScript := fmt.Sprintf(
		`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.Arguments='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s,0';$s.Description='%s';$s.Save()`,
		escapePS(lnkPath),
		escapePS(targetPath),
		escapePS(args),
		escapePS(workDir),
		escapePS(icoPath),
		escapePS(desc),
	)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("create shortcut: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, `'`, `''`)
}
