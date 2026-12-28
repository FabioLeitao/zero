package buildlocal

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// gitIn runs git in dir with a hermetic configuration (no signing, no user
// config, a fixed identity).
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	cmd.Env = hermeticEnv(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func hermeticEnv(t *testing.T) []string {
	t.Helper()
	home := t.TempDir()
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_SYSTEM=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture builds an "upstream" repo tagged v1.0.0 and a fork clone one commit
// ahead of it that carries a single patch file, p/alpha.txt.
func fixture(t *testing.T) (work string, upstreamSHA8 string) {
	t.Helper()
	root := t.TempDir()
	up := filepath.Join(root, "up")
	work = filepath.Join(root, "work")
	for _, d := range []string{up, work} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, up, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(up, "a.txt"), "1\n")
	gitIn(t, up, "add", ".")
	gitIn(t, up, "commit", "-q", "-m", "one")
	gitIn(t, up, "tag", "v1.0.0")
	upstreamSHA8 = gitIn(t, up, "rev-parse", "--short=8", "HEAD")

	gitIn(t, work, "init", "-q", "-b", "main")
	gitIn(t, work, "remote", "add", "upstream", up)
	gitIn(t, work, "remote", "add", "origin", up)
	gitIn(t, work, "fetch", "-q", "--tags", "upstream")
	gitIn(t, work, "reset", "-q", "--hard", "upstream/main")
	writeFile(t, filepath.Join(work, "p", "alpha.txt"), "patch\n")
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "alpha patch")
	return work, upstreamSHA8
}

// runScript runs the build script with the fork clone and label table given.
// It returns stdout, stderr and the exit code.
func runScript(t *testing.T, work, labels string, args ...string) (string, string, int) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "zero-databoar-build"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Env = append(hermeticEnv(t), "ZERO_REPO="+work, "ZERO_DATABOAR_LABELS="+labels)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run script: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

func requireTools(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the build script is bash for Linux and macOS")
	}
	for _, tool := range []string{"bash", "git", "timeout"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not available", tool)
		}
	}
}

func TestBuildScriptVersionCarriesTheLabelOfAPatchStillOnlyOnTheFork(t *testing.T) {
	requireTools(t)
	work, upSHA := fixture(t)
	labels := filepath.Join(t.TempDir(), "labels.tsv")
	writeFile(t, labels, "alpha:\np/alpha.txt\n")
	refSHA := gitIn(t, work, "rev-parse", "--short=8", "HEAD")

	stdout, stderr, code := runScript(t, work, labels, "--ref", "main", "--print-version")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	want := "1.0.0+up.0." + upSHA + ".databoar." + refSHA + ".alpha"
	if got := strings.TrimSpace(stdout); got != want {
		t.Fatalf("version = %q, want %q", got, want)
	}
}

func TestBuildScriptRefusesAPathNoLabelOwnsAndCheckLabelsNamesIt(t *testing.T) {
	requireTools(t)
	work, _ := fixture(t)
	writeFile(t, filepath.Join(work, "other.txt"), "x\n")
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "an unowned path")
	labels := filepath.Join(t.TempDir(), "labels.tsv")
	writeFile(t, labels, "alpha:\np/alpha.txt\n")

	if _, stderr, code := runScript(t, work, labels, "--ref", "main", "--print-version"); code != 4 {
		t.Fatalf("print-version exit = %d, want 4\n%s", code, stderr)
	}
	stdout, stderr, code := runScript(t, work, labels, "--ref", "main", "--check-labels")
	if code != 4 {
		t.Fatalf("check-labels exit = %d, want 4\n%s", code, stderr)
	}
	if strings.TrimSpace(stdout) != "other.txt" {
		t.Fatalf("check-labels stdout = %q, want the path to add (other.txt)", stdout)
	}

	// Once the table names the path (here as a process file), the same ref closes.
	writeFile(t, labels, "alpha:\np/alpha.txt\n\nignore:\nother.txt\n")
	if _, stderr, code := runScript(t, work, labels, "--ref", "main", "--check-labels"); code != 0 {
		t.Fatalf("check-labels exit = %d, want 0 after the table names the path\n%s", code, stderr)
	}
}

func TestBuildScriptFailsMainWhenALabelWasAbsorbedUpstream(t *testing.T) {
	requireTools(t)
	work, _ := fixture(t)
	labels := filepath.Join(t.TempDir(), "labels.tsv")
	// a.txt is identical on upstream and the fork: the label owns nothing the fork still carries.
	writeFile(t, labels, "alpha:\np/alpha.txt\nbeta:\na.txt\n")
	if _, stderr, code := runScript(t, work, labels, "--ref", "main", "--print-version"); code != 6 {
		t.Fatalf("exit = %d, want 6 (absorbed label)\n%s", code, stderr)
	}
}

// runEnv is runScript with extra environment variables.
func runEnv(t *testing.T, work, labels string, env []string, args ...string) (string, int) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "zero-databoar-build"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Env = append(hermeticEnv(t), "ZERO_REPO="+work, "ZERO_DATABOAR_LABELS="+labels)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run script: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return string(out), code
}

// branchFixture is fixture on a work branch "task", with a label for the patch.
func branchFixture(t *testing.T) (work, labels string) {
	t.Helper()
	requireTools(t)
	work, _ = fixture(t)
	gitIn(t, work, "switch", "-q", "-c", "task")
	labels = filepath.Join(t.TempDir(), "labels.tsv")
	writeFile(t, labels, "alpha:\np/alpha.txt\n")
	return work, labels
}

var testBuild = []string{"ZERO_DATABOAR_TEST_MODE=1"}

// D2.12-1
func TestBuildScriptRunsNoDestructiveOrCopyingCommand(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "scripts", "zero-databoar-build"))
	if err != nil {
		t.Fatal(err)
	}
	banned := regexp.MustCompile(`\bworktree\b|ZERO_DATABOAR_WT.*=.*zero-worktrees|\bcp -a\b|\brsync\b|\bgit(_r)? clone\b|reset\b.*--hard|clean -f|\bgit(_r)? stash\b`)
	for n, line := range strings.Split(string(raw), "\n") {
		code := strings.TrimSpace(line)
		if strings.HasPrefix(code, "#") || strings.HasPrefix(code, "echo ") {
			continue
		}
		if banned.MatchString(code) {
			t.Errorf("line %d: %s", n+1, code)
		}
	}
}

// D2.12-2
func TestBuildScriptRejectsTheRemovedWorktreeVariable(t *testing.T) {
	work, labels := branchFixture(t)
	out, code := runEnv(t, work, labels, []string{"ZERO_DATABOAR_WT=" + t.TempDir()}, "--ref", "main", "--print-version")
	if code != 2 || !strings.Contains(out, "worktree builds were removed") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

// D2.12-3
func TestBuildScriptRefusesADirtyTrackedTree(t *testing.T) {
	work, labels := branchFixture(t)
	writeFile(t, filepath.Join(work, "a.txt"), "dirty\n")
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main", "--no-install")
	if code != 3 || !strings.Contains(out, "a.txt") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := gitIn(t, work, "branch", "--show-current"); got != "task" {
		t.Fatalf("branch %q", got)
	}
}

// D2.12-4
func TestBuildScriptRefusesADetachedHead(t *testing.T) {
	work, labels := branchFixture(t)
	gitIn(t, work, "switch", "-q", "--detach")
	head := gitIn(t, work, "rev-parse", "HEAD")
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main", "--no-install")
	if code != 3 || !strings.Contains(out, "detached HEAD") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := gitIn(t, work, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved to %s", got)
	}
}

// D2.12-5
func TestBuildScriptBuildsALocalBranchAndReturns(t *testing.T) {
	work, labels := branchFixture(t)
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main", "--no-install")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := gitIn(t, work, "branch", "--show-current"); got != "task" {
		t.Fatalf("branch %q", got)
	}
	if log := gitIn(t, work, "reflog", "-n", "3", "HEAD"); !strings.Contains(log, "moving from task to main") {
		t.Fatalf("build did not switch to main:\n%s", log)
	}
	if got := gitIn(t, work, "branch", "--list", "zero-databoar-build/*"); got != "" {
		t.Fatalf("unexpected temporary branch %q", got)
	}
}

// D2.12-6
func TestBuildScriptKeepsATemporaryBranchForALooseRef(t *testing.T) {
	work, labels := branchFixture(t)
	sha := gitIn(t, work, "rev-parse", "HEAD")
	out, code := runEnv(t, work, labels, testBuild, "--ref", sha, "--no-install")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := gitIn(t, work, "branch", "--show-current"); got != "task" {
		t.Fatalf("branch %q", got)
	}
	if got := gitIn(t, work, "rev-parse", "zero-databoar-build/"+sha[:8]); got != sha {
		t.Fatalf("temporary branch at %s", got)
	}
}

// D2.12-7 and D2.12-8
func TestBuildScriptRestoresTheBranchWhenAStepFails(t *testing.T) {
	for _, step := range []string{"build", "smoke", "stamp", "govuln", "gosec", "sandbox", "install"} {
		t.Run(step, func(t *testing.T) {
			work, labels := branchFixture(t)
			env := append([]string{"ZERO_DATABOAR_TEST_FAIL_AT=" + step, "ZERO_DATABOAR_DEST=" + filepath.Join(t.TempDir(), "zero")}, testBuild...)
			out, code := runEnv(t, work, labels, env, "--ref", "main")
			if code == 0 || !strings.Contains(out, "forced failure after step "+step) {
				t.Fatalf("exit %d: %s", code, out)
			}
			if got := gitIn(t, work, "branch", "--show-current"); got != "task" {
				t.Fatalf("branch %q", got)
			}
			if got := gitIn(t, work, "status", "--porcelain", "--untracked-files=no"); got != "" {
				t.Fatalf("tracked files changed: %s", got)
			}
		})
	}
}

// D2.12-9 and D2.12-10
func TestBuildScriptReadsTheLabelTableFromTheRef(t *testing.T) {
	requireTools(t)
	work, _ := fixture(t)
	writeFile(t, filepath.Join(work, "build", "patch-labels.tsv"), "fromref:\np/alpha.txt\nignore:\nbuild\n")
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "table")
	gitIn(t, work, "switch", "-q", "-c", "task", "upstream/main")
	out, code := runEnv(t, work, "", nil, "--ref", "main", "--print-version")
	if code != 0 || !strings.Contains(out, ".fromref") {
		t.Fatalf("exit %d: %s", code, out)
	}
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "zero-databoar", "patch-labels.tsv"), "old:\np/alpha.txt\n")
	out, code = runEnv(t, work, "", []string{"HOME=" + home}, "--ref", "upstream/main", "--print-version")
	if code != 3 || !strings.Contains(out, "label table missing") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

// D2.12-11
func TestBuildScriptInstallsWithABackupAndPrintsTheRollback(t *testing.T) {
	work, labels := branchFixture(t)
	dest := filepath.Join(t.TempDir(), "zero")
	writeFile(t, dest, "old\n")
	out, code := runEnv(t, work, labels, append([]string{"ZERO_DATABOAR_DEST=" + dest}, testBuild...), "--ref", "main")
	if code != 0 || !strings.Contains(out, "rollback: mv '"+dest+".bak-") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if backups, _ := filepath.Glob(dest + ".bak-*"); len(backups) != 1 {
		t.Fatalf("backups: %v", backups)
	}
	if got := gitIn(t, work, "status", "--porcelain", "--untracked-files=no"); got != "" {
		t.Fatalf("tracked files changed: %s", got)
	}
}

// A --no-install build must not write over the installed sandbox companion,
// which ~/.local/bin links to inside the clone.
func TestBuildScriptNoInstallLeavesTheCompanionInTheCloneAlone(t *testing.T) {
	work, labels := branchFixture(t)
	writeFile(t, filepath.Join(work, ".git", "info", "exclude"), "zero-linux-sandbox\n")
	writeFile(t, filepath.Join(work, "zero-linux-sandbox"), "installed\n")
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main", "--no-install")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	got, err := os.ReadFile(filepath.Join(work, "zero-linux-sandbox"))
	if err != nil || string(got) != "installed\n" {
		t.Fatalf("companion changed: %q %v", got, err)
	}
}

func TestBuildScriptRefusesUntrackedSources(t *testing.T) {
	work, labels := branchFixture(t)
	writeFile(t, filepath.Join(work, "p", "extra.go"), "package p\n")
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main", "--no-install")
	if code != 3 || !strings.Contains(out, "p/extra.go") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := gitIn(t, work, "branch", "--show-current"); got != "task" {
		t.Fatalf("branch %q", got)
	}
}

// A hook that fails, or a signal during the switch, must not leave the clone on the build branch.
func TestBuildScriptRestoresTheBranchWhenTheSwitchIsDisturbed(t *testing.T) {
	for name, body := range map[string]string{
		"failing hook": "exit 1",
		"signal":       "kill -TERM $(ps -o ppid= -p $PPID); sleep 1",
	} {
		t.Run(name, func(t *testing.T) {
			work, labels := branchFixture(t)
			hook := filepath.Join(work, ".git", "hooks", "post-checkout")
			writeFile(t, hook, "#!/bin/sh\n[ -e .git/fired ] && exit 0\n: > .git/fired\n"+body+"\n")
			if err := os.Chmod(hook, 0o755); err != nil {
				t.Fatal(err)
			}
			env := append([]string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_0=.git/hooks"}, testBuild...)
			out, code := runEnv(t, work, labels, env, "--ref", "main", "--no-install")
			if code == 0 {
				t.Fatalf("exit 0: %s", out)
			}
			if got := gitIn(t, work, "branch", "--show-current"); got != "task" {
				t.Fatalf("branch %q: %s", got, out)
			}
		})
	}
}

func TestBuildScriptRefusesAnyUntrackedFileBeforeBuilding(t *testing.T) {
	work, labels := branchFixture(t)
	writeFile(t, filepath.Join(work, "notes.txt"), "x\n")
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main", "--no-install")
	if code != 3 || !strings.Contains(out, "notes.txt") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestBuildScriptRestoresABranchThatSharesItsNameWithATag(t *testing.T) {
	work, labels := branchFixture(t)
	gitIn(t, work, "tag", "task")
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main", "--no-install")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := gitIn(t, work, "symbolic-ref", "HEAD"); got != "refs/heads/task" {
		t.Fatalf("HEAD %q", got)
	}
}

func TestBuildScriptTestModeNeverInstallsOnTheDefaultDestination(t *testing.T) {
	work, labels := branchFixture(t)
	out, code := runEnv(t, work, labels, testBuild, "--ref", "main")
	if code != 2 || !strings.Contains(out, "ZERO_DATABOAR_DEST") {
		t.Fatalf("exit %d: %s", code, out)
	}
}
