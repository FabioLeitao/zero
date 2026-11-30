//go:build linux

package specmode

import (
	"errors"
	"os"
	"path/filepath"
)

// ReserveDraftDir creates <workspaceRoot>/.zero/specs before any sandboxed
// child starts, so the Linux protected-create monitor has no target to watch
// for .zero and the child gets a read-only bind instead.
// It is idempotent, creates no file, never follows a symlink at .zero or
// .zero/specs, and never changes an existing spec.
func ReserveDraftDir(workspaceRoot string) error {
	if workspaceRoot == "" {
		return errors.New("reserve spec directory: workspace root is empty")
	}

	// Normalize o caminho
	workspaceRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return err
	}

	zeroDir := filepath.Join(workspaceRoot, ".zero")
	specsDir := filepath.Join(zeroDir, "specs")

	// Verifica se .zero ou .zero/specs são symlinks ou arquivos regulares
	// Lstat não segue symlinks
	if fi, err := os.Lstat(zeroDir); err == nil {
		if !fi.IsDir() {
			return errors.New("reserve spec directory: " + zeroDir + " is not a directory")
		}
	}

	if fi, err := os.Lstat(specsDir); err == nil {
		if !fi.IsDir() {
			return errors.New("reserve spec directory: " + specsDir + " is not a directory")
		}
	}

	// MkdirAll é idempotente e não falha se os diretórios já existirem
	if err := os.MkdirAll(zeroDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(specsDir, 0o755); err != nil {
		return err
	}

	return nil
}
