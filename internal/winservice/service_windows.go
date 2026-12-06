//go:build windows

package winservice

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const ServiceName = "PaneHopAgent"

var (
	kernel32                       = windows.NewLazySystemDLL("kernel32.dll")
	procWTSGetActiveConsoleSession = kernel32.NewProc("WTSGetActiveConsoleSessionId")
)

type serviceHandler struct {
	runFn func(ctx context.Context)
}

func (h *serviceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	s <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.runFn(ctx)
	}()

	s <- svc.Status{State: svc.Running, Accepts: accepted}

	for {
		select {
		case <-done:
			s <- svc.Status{State: svc.StopPending}
			return false, 0
		case req := <-r:
			switch req.Cmd {
			case svc.Interrogate:
				s <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				s <- svc.Status{State: svc.StopPending}
				cancel()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
				return false, 0
			}
		}
	}
}

// IsWindowsService reports whether the current process was started by Windows SCM.
func IsWindowsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

// Run runs the provided blocking agent function under Windows Service Control Manager.
func Run(runFn func(ctx context.Context)) error {
	return svc.Run(ServiceName, &serviceHandler{runFn: runFn})
}

func activeConsoleSessionID() uint32 {
	ret, _, _ := procWTSGetActiveConsoleSession.Call()
	return uint32(ret)
}

func buildCommandLine(exe string, args []string) string {
	parts := make([]string, 0, len(args)+2)
	parts = append(parts, syscall.EscapeArg(exe))
	parts = append(parts, "--session-worker")
	for _, a := range args {
		if a == "--session-worker" || a == "-session-worker" {
			continue
		}
		parts = append(parts, syscall.EscapeArg(a))
	}
	return strings.Join(parts, " ")
}

// spawnSystemInSession duplicates the service's LocalSystem token into the target interactive
// console session (Session 1+) so the worker has full access to both WinSta0\Default and
// WinSta0\Winlogon (UAC Secure Desktop & Lock Screen).
func spawnSystemInSession(exe string, args []string, sessionID uint32) (windows.Handle, error) {
	var selfToken windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ALL_ACCESS, &selfToken); err != nil {
		return 0, fmt.Errorf("OpenProcessToken: %w", err)
	}
	defer selfToken.Close()

	var dupToken windows.Token
	if err := windows.DuplicateTokenEx(
		selfToken,
		windows.MAXIMUM_ALLOWED,
		nil,
		windows.SecurityIdentification,
		windows.TokenPrimary,
		&dupToken,
	); err != nil {
		return 0, fmt.Errorf("DuplicateTokenEx: %w", err)
	}
	defer dupToken.Close()

	sid := sessionID
	if err := windows.SetTokenInformation(
		dupToken,
		windows.TokenSessionId,
		(*byte)(unsafe.Pointer(&sid)),
		uint32(unsafe.Sizeof(sid)),
	); err != nil {
		return 0, fmt.Errorf("SetTokenInformation(TokenSessionId=%d): %w", sessionID, err)
	}

	cmdLine, err := windows.UTF16PtrFromString(buildCommandLine(exe, args))
	if err != nil {
		return 0, err
	}
	desktop, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return 0, err
	}

	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Desktop = desktop

	var pi windows.ProcessInformation
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcessAsUser(
		dupToken,
		nil,
		cmdLine,
		nil,
		nil,
		false,
		flags,
		nil,
		nil,
		&si,
		&pi,
	); err != nil {
		return 0, fmt.Errorf("CreateProcessAsUser(session=%d): %w", sessionID, err)
	}
	_ = windows.CloseHandle(pi.Thread)
	return pi.Process, nil
}

func stopProcess(h windows.Handle) {
	if h == 0 {
		return
	}
	_ = windows.TerminateProcess(h, 0)
	_, _ = windows.WaitForSingleObject(h, 3000)
	_ = windows.CloseHandle(h)
}

func processAlive(h windows.Handle) bool {
	if h == 0 {
		return false
	}
	st, _ := windows.WaitForSingleObject(h, 0)
	return st == uint32(windows.WAIT_TIMEOUT)
}

// RunSessionSupervisor runs as a Session-0 LocalSystem Windows Service and supervises a
// SYSTEM-privileged worker inside the active interactive desktop session so UAC Secure Desktop
// and lock screen capture/input work seamlessly.
func RunSessionSupervisor(workerArgs []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return Run(func(ctx context.Context) {
		var workerProc windows.Handle
		var workerSession uint32 = 0xFFFFFFFF
		defer func() {
			stopProcess(workerProc)
		}()

		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()

		ensureWorker := func() {
			sid := activeConsoleSessionID()
			if sid == 0xFFFFFFFF {
				return
			}
			if workerProc != 0 && workerSession == sid && processAlive(workerProc) {
				return
			}
			if workerProc != 0 {
				stopProcess(workerProc)
				workerProc = 0
				workerSession = 0xFFFFFFFF
			}
			proc, spawnErr := spawnSystemInSession(exe, workerArgs, sid)
			if spawnErr != nil {
				log.Printf("[panehop-svc] spawn worker in session %d failed: %v", sid, spawnErr)
				return
			}
			workerProc = proc
			workerSession = sid
			log.Printf("[panehop-svc] started SYSTEM worker in interactive session %d", sid)
		}

		ensureWorker()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				ensureWorker()
			}
		}
	})
}

// Install registers the current executable as an automatic Windows Service.
func Install(args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM (run as Administrator): %w", err)
	}
	defer m.Disconnect()

	if existing, err := m.OpenService(ServiceName); err == nil {
		existing.Close()
		return fmt.Errorf("service %s already exists; run --uninstall-service first", ServiceName)
	}

	s, err := m.CreateService(ServiceName, exe, mgr.Config{
		DisplayName: "PaneHop Remote Desktop Agent",
		Description: "Open-source P2P remote desktop host service for unattended access.",
		StartType:   mgr.StartAutomatic,
	}, args...)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Start()
}

// Uninstall stops and deletes the PaneHopAgent Windows Service.
func Uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect SCM (run as Administrator): %w", err)
	}
	defer m.Disconnect()

	s, err := m.OpenService(ServiceName)
	if err != nil {
		return err
	}
	defer s.Close()

	_, _ = s.Control(svc.Stop)
	time.Sleep(500 * time.Millisecond)
	return s.Delete()
}
