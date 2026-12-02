package antigravity

import (
	"asura/internal/backend"
	"asura/internal/backend/verification"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 2026-10-04：RTINV-002，缺 binary 或 hash 不符皆 fail-closed，不讀憑證。
func TestInventoryAntigravityProbe(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "agy")
	a := NewAdapter(AdapterConfig{BinaryPath: path, Home: root})
	s, err := backend.CaptureInventory(context.Background(), []backend.RegisteredRuntime{{ID: "antigravity", Backend: a}})
	if err != nil || s.Entries[0].ReasonCode != backend.ExecutableNotFound {
		t.Fatalf("missing=%+v %v", s, err)
	}
	// 2026-10-27：issue-73 Q18，未知 hash 不執行 agy 取版本，直接判為 version_unverified。
	os.WriteFile(path, []byte("untrusted"), 0700)
	s, err = backend.CaptureInventory(context.Background(), []backend.RegisteredRuntime{{ID: "antigravity", Backend: a}})
	if err != nil || s.Entries[0].ReasonCode != backend.VersionUnverified {
		t.Fatal("unverified CLI admitted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Probe(ctx); err != context.Canceled {
		t.Fatal("cancel ignored")
	}
}

// 2026-12-02：版本已驗證但專用登入目錄缺少或權限過寬時判為不可用，避免 auto 選到必定失敗的 runtime；不讀目錄內容。
func TestInventoryRequiresDedicatedProfile(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap unavailable")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "agy")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(root, "data", "runtime-verification.json")
	sum, _ := verification.FileDigest(bin)
	if err := verification.Add(records, verification.Record{Identity: verification.Identity{Runtime: "antigravity", Version: "1.5.21", Digest: sum}, VerifiedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	a := NewAdapter(AdapterConfig{BinaryPath: bin, Home: root, VerificationPath: records})
	reason := func() backend.ProbeReason {
		s, err := backend.CaptureInventory(context.Background(), []backend.RegisteredRuntime{{ID: "antigravity", Backend: a}})
		if err != nil {
			t.Fatal(err)
		}
		return s.Entries[0].ReasonCode
	}
	if got := reason(); got != backend.ConfigurationInvalid {
		t.Fatalf("missing profile: reason=%s", got)
	}
	if err := os.MkdirAll(ProfileDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := reason(); got != backend.ConfigurationInvalid {
		t.Fatalf("shared profile: reason=%s", got)
	}
	if err := os.Chmod(ProfileDir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := reason(); got != backend.ProbeOK {
		t.Fatalf("private profile: reason=%s", got)
	}
}
