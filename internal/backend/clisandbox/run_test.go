package clisandbox

import (
	"asura/internal/backend"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 2026-09-30：BADAPT-006／007，唯讀能力未證明時必須在程序啟動前拒絕。
func TestUnsupportedRoles(t *testing.T) {
	for _, role := range []backend.Role{backend.RoleOracle, backend.RoleCritic, "unknown"} {
		result, err := Run(context.Background(), &backend.ExecutionRequest{Role: role}, Config{})
		if err == nil || result.FailureClass != backend.FailureUnsupported {
			t.Fatalf("role %s: result=%+v error=%v", role, result, err)
		}
	}
}

// 2026-09-30：BADAPT-007，真實 bwrap 子程序與 deadline；不 mock namespace。
func TestProcessCancellation(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap unavailable")
	}
	home := t.TempDir()
	workspace := t.TempDir()
	ready := filepath.Join(workspace, "ready")
	marker := filepath.Join(workspace, "late")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := Config{ID: "probe", Home: home, Program: []string{"/usr/bin/python3"},
		Args: func(string) []string {
			return []string{"-c", `import subprocess,time;from pathlib import Path;subprocess.Popen(['/usr/bin/python3','-c',"import os,time;from pathlib import Path;os.setsid();time.sleep(2);Path('late').write_text('LATE')"]);Path('ready').write_text('READY');time.sleep(30)`}
		},
		Parse: func(string, string) (*backend.ExecutionResult, error) { return &backend.ExecutionResult{}, nil },
	}
	done := make(chan *backend.ExecutionResult, 1)
	go func() {
		r, _ := Run(ctx, &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: workspace}, cfg)
		done <- r
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := os.Stat(ready); e == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, e := os.Stat(ready); e != nil {
		cancel()
		r := <-done
		if r.FailureClass == backend.FailureUnavailable {
			t.Skip("namespace unavailable")
		}
		t.Fatalf("helper never ready: %+v", r)
	}
	cancel()
	select {
	case r := <-done:
		if r.FailureClass != backend.FailureCancelled {
			t.Fatalf("class %s", r.FailureClass)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not finish")
	}
	time.Sleep(2500 * time.Millisecond)
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("escaped child produced delayed side effect")
	}
}

// 2026-11-19：CLI 自行管理專用 profile，原本的登入目錄保持隔離。
func TestProfileMount(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	profile := filepath.Join(home, ".omp", "asura-agent")
	original := filepath.Join(home, ".omp", "agent")
	for _, dir := range []string{profile, original} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "agent.db"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{ID: "probe", Home: home, ProfileDir: profile, ProfileEnv: "PI_CODING_AGENT_DIR", Program: []string{"/bin/sh"},
		Args: func(string) []string {
			return []string{"-ec", `test -n "$PI_CODING_AGENT_DIR"
test "$(cat "$PI_CODING_AGENT_DIR/agent.db")" = fixture
test ! -e "$HOME/.omp/agent/agent.db"
printf updated > "$PI_CODING_AGENT_DIR/agent.db"`}
		},
		Parse: func(string, string) (*backend.ExecutionResult, error) { return &backend.ExecutionResult{}, nil },
	}
	r, err := Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: profile}, cfg)
	if err == nil || r.FailureClass != backend.FailureUnsupported {
		t.Fatalf("profile workspace accepted: %+v, %v", r, err)
	}
	r, err = Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: workspace}, cfg)
	if r.FailureClass == backend.FailureUnavailable {
		t.Skipf("namespace unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]string{profile: "updated", original: "fixture"} {
		got, err := os.ReadFile(filepath.Join(dir, "agent.db"))
		if err != nil || string(got) != want {
			t.Fatalf("%s: contents=%q error=%v", dir, got, err)
		}
	}
}

// 2026-12-02：Antigravity 以 HOME 指向專用 profile，原本的 ~/.gemini/antigravity-cli 保持隔離；未指定 ProfileEnv 時不執行。
func TestProfileHomeMount(t *testing.T) {
	// home 不可放在 /tmp：沙箱另以 tmpfs 遮住 /tmp，會讓 HOME 的遮蔽沒被驗到。
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Skip(err)
	}
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(cache, "/tmp/") || strings.HasPrefix(cache, "/var/tmp/") {
		t.Skipf("cache %s is masked by the /tmp tmpfs; HOME masking cannot be observed", cache)
	}
	// 主機 /run/user 沒有項目時驗不到它的遮蔽，只略過這一項斷言，其餘照跑。
	runUserCheck := `test -z "$(ls -A /run/user)"`
	if entries, err := os.ReadDir("/run/user"); err != nil || len(entries) == 0 {
		t.Log("host has no /run/user entries; skipping the /run/user masking assertion")
		runUserCheck = "true"
	}
	home, err := os.MkdirTemp(cache, "asura-clisandbox-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	workspace := t.TempDir()
	profile := filepath.Join(home, ".gemini", "asura-agent")
	original := filepath.Join(home, ".gemini", "antigravity-cli")
	for _, dir := range []string{filepath.Join(profile, ".gemini", "antigravity-cli"), original} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "token"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{ID: "probe", Home: home, ProfileDir: profile, Program: []string{"/bin/sh"},
		Args: func(string) []string {
			return []string{"-ec", `test "$HOME" = "` + profile + `"
test -z "$PI_CODING_AGENT_DIR"
test ! -e "` + filepath.Join(original, "token") + `"
` + runUserCheck + `
test "$(cat "$HOME/.gemini/antigravity-cli/token")" = fixture
printf updated > "$HOME/.gemini/antigravity-cli/token"`}
		},
		Parse: func(string, string) (*backend.ExecutionResult, error) { return &backend.ExecutionResult{}, nil },
	}
	r, err := Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: workspace}, cfg)
	if err == nil || r.FailureClass != backend.FailureUnavailable {
		t.Fatalf("profile without ProfileEnv accepted: %+v, %v", r, err)
	}
	cfg.ProfileEnv = "HOME"
	r, err = Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: workspace}, cfg)
	if r.FailureClass == backend.FailureUnavailable {
		t.Skipf("namespace unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{filepath.Join(profile, ".gemini", "antigravity-cli", "token"): "updated", filepath.Join(original, "token"): "fixture"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: contents=%q error=%v", path, got, err)
		}
	}
}

// 2026-12-02：專用目錄的判定（Run 與 adapter Probe 共用）；權限過寬時提示 chmod，而不是重新登入。
func TestCheckProfileDir(t *testing.T) {
	root := t.TempDir()
	mk := func(name string, mode os.FileMode) string {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, mode); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	private := mk("private", 0700)
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(private, link); err != nil {
		t.Fatal(err)
	}
	mk(filepath.Join("private", "nested"), 0700)
	for name, c := range map[string]struct {
		dir  string
		want error
	}{
		"missing":        {filepath.Join(root, "missing"), errProfileMissing},
		"file":           {file, errProfileMissing},
		"symlink":        {link, errProfileMissing},
		"symlink parent": {filepath.Join(link, "nested"), errProfileMissing},
		"shared":         {mk("shared", 0755), errProfileShared},
		"group":          {mk("group", 0750), errProfileShared},
		"private":        {private, nil},
		"read-only":      {mk("readonly", 0500), nil},
	} {
		if got := CheckProfileDir(c.dir); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
	shared := filepath.Join(root, "shared")
	cfg := Config{ID: "probe", Home: t.TempDir(), ProfileDir: shared, ProfileEnv: "HOME", ProfileHint: "log in again", Program: []string{"/bin/true"},
		Args: func(string) []string { return nil }, Parse: func(string, string) (*backend.ExecutionResult, error) { return &backend.ExecutionResult{}, nil }}
	r, err := Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: t.TempDir()}, cfg)
	if r.FailureClass == backend.FailureUnavailable {
		t.Skipf("bwrap unavailable: %v", err)
	}
	if err == nil || r.FailureClass != backend.FailureAuth || !strings.Contains(err.Error(), "chmod 700 "+shared) || strings.Contains(err.Error(), "log in again") {
		t.Fatalf("shared profile: %+v, %v", r, err)
	}
}

// 2026-09-30：BADAPT-002／004，來源在驗證後更新，執行仍必須使用已驗證版本。
func TestRuntimePinnedAcrossSourceUpdate(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	script := filepath.Join(t.TempDir(), "runtime")
	original := []byte("#!/bin/sh\nprintf 'VERIFIED'\n")
	os.WriteFile(script, original, 0700)
	hash := fmt.Sprintf("%x", sha256.Sum256(original))
	cfg := Config{ID: "probe", Home: home, Program: []string{script}, ReadOnlyPaths: []string{script}, PinnedFiles: []PinnedFile{{Path: script, SHA256: hash}}, Args: func(string) []string { return nil },
		BeforeStart: func(context.Context) (func(), error) {
			return nil, os.WriteFile(script, []byte("#!/bin/sh\nprintf 'UPDATED'\n"), 0700)
		},
		Parse: func(out, err string) (*backend.ExecutionResult, error) {
			return &backend.ExecutionResult{Output: out}, nil
		},
	}
	r, e := Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: workspace}, cfg)
	if r.FailureClass == backend.FailureUnavailable {
		t.Skip("namespace unavailable")
	}
	if e != nil || r.Output != "VERIFIED" {
		t.Fatalf("result %+v error %v", r, e)
	}
}
