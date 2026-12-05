//go:build windows

package distribution

import (
	"archive/zip"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/windows"
	"winone/internal/configjson"
)

// CleanupInstallerHistory reclaims superseded installer-owned storage. Callers
// must hold the installation maintenance lease and have committed installation
// or prepared uninstall. Ownership is established from records, never just a
// directory prefix. Cleanup errors retain metadata for the next attempt.
func CleanupInstallerHistory(r InstallerUpdate) error {
	if !filepath.IsAbs(r.Installation) || !filepath.IsAbs(r.Profile) || !filepath.IsAbs(r.ShortcutPath) || r.RegistryKey == "" {
		return errors.New("安装清理需要完整的绝对路径和登记归属")
	}
	resolved, err := filepath.EvalSymlinks(r.Installation)
	if err != nil {
		return err
	}
	r.Installation = resolved
	if r.RemoveInstalledPayload {
		// Remove payload before its historical inventories. An interrupted
		// removal can retry with the same ownership records still available.
		if err := removeInventoriedInstallation(r, installerOwnedInventories(r)); err != nil {
			return err
		}
	}
	paths, err := installerHistoryPaths(r.Installation)
	if err != nil {
		return err
	}
	var failures []error
	for _, directory := range paths {
		owned, err := installerHistoryOwned(r, directory)
		if err == nil && !owned {
			continue // A similarly named unrelated folder grants no delete authority.
		}
		if err == nil {
			err = removeInstallerHistory(r, directory)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("旧版本清理未完成 %s：%w", directory, err))
		}
	}
	if err := cleanupInstallerDownloads(r); err != nil {
		failures = append(failures, fmt.Errorf("更新下载缓存清理未完成：%w", err))
	}
	if err := cleanupInstallerScratch(r); err != nil {
		failures = append(failures, fmt.Errorf("安装临时文件清理未完成：%w", err))
	}
	return errors.Join(failures...)
}

// Uninstall consumes current and historical inventories before reclaiming the
// records themselves. This also removes retired files omitted by today's NSIS
// macros. Unknown user files remain outside every inventory.
func removeInventoriedInstallation(r InstallerUpdate, inventories []Manifest) error {
	root, err := openUpgradeRoot(r.Installation)
	if err != nil {
		return err
	}
	defer root.Close()
	names := map[string]string{}
	for _, manifest := range inventories {
		for _, file := range manifest.Files {
			names[strings.ToLower(file.Path)] = file.Path
		}
	}
	var files []string
	plan := UpgradePlan{}
	for _, name := range names {
		plan.Files = append(plan.Files, UpgradeFile{Path: name, NextSHA256: "removed"})
		file, err := openInstalledFile(root, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err = file.Close(); err != nil {
			return err
		}
		if err = probeInstallerDelete(filepath.Join(r.Installation, filepath.FromSlash(name)), false); err != nil {
			return err
		}
		files = append(files, name)
	}
	sort.Strings(files)
	for _, name := range files {
		if err = root.Remove(filepath.FromSlash(name)); err != nil {
			return err
		}
	}
	return removeRolledBackDirectories(root, plan)
}

func installerHistoryPaths(installation string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Dir(installation))
	if err != nil {
		return nil, err
	}
	base := strings.ToLower(filepath.Base(installation))
	var paths []string
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if name == base+".update" || strings.HasPrefix(name, base+".update-") ||
			strings.HasPrefix(name, base+".install-") || strings.HasPrefix(name, base+".backup-") {
			paths = append(paths, filepath.Join(filepath.Dir(installation), entry.Name()))
		}
	}
	return paths, nil
}

func sameInstallerPath(a, b string) bool {
	return filepath.IsAbs(a) && filepath.IsAbs(b) && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func installerHistoryOwned(r InstallerUpdate, directory string) (bool, error) {
	if !sameInstallerPath(filepath.Dir(directory), filepath.Dir(r.Installation)) || sameInstallerPath(directory, r.Installation) {
		return false, errors.New("恢复目录不在安装目录旁")
	}
	root, err := openUpgradeRoot(directory)
	if err != nil {
		return false, err
	}
	defer root.Close()
	if _, err := root.Lstat("owner.json"); err == nil {
		var owner installerUpdateOwner
		if err = readUpgradeMetadata(directory, "owner.json", &owner); err != nil {
			return false, err
		}
		if !sameInstallerPath(owner.Installation, r.Installation) || !sameInstallerPath(owner.Profile, r.Profile) ||
			!strings.EqualFold(owner.RegistryKey, r.RegistryKey) || !sameInstallerPath(owner.ShortcutPath, r.ShortcutPath) {
			return false, errors.New("恢复记录的安装归属不匹配，已保留")
		}
		return true, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	// Older self-contained installers only wrote before.json. Its binding is
	// sufficient even when a process died before writing complete.json.
	if _, err := root.Lstat("before.json"); err == nil {
		var before installerRepairReceipt
		if err = readUpgradeMetadata(directory, "before.json", &before); err != nil {
			return false, err
		}
		if before.SchemaVersion != 1 || !sameInstallerPath(before.Installation, r.Installation) ||
			!sameInstallerPath(before.Profile, r.Profile) || !sameInstallerPath(before.Shortcut, r.ShortcutPath) {
			return false, errors.New("旧备份归属不匹配，已保留")
		}
		return true, nil
	}
	if strings.HasPrefix(strings.ToLower(filepath.Base(directory)), strings.ToLower(filepath.Base(r.Installation))+".backup-") {
		manifest, _, err := readInstalledManifest(root)
		if err != nil {
			return false, err
		}
		if !validInstallerInventory(manifest) {
			return false, errors.New("旧程序副本缺少有效的 WinOne 清单")
		}
		return true, nil
	}
	// Do not turn damaged legacy metadata into a prerequisite for program
	// replacement, but do expose the unfinished cleanup after that replacement.
	return false, errors.New("无法确认历史目录归属，已保留")
}

func validInstallerInventory(m Manifest) bool {
	if m.SchemaVersion != 1 || m.Product != "WinOne" || m.Platform != "windows-x64" || len(m.Files) == 0 || len(m.Files) > 8191 {
		return false
	}
	seen := map[string]bool{}
	for _, file := range m.Files {
		key := strings.ToLower(file.Path)
		digest, err := hex.DecodeString(file.SHA256)
		if !safeName(file.Path) || !allowedHistorical(file.Path) || seen[key] || err != nil || len(digest) != 32 || file.Size < 0 || file.Size > maxFileBytes {
			return false
		}
		seen[key] = true
	}
	return true
}

// Inventories are also used to remove old payloads after a lost live manifest.
// Failed ownership checks are reported by final cleanup, not used as authority.
func installerOwnedInventories(r InstallerUpdate) []Manifest {
	var manifests []Manifest
	read := func(directory string) {
		root, err := openUpgradeRoot(directory)
		if err != nil {
			return
		}
		defer root.Close()
		manifest, _, err := readInstalledManifest(root)
		if err == nil && validInstallerInventory(manifest) {
			manifests = append(manifests, manifest)
		}
	}
	read(r.Installation)
	paths, _ := installerHistoryPaths(r.Installation)
	for _, directory := range paths {
		owned, err := installerHistoryOwned(r, directory)
		if err != nil || !owned {
			continue
		}
		for _, part := range []string{".", "before", "backup", "payload"} {
			read(filepath.Join(directory, part))
		}
		var before installerRepairReceipt
		if readUpgradeMetadata(directory, "before.json", &before) == nil && before.SchemaVersion == 1 {
			m := Manifest{SchemaVersion: 1, Product: "WinOne", Platform: "windows-x64"}
			for _, file := range before.Files {
				if safeName(file.Path) && allowedHistorical(file.Path) {
					m.Files = append(m.Files, File{Path: file.Path})
				}
			}
			manifests = append(manifests, m)
		}
	}
	return manifests
}

// removeInstallerHistory checks the entire tree before the first removal. It
// uses rooted, individual operations, refuses links and probes delete access.
// Metadata is last so locks/permission failures remain identifiable on retry.
func removeInstallerHistory(r InstallerUpdate, directory string) error {
	owned, err := installerHistoryOwned(r, directory)
	if err != nil || !owned {
		return errors.Join(errors.New("不能清理未确认的安装备份"), err)
	}
	legacy := strings.HasPrefix(strings.ToLower(filepath.Base(directory)), strings.ToLower(filepath.Base(r.Installation))+".backup-")
	allowedFiles := map[string]string{}
	if legacy {
		root, err := openUpgradeRoot(directory)
		if err != nil {
			return err
		}
		manifest, _, err := readInstalledManifest(root)
		root.Close()
		if err != nil {
			return err
		}
		for _, file := range manifest.Files {
			allowedFiles[strings.ToLower(file.Path)] = file.SHA256
		}
		allowedFiles["manifest.json"] = ""
		allowedFiles["uninstall.exe"] = ""
	} else {
		// Payload-shaped names alone do not make an extra file disposable.
		// Bind backup contents to actual manifests/receipts before reclamation.
		allowedFiles = installerHistoryFiles(r, directory)
	}
	return removeInstallerTree(directory, func(root *os.Root, name string, directory bool) error {
		if legacy && !directory {
			want, ok := allowedFiles[strings.ToLower(name)]
			if !ok {
				return fmt.Errorf("旧副本包含未登记文件：%s", name)
			}
			if want != "" {
				hash, err := upgradeFileHash(root, name)
				if err != nil || hash != want {
					return fmt.Errorf("旧副本文件已变化：%s：%w", name, errors.Join(err, errors.New("哈希不匹配")))
				}
			}
		} else if !legacy {
			parts := strings.SplitN(name, "/", 2)
			if len(parts) == 2 && (parts[0] == "before" || parts[0] == "backup" || parts[0] == "payload") && !directory {
				if _, ok := allowedFiles[strings.ToLower(parts[1])]; !ok {
					return fmt.Errorf("备份含未登记文件：%s", name)
				}
			} else if !installerScratchPath(name, directory) {
				return fmt.Errorf("备份含未登记内容：%s", name)
			}
		}
		return nil
	})
}

func installerHistoryFiles(r InstallerUpdate, directory string) map[string]string {
	files := map[string]string{}
	for _, name := range []string{"manifest.json", "Uninstall.exe", ".winone-pending", ".winone-recovery.ini", "previous-shortcut", "backup-complete.json", ".backup-complete.tmp", "registration.json", "shortcut.json"} {
		files[strings.ToLower(name)] = ""
	}
	add := func(manifest Manifest) {
		if validInstallerInventory(manifest) {
			for _, file := range manifest.Files {
				files[strings.ToLower(file.Path)] = file.SHA256
			}
		}
	}
	for _, path := range []string{r.Installation, filepath.Join(directory, "before"), filepath.Join(directory, "backup"), filepath.Join(directory, "payload")} {
		root, err := openUpgradeRoot(path)
		if err != nil {
			continue
		}
		manifest, _, err := readInstalledManifest(root)
		root.Close()
		if err == nil {
			add(manifest)
		}
	}
	var before installerRepairReceipt
	if readUpgradeMetadata(directory, "before.json", &before) == nil && before.SchemaVersion == 1 {
		for _, file := range before.Files {
			if safeName(file.Path) && allowedHistorical(file.Path) {
				files[strings.ToLower(file.Path)] = file.Before
			}
		}
	}
	root, err := openUpgradeRoot(directory)
	if err != nil {
		return files
	}
	defer root.Close()
	// Interrupted preparation can precede before.json; read only its archived
	// manifest, without hashing gigabytes of immutable recovery payload again.
	for _, name := range []string{"current.zip", "previous.zip", "next.zip"} {
		file, err := openInstalledFile(root, name)
		if err != nil {
			continue
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			continue
		}
		archive, err := zip.NewReader(file, info.Size())
		if err == nil {
			for _, entry := range archive.File {
				if entry.Name != "manifest.json" || entry.UncompressedSize64 > 4<<20 {
					continue
				}
				stream, err := entry.Open()
				if err != nil {
					continue
				}
				raw, err := io.ReadAll(io.LimitReader(stream, (4<<20)+1))
				stream.Close()
				var manifest Manifest
				if err == nil && len(raw) <= 4<<20 && configjson.DecodeObject(raw, &manifest) == nil {
					add(manifest)
				}
			}
		}
		file.Close()
	}
	return files
}

func removeInstallerTree(directory string, validate func(*os.Root, string, bool) error) error {
	// os.Root holds its directory without delete sharing on Windows. Probe
	// before opening our own handle, then close it before removing the root.
	if err := probeInstallerDelete(directory, true); err != nil {
		return err
	}
	root, err := openUpgradeRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	var files, directories []string
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := root.Lstat(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return fmt.Errorf("安装目录含链接或特殊文件：%s", name)
		}
		if name == "." {
			return nil
		}
		if err := validate(root, name, info.IsDir()); err != nil {
			return err
		}
		if err := probeInstallerDelete(filepath.Join(directory, filepath.FromSlash(name)), info.IsDir()); err != nil {
			return err
		}
		if info.IsDir() {
			directories = append(directories, name)
		} else {
			files = append(files, name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	priority := func(name string) int {
		switch name {
		case "owner.json", ".winone-installer-work.ini":
			return 3
		case "before.json", "manifest.json":
			return 2
		}
		return 0
	}
	sort.SliceStable(files, func(i, j int) bool { return priority(files[i]) < priority(files[j]) })
	// Keep the ownership record until all subdirectories have disappeared.
	remove := func(name string) error { return root.Remove(filepath.FromSlash(name)) }
	for _, name := range files {
		if priority(name) == 0 {
			if err = remove(name); err != nil {
				return err
			}
		}
	}
	sort.Slice(directories, func(i, j int) bool { return len(directories[i]) > len(directories[j]) })
	for _, name := range directories {
		if err = remove(name); err != nil {
			return err
		}
	}
	for _, name := range files {
		if priority(name) != 0 {
			if err = remove(name); err != nil {
				return err
			}
		}
	}
	if err = root.Close(); err != nil {
		return err
	}
	return os.Remove(directory)
}

func installerScratchPath(name string, directory bool) bool {
	parts := strings.Split(name, "/")
	switch parts[0] {
	case "before", "backup", "payload":
		if len(parts) == 1 {
			return directory
		}
		relative := strings.Join(parts[1:], "/")
		if directory {
			return true
		}
		if safeName(relative) && allowedHistorical(relative) {
			return true
		}
		switch relative {
		case "manifest.json", "Uninstall.exe", ".winone-pending", ".winone-recovery.ini", "previous-shortcut", "backup-complete.json", ".backup-complete.tmp", "registration.json", "shortcut.json":
			return true
		}
		return false
	case "owner.json", "before.json", "complete.json", ".before.json.tmp", ".complete.json.tmp", "current.zip", "previous.zip", "next.zip", "journal.json", ".journal.json.tmp", ".winone-pending", "profile-check.json":
		return len(parts) == 1 && !directory
	}
	// These names are generated only by startup probes using isolated settings.
	for _, prefix := range []string{"capture-probe-", "wintray-probe-", "always-on-top-probe-", "stroke-probe-", "desktop-probe-", "mygo-desktop-probe-", "native-probe-"} {
		if strings.HasPrefix(parts[0], prefix) {
			return true
		}
	}
	return false
}

func probeInstallerDelete(name string, directory bool) error {
	// Old Python/runtime trees can exceed MAX_PATH. Match os.Root's extended
	// path handling rather than depending on a helper executable's manifest.
	if !strings.HasPrefix(name, `\\?\`) {
		if strings.HasPrefix(name, `\\`) {
			name = `\\?\UNC\` + name[2:]
		} else {
			name = `\\?\` + name
		}
	}
	pointer, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	flags := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if directory {
		flags |= windows.FILE_FLAG_BACKUP_SEMANTICS
	}
	handle, err := windows.CreateFile(pointer, windows.DELETE|windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return fmt.Errorf("无法删除 %s：%w", name, err)
	}
	defer windows.CloseHandle(handle)
	var info windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(handle, &info); err != nil {
		return err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_READONLY) != 0 {
		return fmt.Errorf("文件为只读或目录链接：%s", name)
	}
	return nil
}
