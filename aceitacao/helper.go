// Package aceitacao provides black-box acceptance tests for the zero CLI.
// Tests invoke the binary directly and are marked as pending until implementation.
package aceitacao

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"os/exec"
)

// BinaryPath returns the path to the zero binary under test.
// It uses the ZERO_BINARY env var if set, otherwise looks for ./zero in the repo root.
func BinaryPath(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("ZERO_BINARY"); p != "" {
		return p
	}
	// Find repo root by looking for go.mod
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(file))
	return filepath.Join(repoRoot, "zero")
}

// TempWorkspace creates a temporary workspace directory with isolated HOME/XDG.
func TempWorkspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	t.Setenv("HOME", ws)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(ws, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(ws, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(ws, ".local/share"))
	t.Setenv("APPDATA", filepath.Join(ws, "AppData"))
	t.Setenv("LOCALAPPDATA", filepath.Join(ws, "LocalAppData"))
	return ws
}

// ReportActivity returns the nested activity object from a usage --json report.
func ReportActivity(t *testing.T, report map[string]interface{}) map[string]interface{} {
	t.Helper()
	activity, ok := report["activity"].(map[string]interface{})
	if !ok {
		t.Fatalf("activity not found in report: %v", report)
	}
	return activity
}

// Pendente marks a test as pending for the given task ID.
// The test is skipped with a message that includes the task ID.
// When the task is implemented, the dev must remove this call.
func Pendente(t *testing.T, taskID string) {
	t.Helper()
	t.Skipf("pendente: tarefa %s - remover quando implementado", taskID)
}

// RequireBinary skips the test if the binary doesn't exist.
func RequireBinary(t *testing.T, binary string) {
	t.Helper()
	require.FileExists(t, binary, "binary does not exist at %s", binary)
}

// Command represents a command to run against the binary.
type Command struct {
	binary   string
	args     []string
	env      map[string]string
	dir      string
	stdin    string
	timeout  time.Duration
	ExitCode int
	Stdout   string
	Stderr   string
}

// NewCommand creates a new Command builder.
func NewCommand(t *testing.T, binary string, args ...string) *Command {
	t.Helper()
	require.NotEmpty(t, binary, "binary path not set")
	require.FileExists(t, binary, "binary does not exist")
	return &Command{
		binary:  binary,
		args:    args,
		env:     make(map[string]string),
		timeout: 60 * time.Second,
	}
}

// WithEnv sets an environment variable.
func (c *Command) WithEnv(key, value string) *Command {
	c.env[key] = value
	return c
}

// WithDir sets the working directory.
func (c *Command) WithDir(dir string) *Command {
	c.dir = dir
	return c
}

// WithStdin sets the stdin input.
func (c *Command) WithStdin(input string) *Command {
	c.stdin = input
	return c
}

// WithTimeout sets the command timeout.
func (c *Command) WithTimeout(timeout time.Duration) *Command {
	c.timeout = timeout
	return c
}

// Run executes the command and captures output.
func (c *Command) Run() *Command {
	// Build the command
	cmd := NewExecCommand(c.binary, c.args...)
	cmd.Dir = c.dir
	cmd.Env = append(os.Environ(), c.envSlice()...)
	cmd.Stdin = strings.NewReader(c.stdin)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Run with timeout
	done := make(chan error, 1)
	go func() {
		done <- cmd.Run()
	}()

	select {
	case err := <-done:
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				c.ExitCode = exitErr.ExitCode()
			} else {
				c.ExitCode = -1
			}
		} else {
			c.ExitCode = 0
		}
	case <-time.After(c.timeout):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		c.ExitCode = -1
		c.Stderr = "command timed out after " + c.timeout.String()
		return c
	}

	c.Stdout = stdout.String()
	c.Stderr = stderr.String()
	return c
}

func (c *Command) envSlice() []string {
	var result []string
	for k, v := range c.env {
		result = append(result, k+"="+v)
	}
	return result
}

// NewExecCommand creates an *exec.Cmd for the binary.
// This is separated to allow testing/mocking if needed.
func NewExecCommand(name string, args ...string) *exec.Cmd {
	return exec.Command(name, args...)
}
