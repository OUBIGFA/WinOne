//go:build windows

package distribution

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestOnlineUpdateWaitingProcess(t *testing.T) {
	if os.Getenv("WINONE_UPDATE_WAIT_FIXTURE") != "1" {
		t.Skip("owned wait fixture")
	}
	time.Sleep(2 * time.Second)
}

// This compiles the production handoff functions into a silent fixture. It
// writes no installed files, profile or registry entry. Run on a private desktop.
func TestOnlineUpdateHandoffNSIS(t *testing.T) {
	compiler := os.Getenv("WINONE_NSIS_EXE")
	if compiler == "" {
		t.Skip("explicit isolated NSIS check")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	setup := filepath.Join(dir, "handoff.exe")
	source := filepath.Join(dir, "handoff.nsi")
	script := fmt.Sprintf(`Unicode true
!include LogicLib.nsh
!include FileFunc.nsh
Name "WinOne handoff fixture"
OutFile "%s"
RequestExecutionLevel user
SilentInstall silent
Var WinOneOnlineUpdate
Var WinOneOnlineDirectory
LoadLanguageFile "${NSISDIR}\Contrib\Language files\English.nlf"
LangString OnlineExitFailed 1033 "Update handoff failed"
!include "%s"
Section
  Call WinOneOnlineHandoff
  SetErrorLevel 0
SectionEnd
`, setup, filepath.Join(root, "build", "windows", "online-update.nsh"))
	if err = os.WriteFile(source, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(compiler, "/V2", "/INPUTCHARSET", "UTF8", source).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v %s", err, output)
	}
	if output, err := exec.Command(setup).CombinedOutput(); err != nil {
		t.Fatalf("normal invocation: %v %s", err, output)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestOnlineUpdateWaitingProcess$")
	child.Env = append(os.Environ(), "WINONE_UPDATE_WAIT_FIXTURE=1")
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill() })
	started := time.Now()
	if output, err := exec.Command(setup, fmt.Sprintf("/UPDATEPID=%d", child.Process.Pid)).CombinedOutput(); err != nil {
		t.Fatalf("handoff: %v %s", err, output)
	}
	if time.Since(started) < time.Second {
		t.Fatal("installer returned before the old Host exited")
	}
	if err = child.Wait(); err != nil {
		t.Fatal(err)
	}
	if err = exec.Command(setup, "/UPDATEPID=0").Run(); err == nil {
		t.Fatal("invalid process accepted")
	} else if code, ok := err.(*exec.ExitError); !ok || code.ExitCode() != 4 {
		t.Fatal(err)
	}
}
