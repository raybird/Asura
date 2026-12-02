package antigravity

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asura/internal/backend"
	"asura/internal/backend/verification"
)

// 2026-12-02：登入改由 agy 管理專用 HOME；目錄不存在時在啟動 agy 前以 auth 失敗，提示不經 D-Bus 登入。
// 目錄就緒後，agy 以專用目錄為 HOME、以固定模型執行。假 agy 把參數寫進掛進沙箱的 workspace，才驗得到是否被啟動。
func TestRunRequiresDedicatedProfile(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap unavailable")
	}
	root, workspace := t.TempDir(), t.TempDir()
	bin := filepath.Join(root, "agy")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"HOME=$HOME\" \"$@\" > args\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(root, "data", "runtime-verification.json")
	sum, _ := verification.FileDigest(bin)
	if err := verification.Add(records, verification.Record{Identity: verification.Identity{Runtime: "antigravity", Version: "1.5.21", Digest: sum}, VerifiedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	a := NewAdapter(AdapterConfig{BinaryPath: bin, Home: root, VerificationPath: records})
	req := &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: workspace, Prompt: "probe"}
	r, err := a.Run(context.Background(), req)
	if err == nil || r.FailureClass != backend.FailureAuth || !strings.Contains(err.Error(), "without D-Bus") || !strings.Contains(err.Error(), ProfileDir(root)) {
		t.Fatalf("missing profile: %+v, %v", r, err)
	}
	argsFile := filepath.Join(workspace, "args")
	if _, err := os.Stat(argsFile); !os.IsNotExist(err) {
		t.Fatal("agy invoked without a dedicated profile")
	}

	profile := filepath.Join(root, ".gemini", "asura-agent")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		t.Fatal(err)
	}
	if r, _ = a.Run(context.Background(), req); r.FailureClass == backend.FailureUnavailable {
		t.Skip("namespace unavailable")
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("agy not invoked with a dedicated profile: %+v", r)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	if got[0] != "HOME="+profile || !strings.Contains(strings.Join(got, " "), "--model gemini-4-hydrogen-high") {
		t.Fatalf("agy args = %q", got)
	}
}
