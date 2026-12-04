package tray

// ServiceMenuItem describes one service row rendered in the Windows System Tray submenus.
type ServiceMenuItem struct {
	ID             string
	Label          string
	Running        bool
	StartupEnabled bool
	StartupAllowed bool
	MissingDeps    bool
}

// Callbacks wires Windows System Tray menu clicks into the daemon.
type Callbacks struct {
	DashboardURL           string
	OnInstallDesktop       func()
	IsStartupEnabled       func() bool
	OnToggleStartup        func(enable bool)
	ListServices           func() []ServiceMenuItem
	OnStartService         func(id string)
	OnStopService          func(id string)
	OnStartAllServices     func()
	OnStopAllServices      func()
	OnToggleServiceStartup func(id string, enable bool)
	OnQuit                 func()
}
