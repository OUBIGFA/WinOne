//go:build windows

package main

import (
	"strings"
	"testing"
)

func TestOnlineInstallerUsesExplicitDirectoryAndExitHandoff(t *testing.T) {
	command, err := onlineInstallerCommand(`C:\Update cache\WinOne-setup.exe`, `D:\Apps with spaces\WinOne`, 123)
	if err != nil {
		t.Fatal(err)
	}
	want := `"C:\Update cache\WinOne-setup.exe" /UPDATEPID=123 /D=D:\Apps with spaces\WinOne`
	if command.SysProcAttr.CmdLine != want {
		t.Fatalf("command: %s", command.SysProcAttr.CmdLine)
	}
	if strings.Contains(command.SysProcAttr.CmdLine, "/S") {
		t.Fatal("installation failure would be hidden")
	}
	if _, err = onlineInstallerCommand(`C:\update.exe`, `D:\Bad"directory`, 123); err == nil {
		t.Fatal("ambiguous directory accepted")
	}
}
