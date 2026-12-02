// 2026-09-30：新 CLI adapter 共用的 Linux 隔離程序邊界。
package clisandbox

import (
	"asura/internal/backend"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type PinnedFile struct{ Path, SHA256 string }

type Config struct {
	PinnedFiles                   []PinnedFile
	PinnedTrees                   []PinnedFile
	ID, Version, Home, ProfileDir string
	// ProfileEnv 是 CLI 用來找專用登入目錄的環境變數；HOME 表示整個 HOME 改指向 ProfileDir（2026-12-02 Antigravity）。
	ProfileEnv string
	// ProfileHint 取代預設的登入提示（2026-12-02）。
	ProfileHint                       string
	Program                           []string
	ReadOnlyPaths                     []string
	Settings                          []byte
	Input                             io.Reader
	Args                              func(string) []string
	Parse                             func(string, string) (*backend.ExecutionResult, error)
	OnProcessStarted, OnProcessExited func(context.Context, int)
	BeforeStart                       func(context.Context) (func(), error)
}

// CheckProfileDir 確認專用登入目錄存在、不是 symlink，且只有擁有者能存取；
// 執行前與 adapter 判定可用性時共用（2026-12-02）。不讀取目錄內容。
func CheckProfileDir(dir string) error {
	profile, err := filepath.EvalSymlinks(dir)
	if err != nil || profile != dir {
		return errProfileMissing
	}
	info, err := os.Stat(profile)
	if err != nil || !info.IsDir() {
		return errProfileMissing
	}
	if info.Mode().Perm()&0077 != 0 {
		return errProfileShared
	}
	return nil
}

var (
	errProfileMissing = errors.New("CLI profile directory missing or redirected")
	errProfileShared  = errors.New("CLI profile directory must be private (mode 0700)")
)

func Run(ctx context.Context, req *backend.ExecutionRequest, cfg Config) (*backend.ExecutionResult, error) {
	result := &backend.ExecutionResult{BackendID: cfg.ID, BackendVersion: cfg.Version, StartedAt: time.Now()}
	fail := func(class backend.FailureClassification, err error) (*backend.ExecutionResult, error) {
		result.FailureClass = class
		result.CompletedAt = time.Now()
		return result, backend.NewExecutionError(cfg.ID, class, err, result.PartialOutput)
	}
	if req == nil {
		return fail(backend.FailureExecution, errors.New("execution request cannot be nil"))
	}
	if req.Role != backend.RoleStriker {
		return fail(backend.FailureUnsupported, backend.ErrUnsupportedCapability)
	}
	if ctx.Err() != nil {
		return fail(backend.FailureCancelled, ctx.Err())
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return fail(backend.FailureUnavailable, err)
	}
	if cfg.Parse == nil || cfg.Args == nil || len(cfg.Program) == 0 || cfg.ProfileDir != "" && cfg.ProfileEnv == "" {
		return fail(backend.FailureUnavailable, errors.New("incomplete adapter configuration"))
	}
	workspace, err := filepath.Abs(req.Workspace)
	if err != nil {
		return fail(backend.FailureExecution, err)
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return fail(backend.FailureExecution, err)
	}
	info, err := os.Stat(workspace)
	if err != nil || !info.IsDir() {
		return fail(backend.FailureExecution, errors.New("workspace must be a directory"))
	}
	// 2026-09-30：工作區不可覆蓋被遮蔽的主機登入或固定 runtime。
	for _, path := range append([]string{cfg.Home}, cfg.ReadOnlyPaths...) {
		rel, e := filepath.Rel(workspace, path)
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fail(backend.FailureUnsupported, errors.New("workspace overlaps protected runtime or HOME"))
		}
	}
	for _, path := range cfg.ReadOnlyPaths {
		rel, e := filepath.Rel(path, workspace)
		if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fail(backend.FailureUnsupported, errors.New("workspace overlaps protected runtime"))
		}
	}
	if cfg.ProfileDir != "" {
		profileRoot := filepath.Dir(cfg.ProfileDir)
		relative, e := filepath.Rel(profileRoot, workspace)
		if e == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			return fail(backend.FailureUnsupported, errors.New("workspace overlaps CLI profile directory"))
		}
		if e := CheckProfileDir(cfg.ProfileDir); e != nil {
			hint := cfg.ProfileHint
			if hint == "" {
				hint = "log in with " + cfg.ProfileEnv + " set to " + cfg.ProfileDir
			}
			if errors.Is(e, errProfileShared) {
				hint = "run: chmod 700 " + cfg.ProfileDir
			}
			return fail(backend.FailureAuth, fmt.Errorf("%w; %s", e, hint))
		}
	}
	probe := exec.CommandContext(ctx, bwrap, "--unshare-pid", "--unshare-ipc", "--ro-bind", "/", "/", "--proc", "/proc", "--die-with-parent", "--", "/usr/bin/true")
	if err = probe.Run(); err != nil {
		if ctx.Err() != nil {
			return fail(backend.FailureCancelled, ctx.Err())
		}
		return fail(backend.FailureUnavailable, errors.New("bwrap namespaces unavailable"))
	}
	root, err := os.MkdirTemp("", "asura-cli-")
	if err != nil {
		return fail(backend.FailureUnavailable, err)
	}
	defer os.RemoveAll(root)

	pinnedTrees := make(map[string]string)
	for i, tree := range cfg.PinnedTrees {
		path := filepath.Join(root, fmt.Sprintf("tree-%d", i))
		hash, e := SnapshotTree(tree.Path, path)
		if e != nil || hash != tree.SHA256 {
			return fail(backend.FailureUnavailable, errors.New("dependency snapshot differs from fixed contract"))
		}
		pinnedTrees[tree.Path] = path
	}
	pinned := make(map[string]string, len(cfg.PinnedFiles))
	for i, file := range cfg.PinnedFiles {
		source, e := os.Open(file.Path)
		if e != nil {
			return fail(backend.FailureUnavailable, e)
		}
		path := filepath.Join(root, fmt.Sprintf("runtime-%d", i))
		copy, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0500)
		if e != nil {
			source.Close()
			return fail(backend.FailureUnavailable, e)
		}
		digest := sha256.New()
		_, e = io.Copy(io.MultiWriter(copy, digest), source)
		source.Close()
		closeErr := copy.Close()
		if e != nil || closeErr != nil || fmt.Sprintf("%x", digest.Sum(nil)) != file.SHA256 {
			return fail(backend.FailureUnavailable, errors.New("runtime snapshot differs from fixed contract"))
		}
		pinned[file.Path] = path
	}
	if err = os.WriteFile(filepath.Join(root, "config.json"), cfg.Settings, 0600); err != nil {
		return fail(backend.FailureUnavailable, err)
	}
	args := []string{"--unshare-pid", "--unshare-ipc", "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc", "--tmpfs", "/tmp", "--tmpfs", "/var/tmp", "--tmpfs", "/run/user", "--tmpfs", cfg.Home}
	for _, path := range cfg.ReadOnlyPaths {
		args = append(args, "--dir", filepath.Dir(path), "--ro-bind", path, path)
	}
	if cfg.ProfileDir != "" {
		args = append(args, "--bind", cfg.ProfileDir, cfg.ProfileDir)
	}
	home := cfg.Home
	if cfg.ProfileDir != "" && cfg.ProfileEnv == "HOME" {
		home = cfg.ProfileDir
	}
	args = append(args, "--bind", root, root, "--bind", workspace, workspace, "--die-with-parent", "--chdir", workspace, "--clearenv", "--setenv", "HOME", home, "--setenv", "PATH", "/usr/bin:/bin")
	if cfg.ProfileDir != "" && cfg.ProfileEnv != "HOME" {
		args = append(args, "--setenv", cfg.ProfileEnv, cfg.ProfileDir)
	}
	args = append(args, "--")

	// 2026-09-30：overlay 在可寫 scratch mount 之後；封住原路徑與副本別名。
	mountEnd := 0
	for i, arg := range args {
		if arg == "--die-with-parent" {
			mountEnd = i
			break
		}
	}
	mountArgs := append([]string(nil), args[:mountEnd]...)
	for _, tree := range cfg.PinnedTrees {
		path := pinnedTrees[tree.Path]
		mountArgs = append(mountArgs, "--ro-bind", path, path, "--ro-bind", path, tree.Path)
	}
	for _, file := range cfg.PinnedFiles {
		path := pinned[file.Path]
		mountArgs = append(mountArgs, "--ro-bind", path, path, "--ro-bind", path, file.Path)
	}
	args = append(mountArgs, args[mountEnd:]...)
	args = append(args, cfg.Program...)
	args = append(args, cfg.Args(filepath.Join(root, "config.json"))...)
	cmd := exec.CommandContext(ctx, bwrap, args...)
	cmd.Stdin = cfg.Input
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	var unlock func()
	if cfg.BeforeStart != nil {
		unlock, err = cfg.BeforeStart(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return fail(backend.FailureCancelled, err)
			}
			return fail(backend.FailureExecution, err)
		}
	}
	release := func() {
		if unlock != nil {
			unlock()
			unlock = nil
		}
	}
	defer release()
	if ctx.Err() != nil {
		return fail(backend.FailureCancelled, ctx.Err())
	}
	if err = cmd.Start(); err != nil {
		return fail(backend.FailureUnavailable, err)
	}
	pgid := cmd.Process.Pid
	if cfg.OnProcessStarted != nil {
		cfg.OnProcessStarted(ctx, pgid)
	}
	release()
	waitErr := cmd.Wait()
	if cfg.OnProcessExited != nil {
		cfg.OnProcessExited(ctx, pgid)
	}
	parsed, parseErr := cfg.Parse(stdout.String(), stderr.String())
	if parsed != nil {
		result.Output = parsed.Output
		result.PartialOutput = parsed.PartialOutput
		result.Events = parsed.Events
		result.Usage = parsed.Usage
		result.UsageSource = parsed.UsageSource
		result.FailureClass = parsed.FailureClass
	}
	result.CompletedAt = time.Now()
	if ctx.Err() != nil {
		result.Output = ""
		return fail(backend.FailureCancelled, ctx.Err())
	}
	if waitErr != nil && result.FailureClass == backend.FailureNone {
		result.Output = ""
		return fail(backend.FailureExecution, errors.New("CLI exited unsuccessfully"))
	}
	if parseErr != nil {
		return fail(result.FailureClass, parseErr)
	}
	return result, nil
}
