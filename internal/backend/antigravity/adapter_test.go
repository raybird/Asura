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
func TestRunRequiresDedicatedProfile(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap unavailable")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "agy")
	marker := filepath.Join(root, "invoked")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(root, "data", "runtime-verification.json")
	sum, _ := verification.FileDigest(bin)
	if err := verification.Add(records, verification.Record{Identity: verification.Identity{Runtime: "antigravity", Version: "1.5.21", Digest: sum}, VerifiedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	a := NewAdapter(AdapterConfig{BinaryPath: bin, Home: root, VerificationPath: records})
	r, err := a.Run(context.Background(), &backend.ExecutionRequest{Role: backend.RoleStriker, Workspace: t.TempDir(), Prompt: "probe"})
	if err == nil || r.FailureClass != backend.FailureAuth || !strings.Contains(err.Error(), "without D-Bus") || !strings.Contains(err.Error(), ProfileDir(root)) {
		t.Fatalf("missing profile: %+v, %v", r, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("agy invoked without a dedicated profile")
	}
}
