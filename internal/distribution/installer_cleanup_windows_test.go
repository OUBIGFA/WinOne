//go:build windows

package distribution

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

func assertNoInstallerHistory(t *testing.T, installation string) {
	t.Helper()
	for _, suffix := range []string{".install-*", ".update*", ".backup-*"} {
		paths, err := filepath.Glob(installation + suffix)
		if err != nil || len(paths) != 0 {
			t.Fatalf("installer retained old-version storage: %v (%v)", paths, err)
		}
	}
}

func TestInstallerCleanupReclaimsInterruptedNSISWorkspace(t *testing.T) {
	r, update := repairFixture(t)
	base := t.TempDir()
	t.Setenv("TEMP", base)
	t.Setenv("TMP", base)
	work := filepath.Join(base, "nsfixture.tmp")
	if err := os.MkdirAll(filepath.Join(work, "payload"), 0700); err != nil {
		t.Fatal(err)
	}
	units := utf16.Encode([]rune("\ufeff[WinOneInstaller]\r\nSchema=1\r\nInstallation=" + r.Installation + "\r\nProfile=" + r.Profile + "\r\nPID=4294967295\r\n"))
	raw := make([]byte, len(units)*2)
	for i, value := range units {
		binary.LittleEndian.PutUint16(raw[i*2:], value)
	}
	if err := os.WriteFile(filepath.Join(work, installerScratchMarker), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "payload", "WinOne.exe"), []byte("old payload"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "WinOne.Maintenance.exe"), []byte("old helper"), 0600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(base, "nsforeign.tmp")
	if err := os.Mkdir(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreign, "keep.txt"), []byte("not ours"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CleanupInstallerHistory(update); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(work); !os.IsNotExist(err) {
		t.Fatal("NSIS payload remains", err)
	}
	if _, err := os.Stat(filepath.Join(foreign, "keep.txt")); err != nil {
		t.Fatal("foreign temporary content changed", err)
	}
}

func TestInstallerCleanupRemovesDownloadedOldInstallers(t *testing.T) {
	r, update := repairFixture(t)
	cache := filepath.Join(r.Profile, "cache", "updates")
	var current string
	for _, text := range []string{"MZ old installer", "MZ current installer"} {
		digest := sha256.Sum256([]byte(text))
		directory := filepath.Join(cache, hex.EncodeToString(digest[:]))
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		current = filepath.Join(directory, "WinOne-setup.exe")
		if err := os.WriteFile(current, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	update.ActiveInstaller = current
	if err := CleanupInstallerHistory(update); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(cache)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(filepath.Dir(current)) {
		t.Fatal("old downloads remain", entries, err)
	}
	update.ActiveInstaller = ""
	if err := CleanupInstallerHistory(update); err != nil {
		t.Fatal(err)
	}
	entries, err = os.ReadDir(cache)
	if err != nil || len(entries) != 0 {
		t.Fatal("uninstall retained downloaded program", entries, err)
	}
}

func TestInstallerCleanupUninstallRemovesInventoryAndPreservesUserFiles(t *testing.T) {
	r, update := repairFixture(t)
	work := r.Installation + ".update-7"
	if _, err := prepareInstallerUpdate(update, work); err != nil {
		t.Fatal(err)
	}
	update.RemoveInstalledPayload = true
	if err := CleanupInstallerHistory(update); err != nil {
		t.Fatal(err)
	}
	assertNoInstallerHistory(t, r.Installation)
	manifest, err := verifyHistoricalPackage(r.PreviousPackage)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range manifest.Files {
		if _, err := os.Stat(filepath.Join(r.Installation, filepath.FromSlash(file.Path))); !os.IsNotExist(err) {
			t.Fatal("uninstall retained program", file.Path, err)
		}
	}
	if raw, err := os.ReadFile(filepath.Join(r.Installation, "notes.txt")); err != nil || string(raw) != "user data" {
		t.Fatal("user file changed", err)
	}
}

func TestInstallerCleanupLongLegacyRuntimePaths(t *testing.T) {
	r, update := repairFixture(t)
	work := r.Installation + ".install-long-path"
	name := filepath.Join(work, "before", "capture", "Ocr", strings.Repeat("runtime-", 18), strings.Repeat("package-", 18), "old.dll")
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	owner, _ := json.Marshal(installerUpdateOwner{r.Installation, r.Profile, r.RegistryKey, r.ShortcutPath})
	if err := os.WriteFile(filepath.Join(work, "owner.json"), owner, 0600); err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(filepath.Join(work, "before"), name)
	if err != nil {
		t.Fatal(err)
	}
	receipt, _ := json.Marshal(installerRepairReceipt{SchemaVersion: 1, Files: []installerRepairFile{{Path: filepath.ToSlash(relative)}}})
	if err := os.WriteFile(filepath.Join(work, "before.json"), receipt, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("old runtime"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CleanupInstallerHistory(update); err != nil {
		t.Fatal(err)
	}
	assertNoInstallerHistory(t, r.Installation)
}

func TestInstallerCleanupLegacyInventoryCompatibility(t *testing.T) {
	directory := os.Getenv("WINONE_LEGACY_INVENTORY")
	if directory == "" {
		t.Skip("optional read-only legacy inventory")
	}
	root, err := openUpgradeRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	manifest, _, err := readInstalledManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	if !validInstallerInventory(manifest) {
		for _, file := range manifest.Files {
			if !allowedHistorical(file.Path) {
				t.Errorf("unsupported legacy program file: %s", file.Path)
			}
		}
		t.Fatal("legacy inventory rejected")
	}
}

func TestCurrentInstallerRepeatedInstallReclaimsBackups(t *testing.T) {
	r, update := repairFixture(t)
	for i := 0; i < 3; i++ {
		if err := InstallCurrentPackage(update); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyInstalled(r.Installation, r.NextPackage); err != nil {
			t.Fatal(err)
		}
		assertNoInstallerHistory(t, r.Installation)
	}
}

func TestCurrentInstallerReclaimsLegacyInstallationCopy(t *testing.T) {
	r, update := repairFixture(t)
	copy := r.Installation + ".backup-20261007-150950"
	if err := os.CopyFS(copy, os.DirFS(r.Installation)); err != nil {
		t.Fatal(err)
	}
	// Full installation copies predate owner.json. Their verified package
	// inventory proves ownership; unrelated notes are never part of that copy.
	if err := os.Rename(filepath.Join(copy, "notes.txt"), filepath.Join(t.TempDir(), "notes.txt")); err != nil {
		t.Fatal(err)
	}
	if err := InstallCurrentPackage(update); err != nil {
		t.Fatal(err)
	}
	assertNoInstallerHistory(t, r.Installation)
}

func TestCurrentInstallerCleanupFailureKeepsCommittedVersionAndRetries(t *testing.T) {
	r, update := repairFixture(t)
	work := r.Installation + ".update-3"
	if _, err := prepareInstallerUpdate(update, work); err != nil {
		t.Fatal(err)
	}
	locked, _ := windows.UTF16PtrFromString(filepath.Join(work, "previous.zip"))
	handle, err := windows.CreateFile(locked, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = InstallCurrentPackage(update)
	windows.CloseHandle(handle)
	if err == nil || !strings.Contains(err.Error(), "清理未完成") {
		t.Fatal("cleanup lock was hidden", err)
	}
	if _, err := VerifyInstalled(r.Installation, r.NextPackage); err != nil {
		t.Fatal("cleanup rolled back committed payload", err)
	}
	if _, err := os.Stat(filepath.Join(work, "owner.json")); err != nil {
		t.Fatal("cleanup discarded retry ownership", err)
	}
	if err := InstallCurrentPackage(update); err != nil {
		t.Fatal(err)
	}
	assertNoInstallerHistory(t, r.Installation)
}

func TestCurrentInstallerRollbackReclaimsOwnScratch(t *testing.T) {
	r, update := repairFixture(t)
	update.CheckStartup = func() error { return errors.New("startup fails") }
	if err := InstallCurrentPackage(update); err == nil {
		t.Fatal("startup failure ignored")
	}
	if _, err := VerifyInstalled(r.Installation, r.PreviousPackage); err != nil {
		t.Fatal(err)
	}
	assertNoInstallerHistory(t, r.Installation)
}

func TestCurrentInstallerRemovesChangedRetiredFilesAndDirectories(t *testing.T) {
	r, update := repairFixture(t)
	name := "capture/Ocr/retired-runtime/old.dll"
	root, err := openUpgradeRoot(r.Installation)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := readInstalledManifest(root)
	root.Close()
	if err != nil {
		t.Fatal(err)
	}
	manifest.Files = append(manifest.Files, File{Path: name, Size: 3, SHA256: strings.Repeat("0", 64)})
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(r.Installation, "manifest.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(r.Installation, filepath.FromSlash(name))), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.Installation, filepath.FromSlash(name)), []byte("interrupted old file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := InstallCurrentPackage(update); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Installation, "capture", "Ocr")); !os.IsNotExist(err) {
		t.Fatal("retired runtime directories remain", err)
	}
	if raw, err := os.ReadFile(filepath.Join(r.Installation, "notes.txt")); err != nil || string(raw) != "user data" {
		t.Fatal("user file changed", err)
	}
	assertNoInstallerHistory(t, r.Installation)
}

func TestInstallerCleanupPreservesUnknownFilesAndLinks(t *testing.T) {
	for _, kind := range []string{"notes", "payload-shaped-extra", "junction"} {
		t.Run(kind, func(t *testing.T) {
			r, update := repairFixture(t)
			work := r.Installation + ".install-test"
			if err := os.Mkdir(work, 0700); err != nil {
				t.Fatal(err)
			}
			owner, _ := json.Marshal(installerUpdateOwner{r.Installation, r.Profile, r.RegistryKey, r.ShortcutPath})
			if err := os.WriteFile(filepath.Join(work, "owner.json"), owner, 0600); err != nil {
				t.Fatal(err)
			}
			if kind == "notes" {
				if err := os.WriteFile(filepath.Join(work, "notes.txt"), []byte("user file"), 0600); err != nil {
					t.Fatal(err)
				}
			} else if kind == "payload-shaped-extra" {
				if err := os.MkdirAll(filepath.Join(work, "before", "capture"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(work, "before", "capture", "my-library.dll"), []byte("user binary"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				// A leaf symlink exercises the same rooted refusal as junctions;
				// the existing installation tests cover real directory junctions.
				if err := os.Symlink(r.Installation, filepath.Join(work, "before")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			if err := CleanupInstallerHistory(update); err == nil {
				t.Fatal("unknown content accepted")
			}
			if _, err := os.Stat(filepath.Join(work, "owner.json")); err != nil {
				t.Fatal("ownership removed", err)
			}
			if _, err := VerifyInstalled(r.Installation, r.PreviousPackage); err != nil {
				t.Fatal("live payload changed", err)
			}
		})
	}
}
