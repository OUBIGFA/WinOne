//go:build windows

package distribution

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Downloaded installers are stored by their SHA-256 below the explicit profile.
// Only that exact layout belongs to setup. The running installer cannot delete
// itself; retain its one current cache entry, while uninstall retains none.
func cleanupInstallerDownloads(r InstallerUpdate) error {
	profile, err := openUpgradeRoot(r.Profile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer profile.Close()
	for _, name := range []string{"cache", "cache/updates"} {
		info, err := profile.Lstat(filepath.FromSlash(name))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("更新缓存不是普通目录：%s", name)
		}
	}
	base := filepath.Join(r.Profile, "cache", "updates")
	root, err := openUpgradeRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		return err
	}
	var failures []error
	for _, entry := range entries {
		digest, err := hex.DecodeString(entry.Name())
		if err != nil || len(digest) != 32 {
			continue
		}
		name := entry.Name()
		if sameInstallerPath(filepath.Join(base, name, "WinOne-setup.exe"), r.ActiveInstaller) {
			continue
		}
		err = func() error {
			info, err := root.Lstat(name)
			if err != nil {
				return err
			}
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return errors.New("更新缓存含目录链接")
			}
			folder, err := root.Open(name)
			if err != nil {
				return err
			}
			files, err := folder.ReadDir(-1)
			folder.Close()
			if err != nil {
				return err
			}
			for _, file := range files {
				relative := name + "/" + file.Name()
				info, err := root.Lstat(filepath.FromSlash(relative))
				if err != nil {
					return err
				}
				if !info.Mode().IsRegular() || (file.Name() != "WinOne-setup.exe" && !(strings.HasPrefix(file.Name(), "download-") && strings.HasSuffix(file.Name(), ".partial"))) {
					return fmt.Errorf("更新缓存含未知文件：%s", relative)
				}
				if file.Name() == "WinOne-setup.exe" {
					if err := verifyCachedInstaller(root, relative, strings.ToLower(name), info.Size()); err != nil {
						return fmt.Errorf("下载缓存校验失败 %s：%w", relative, err)
					}
				}
				if err := probeInstallerDelete(filepath.Join(base, filepath.FromSlash(relative)), false); err != nil {
					return err
				}
			}
			if err := probeInstallerDelete(filepath.Join(base, name), true); err != nil {
				return err
			}
			for _, file := range files {
				if err := root.Remove(filepath.Join(name, file.Name())); err != nil {
					return err
				}
			}
			return root.Remove(name)
		}()
		if err != nil {
			failures = append(failures, fmt.Errorf("%s：%w", filepath.Join(base, name), err))
		}
	}
	return errors.Join(failures...)
}

func verifyCachedInstaller(root *os.Root, name, digest string, size int64) error {
	if size < 2 || size > 512<<20 {
		return errors.New("下载缓存大小无效")
	}
	file, err := openInstalledFile(root, name)
	if err != nil {
		return err
	}
	defer file.Close()
	var magic [2]byte
	if _, err = io.ReadFull(file, magic[:]); err != nil || string(magic[:]) != "MZ" {
		return errors.New("下载缓存不是安装器")
	}
	hash := sha256.New()
	hash.Write(magic[:])
	read, err := io.Copy(hash, io.LimitReader(file, size-1))
	if err != nil {
		return err
	}
	if read != size-2 || hex.EncodeToString(hash.Sum(nil)) != digest {
		return errors.New("下载缓存摘要不匹配")
	}
	return nil
}
