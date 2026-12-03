package opencode_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"asura/internal/backend"
	"asura/internal/backend/opencode"
	"asura/internal/daemon"
)

// argsRoot 2026-12-03：issue-93，建立不在 /tmp 底下的測試根目錄（寫入角色的沙箱會把 /tmp 換成 tmpfs），HOME 指到其中。
func argsRoot(t *testing.T) (root, ws string) {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err = os.MkdirTemp(cache, "asura-opencode-args-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	ws = filepath.Join(root, "ws")
	for _, dir := range []string{ws, filepath.Join(root, "home"), filepath.Join(root, "bin")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	return root, ws
}

// fakeArgsBinary 寫一個假 opencode：--version 印出 version，其他呼叫把參數（每行一個）、cwd 與 Asura 設定的環境變數寫到 workspace。
func fakeArgsBinary(t *testing.T, root, ws, version string) string {
	t.Helper()
	bin := filepath.Join(root, "bin", "opencode")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = --version ]; then echo '" + version + "'; exit 0; fi\n" +
		"for a in \"$@\"; do printf '%s\\n' \"$a\"; done > " + filepath.Join(ws, "args.txt") + "\n" +
		"pwd > " + filepath.Join(ws, "cwd.txt") + "\n" +
		"env | grep '^OPENCODE_' | sed 's/=.*//' | sort > " + filepath.Join(ws, "env.txt") + "\n" +
		"echo '{\"type\":\"text\",\"timestamp\":1,\"sessionID\":\"ses_args\",\"part\":{\"type\":\"text\",\"text\":\"ok\"}}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

func requireBwrapNamespaces(t *testing.T) {
	t.Helper()
	path, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bwrap unavailable")
	}
	if err := exec.Command(path, "--unshare-pid", "--ro-bind", "/", "/", "--", "/usr/bin/true").Run(); err != nil {
		t.Skip("bwrap namespaces unavailable")
	}
}

// 2026-12-03：issue-93 SCN-005，內建 1.18.23 的唯讀角色啟動參數、cwd 與環境變數名稱和 issue 前相同（daemon 的設定）。
func TestOpenCode118ReadOnlyArgsUnchanged(t *testing.T) {
	root, ws := argsRoot(t)
	bin := fakeArgsBinary(t, root, ws, "1.18.23")
	config, cleanup, err := opencode.CreateIsolatedReadOnlyConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	a := opencode.NewAdapter(opencode.AdapterConfig{BinaryPath: bin, ConfigDir: config, Permission: daemon.DefaultReadOnlyPermissionPolicy,
		DisableAuto: true, Role: opencode.RoleOracle, Agent: opencode.AsuraReadOnlyAgentName, Pure: true, DisableProjectConfig: true, Isolated: true})
	if _, err := a.Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleOracle, Workspace: ws, Prompt: "the prompt"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	wantArgs := []string{"run", "--format", "json", "--dir", ws, "--pure", "--agent", "asura-readonly", "the prompt"}
	if got := readLines(t, filepath.Join(ws, "args.txt")); strings.Join(got, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Errorf("args = %q, want %q", got, wantArgs)
	}
	// 1.x 唯讀角色不改 cwd，沿用 Asura 自己的工作目錄（review-5029613 NICE TO HAVE 2）。
	if cwd, err := os.Getwd(); err != nil {
		t.Fatal(err)
	} else if got := readLines(t, filepath.Join(ws, "cwd.txt")); len(got) != 1 || got[0] != cwd {
		t.Errorf("cwd = %q, want %q", got, cwd)
	}
	wantEnv := []string{"OPENCODE_CONFIG_DIR", "OPENCODE_DISABLE_AUTOUPDATE", "OPENCODE_DISABLE_PROJECT_CONFIG", "OPENCODE_PERMISSION", "OPENCODE_PURE"}
	if got := readLines(t, filepath.Join(ws, "env.txt")); strings.Join(got, ",") != strings.Join(wantEnv, ",") {
		t.Errorf("OPENCODE_* env = %q, want %q", got, wantEnv)
	}
}

// 2026-12-03：issue-93 SCN-005，內建 1.18.23 的寫入角色在 bwrap 內以相同參數執行，cwd 是 workspace。
func TestOpenCode118StrikerArgsUnchanged(t *testing.T) {
	requireBwrapNamespaces(t)
	root, ws := argsRoot(t)
	bin := fakeArgsBinary(t, root, ws, "1.18.23")
	a := opencode.NewAdapter(opencode.AdapterConfig{BinaryPath: bin, Permission: daemon.DefaultApprovedPermissionPolicy, Role: opencode.RoleStriker})
	if _, err := a.Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: ws, Prompt: "the prompt"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	wantArgs := []string{"run", "--format", "json", "--dir", ws, "--auto", "the prompt"}
	if got := readLines(t, filepath.Join(ws, "args.txt")); strings.Join(got, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Errorf("args = %q, want %q", got, wantArgs)
	}
	if got := readLines(t, filepath.Join(ws, "cwd.txt")); len(got) != 1 || got[0] != ws {
		t.Errorf("cwd = %q, want %q", got, ws)
	}
	// 寫入角色沿用使用者環境，只檢查 Asura 自己設定或不設定的名稱。
	env := strings.Join(readLines(t, filepath.Join(ws, "env.txt")), ",") + ","
	for _, name := range []string{"OPENCODE_DISABLE_AUTOUPDATE", "OPENCODE_PERMISSION"} {
		if !strings.Contains(env, name+",") {
			t.Errorf("OPENCODE_* env %q lacks %s", env, name)
		}
	}
	for _, name := range []string{"OPENCODE_CONFIG_DIR", "OPENCODE_PURE", "OPENCODE_DISABLE_PROJECT_CONFIG"} {
		if os.Getenv(name) == "" && strings.Contains(env, name+",") {
			t.Errorf("OPENCODE_* env %q sets %s", env, name)
		}
	}
}

// 2026-12-03：issue-93 SCN-003、SCN-004，2.x 沒有 --dir、--pure：以行程 cwd 指定 workspace，一律加 --standalone 不連背景服務。
func TestOpenCode2xReadOnlyArgs(t *testing.T) {
	root, ws := argsRoot(t)
	bin := fakeArgsBinary(t, root, ws, "opencode v2.4.4")
	config, cleanup, err := opencode.CreateIsolatedReadOnlyConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	a := opencode.NewAdapter(opencode.AdapterConfig{BinaryPath: bin, ExpectedVersion: "2.4.4", ConfigDir: config, Permission: daemon.DefaultReadOnlyPermissionPolicy,
		DisableAuto: true, Role: opencode.RoleOracle, Agent: opencode.AsuraReadOnlyAgentName, Pure: true, DisableProjectConfig: true, Isolated: true})
	if _, err := a.Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleOracle, Workspace: ws, Prompt: "the prompt"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	wantArgs := []string{"run", "--format", "json", "--standalone", "--agent", "asura-readonly", "the prompt"}
	if got := readLines(t, filepath.Join(ws, "args.txt")); strings.Join(got, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Errorf("args = %q, want %q", got, wantArgs)
	}
	if got := readLines(t, filepath.Join(ws, "cwd.txt")); len(got) != 1 || got[0] != ws {
		t.Errorf("cwd = %q, want %q", got, ws)
	}
	// 2.x 唯讀角色不載入 workspace 的 .opencode 設定與外掛，靠的是這個變數（review-5029613 SHOULD FIX 3）。
	if env := readLines(t, filepath.Join(ws, "env.txt")); !strings.Contains(","+strings.Join(env, ",")+",", ",OPENCODE_DISABLE_PROJECT_CONFIG,") {
		t.Errorf("OPENCODE_* env %q lacks OPENCODE_DISABLE_PROJECT_CONFIG", env)
	}
}

func TestOpenCode2xStrikerArgs(t *testing.T) {
	requireBwrapNamespaces(t)
	root, ws := argsRoot(t)
	bin := fakeArgsBinary(t, root, ws, "opencode v2.4.4")
	a := opencode.NewAdapter(opencode.AdapterConfig{BinaryPath: bin, ExpectedVersion: "2.4.4", Permission: daemon.DefaultApprovedPermissionPolicy, Role: opencode.RoleStriker})
	if _, err := a.Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: ws, Prompt: "the prompt"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	wantArgs := []string{"run", "--format", "json", "--standalone", "--auto", "the prompt"}
	if got := readLines(t, filepath.Join(ws, "args.txt")); strings.Join(got, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Errorf("args = %q, want %q", got, wantArgs)
	}
	if got := readLines(t, filepath.Join(ws, "cwd.txt")); len(got) != 1 || got[0] != ws {
		t.Errorf("cwd = %q, want %q", got, ws)
	}
}
