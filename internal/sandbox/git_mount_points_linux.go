//go:build linux

package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

// Bubblewrap creates a missing mount point on the host, and nobody removes it. In
// a write root without a repository that leaves .git/hooks and .git/config, both
// directories, and then git refuses to work there because config is no file.
//
// gitMountPoint removes them after the command. Removing a directory also drops
// the mounts that other sandboxes have on it, and with them the write protection.
// So every sandbox holds a shared lock on the folder of .git while it runs, and
// only the one that can get the lock for itself removes something. The lock is on
// the folder and not on a file of Zero, because sandboxes of other users and with
// another home must see it too.
//
// The same goes for the protected metadata names, such as .zero. A missing one gets
// an empty read-only mount, so a command cannot create it, while the host still can.
type gitMountPoint struct {
	root        *os.File
	metadata    []string // protected names in root
	git         bool
	removeGit   bool
	removeHooks bool
}

const gitMountPointLockWait = 5 * time.Second

// holdGitMountPoints must be called before the mounts are planned. Otherwise
// another sandbox could remove a directory that the plan takes for granted.
func holdGitMountPoints(profile PermissionProfile, wait time.Duration) (held []gitMountPoint, err error) {
	if profile.FileSystem.Kind == FileSystemUnrestricted {
		return nil, nil
	}
	defer func() {
		if err != nil {
			releaseGitMountPoints(held)
			held = nil
		}
	}()
	seen := map[string]bool{}
	for _, root := range profile.FileSystem.WriteRoots {
		path := filepath.Clean(root.Root)
		git := filepath.Join(path, ".git")
		hooks, config := filepath.Join(git, "hooks"), filepath.Join(git, "config")
		if seen[path] {
			continue
		}
		needGit := slices.Contains(root.ReadOnlySubpaths, hooks) && slices.Contains(root.ReadOnlySubpaths, config) &&
			(missingOrEmptyDir(hooks) || missingOrEmptyDir(config))
		needMetadata := slices.ContainsFunc(root.ProtectedMetadataNames, func(name string) bool {
			return missingOrEmptyDir(filepath.Join(path, name))
		})
		if !needGit && !needMetadata {
			continue
		}
		seen[path] = true
		// Behind a link the directories belong to another folder, and a sandbox
		// there must see the lock. A command can point the link anywhere, so
		// nothing is removed through it.
		if info, statErr := os.Lstat(git); needGit && statErr == nil && info.Mode()&os.ModeSymlink != 0 {
			needGit = false
			folder := path
			if resolved, linkErr := filepath.EvalSymlinks(git); linkErr == nil {
				folder = filepath.Dir(resolved)
			}
			dir, lockErr := lockFolder(folder, wait)
			if lockErr != nil {
				return held, lockErr
			}
			if dir != nil {
				held = append(held, gitMountPoint{root: dir})
			}
			if !needMetadata {
				continue
			}
		}
		dir, lockErr := lockFolder(path, wait)
		if lockErr != nil {
			return held, lockErr
		}
		if dir == nil {
			continue
		}
		point := gitMountPoint{root: dir, git: needGit}
		if needMetadata {
			point.metadata = root.ProtectedMetadataNames
		}
		if needGit {
			// What an interrupted run left behind counts as missing.
			point.removeGit = missing(git) || onlyMountPoints(git)
			point.removeHooks = point.removeGit || missing(hooks)
		}
		held = append(held, point)
	}
	return held, nil
}

// lockFolder returns nil when there is nothing to lock: the folder is missing, and
// then the plan leaves it out as well, or its file system has no locks, and then
// nobody removes anything.
func lockFolder(folder string, wait time.Duration) (*os.File, error) {
	dir, err := os.OpenFile(folder, os.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", folder, err)
	}
	if err := lockShared(dir, wait); err != nil {
		_ = dir.Close()
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOSYS) {
			return nil, nil
		}
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = errors.New("another process keeps it locked")
		}
		return nil, fmt.Errorf("lock %s: %w", folder, err)
	}
	return dir, nil
}

// releaseGitMountPoints only ever removes empty directories.
func releaseGitMountPoints(held []gitMountPoint) {
	// A lock without anything to remove can be on the folder of another point,
	// which would then never get the lock for itself.
	for _, point := range held {
		if !point.git && len(point.metadata) == 0 {
			_ = point.root.Close()
		}
	}
	for _, point := range held {
		if !point.git && len(point.metadata) == 0 {
			continue
		}
		if err := unix.Flock(int(point.root.Fd()), unix.LOCK_EX|unix.LOCK_NB); err == nil {
			point.remove()
		}
		_ = point.root.Close()
	}
}

func (point gitMountPoint) remove() {
	root := int(point.root.Fd())
	for _, name := range point.metadata {
		_ = unix.Unlinkat(root, name, unix.AT_REMOVEDIR)
	}
	if !point.git {
		return
	}
	git, err := unix.Openat(root, ".git", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	defer unix.Close(git)
	// Git never makes a directory of this name.
	_ = unix.Unlinkat(git, "config", unix.AT_REMOVEDIR)
	if point.removeHooks {
		_ = unix.Unlinkat(git, "hooks", unix.AT_REMOVEDIR)
	}
	if point.removeGit {
		_ = unix.Unlinkat(root, ".git", unix.AT_REMOVEDIR)
	}
}

func lockShared(dir *os.File, wait time.Duration) error {
	for deadline := time.Now().Add(wait); ; time.Sleep(10 * time.Millisecond) {
		err := unix.Flock(int(dir.Fd()), unix.LOCK_SH|unix.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, unix.EINTR) && (!errors.Is(err, unix.EWOULDBLOCK) || time.Now().After(deadline)) {
			return err
		}
	}
}

func missing(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

func missingOrEmptyDir(path string) bool {
	return missing(path) || emptyDir(path)
}

func emptyDir(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return false
	}
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) == 0
}

// onlyMountPoints reports whether git holds an empty directory config, and
// besides that at most an empty directory hooks.
func onlyMountPoints(git string) bool {
	info, err := os.Lstat(git)
	if err != nil || !info.IsDir() {
		return false
	}
	entries, err := os.ReadDir(git)
	if err != nil || !emptyDir(filepath.Join(git, "config")) {
		return false
	}
	for _, entry := range entries {
		if entry.Name() != "config" && (entry.Name() != "hooks" || !emptyDir(filepath.Join(git, "hooks"))) {
			return false
		}
	}
	return true
}
