//go:build windows

package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"winone/internal/updates"
)

// A development or second installation must not update the registered product
// or its real profile. The installer also rechecks registration before writing.
func validateOnlineInstallation(executable, profile string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\WinOne`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return &updates.CheckError{Code: "installation_required"}
	}
	defer key.Close()
	registered, _, err := key.GetStringValue("InstallLocation")
	if err != nil {
		return err
	}
	same := func(a, b string) bool {
		first, e1 := filepath.EvalSymlinks(a)
		second, e2 := filepath.EvalSymlinks(b)
		return e1 == nil && e2 == nil && strings.EqualFold(first, second)
	}
	if !same(registered, filepath.Dir(executable)) || !same(profile, filepath.Join(os.Getenv("LOCALAPPDATA"), "WinOne")) {
		return &updates.CheckError{Code: "installation_required"}
	}
	return nil
}

func onlineInstallerCommand(installer, installation string, pid int) (*exec.Cmd, error) {
	if pid <= 0 || !filepath.IsAbs(installer) || !filepath.IsAbs(installation) || strings.ContainsAny(installation, "\"\r\n\x00") {
		return nil, errors.New("invalid update handoff")
	}
	command := exec.Command(installer)
	// NSIS requires /D to be last and unquoted even when it contains spaces.
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: syscall.EscapeArg(installer) + fmt.Sprintf(" /UPDATEPID=%d /D=", pid) + installation}
	command.Dir = filepath.Dir(installer)
	return command, nil
}
func startOnlineInstaller(installer, installation string, pid int, closeModules func() error) error {
	command, err := onlineInstallerCommand(installer, installation, pid)
	if err != nil {
		return err
	}
	if err = command.Start(); err != nil {
		return err
	}
	// Setup is waiting for this Host, so no installed files can change yet.
	// If a module refuses to close, stop only this owned setup process.
	if err = closeModules(); err != nil {
		stopErr := command.Process.Kill()
		_ = command.Wait()
		return errors.Join(err, stopErr)
	}
	return command.Process.Release()
}
