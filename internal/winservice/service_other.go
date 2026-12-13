//go:build !windows

package winservice

import (
	"context"
	"errors"
)

const ServiceName = "PaneHopAgent"

func IsWindowsService() bool                { return false }
func IsInstalled() bool                     { return false }
func IsRunning() bool                       { return false }
func Run(_ func(context.Context)) error     { return errors.New("windows service only supported on Windows") }
func RunSessionSupervisor(_ []string) error { return errors.New("windows service only supported on Windows") }
func Install(_ []string) error              { return errors.New("windows service only supported on Windows") }
func Uninstall() error                      { return errors.New("windows service only supported on Windows") }
func InstallElevated(_ []string) error      { return errors.New("windows service only supported on Windows") }
func UninstallElevated() error              { return errors.New("windows service only supported on Windows") }
