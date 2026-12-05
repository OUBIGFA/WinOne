//go:build windows

package distribution

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const installerScratchMarker = ".winone-installer-work.ini"

// NSIS normally removes PLUGINSDIR itself. An interrupted process cannot run
// that finalizer, so recover only marked workspaces for this installation whose
// exact owning process has exited. Generic system temporary files are ignored.
func cleanupInstallerScratch(r InstallerUpdate) error {
	base, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return err
	}
	var failures []error
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if !entry.IsDir() || !strings.HasPrefix(name, "ns") || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		directory := filepath.Join(base, entry.Name())
		root, err := openUpgradeRoot(directory)
		if err != nil {
			continue
		}
		file, err := openInstalledFile(root, installerScratchMarker)
		if err != nil {
			root.Close()
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(file, 32769))
		file.Close()
		root.Close()
		if readErr != nil || len(raw) > 32768 || len(raw) < 2 || len(raw)%2 != 0 || raw[0] != 0xff || raw[1] != 0xfe {
			continue
		}
		units := make([]uint16, (len(raw)-2)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(raw[2+i*2:])
		}
		values := map[string]string{}
		for _, line := range strings.Split(string(utf16.Decode(units)), "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok {
				values[key] = value
			}
		}
		installation := values["Installation"]
		if resolved, err := filepath.EvalSymlinks(installation); err == nil {
			installation = resolved
		}
		if values["Schema"] != "1" || !sameInstallerPath(installation, r.Installation) || !sameInstallerPath(values["Profile"], r.Profile) {
			continue
		}
		pid, err := strconv.ParseUint(values["PID"], 10, 32)
		if err != nil || pid == 0 {
			failures = append(failures, fmt.Errorf("无法核对安装临时进程：%s", directory))
			continue
		}
		process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
		if err == nil {
			status, waitErr := windows.WaitForSingleObject(process, 0)
			windows.CloseHandle(process)
			if waitErr != nil || status != windows.WAIT_OBJECT_0 {
				continue
			}
		} else if !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			failures = append(failures, fmt.Errorf("无法核对安装临时目录 %s：%w", directory, err))
			continue
		}
		err = removeInstallerTree(directory, func(root *os.Root, name string, directory bool) error {
			parts := strings.Split(name, "/")
			if parts[0] == "payload" {
				if directory {
					return nil
				}
				relative := strings.Join(parts[1:], "/")
				if safeName(relative) && (allowedHistorical(relative) || relative == "manifest.json" || relative == "Uninstall.exe" || relative == "WinOne.lnk") {
					return nil
				}
			}
			if len(parts) == 1 && !directory {
				switch name {
				case installerScratchMarker, "WinOne.Maintenance.exe", "WinOne.Update.exe", "WinOne.Cleanup.exe", "WinOne.Onboarding.exe":
					return nil
				}
				if strings.HasSuffix(strings.ToLower(name), ".dll") {
					return nil
				}
			}
			return fmt.Errorf("安装临时目录含未知文件：%s", name)
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("%s：%w", directory, err))
		}
	}
	return errors.Join(failures...)
}
