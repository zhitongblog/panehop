package tray

// Callbacks connects native tray actions back to the Wails application window.
type Callbacks struct {
	OnShow func()
	OnQuit func()
}

// Start registers the OS system tray / menu bar icon.
func Start(cb Callbacks) {
	startTray(cb)
}

// Stop removes the OS system tray / menu bar icon cleanly on exit.
func Stop() {
	stopTray()
}
