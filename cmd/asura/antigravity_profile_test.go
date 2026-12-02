package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asura/internal/backend/verification"
)

// 2026-12-02：缺專用登入目錄時 Antigravity 在 admission 就被判為 configuration_invalid，
// doctor 與 run 的拒絕訊息都要指出要建立的目錄與登入方式；目錄建好後才判為可用，且全程不啟動 agy。
func TestAntigravityMissingProfileHint(t *testing.T) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap unavailable")
	}
	bin := buildCLI(t)
	e := newXDGEnv(t)
	ws := filepath.Join(e.root, "ws")
	if err := os.Mkdir(ws, 0o700); err != nil {
		t.Fatal(err)
	}
	runtimes := t.TempDir()
	marker := filepath.Join(ws, "agy-invoked")
	agy := filepath.Join(runtimes, "agy")
	if err := os.WriteFile(agy, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	sum, _ := verification.FileDigest(agy)
	records := filepath.Join(e.dataHome, "asura", "runtime-verification.json")
	if err := verification.Add(records, verification.Record{Identity: verification.Identity{Runtime: "antigravity", Version: "1.5.21", Digest: sum}, VerifiedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		c := exec.Command(bin, args...)
		c.Env, c.Dir = append(e.vars(), "PATH="+runtimes+":/usr/bin:/bin"), ws
		out, _ := c.CombinedOutput()
		return string(out)
	}
	hint := "private login directory ~/.gemini/asura-agent"
	for name, out := range map[string]string{
		"doctor": run("doctor"),
		"run":    run("run", "--db", filepath.Join(e.root, "tasks.db"), "--workspace", ws, "--backend", "antigravity", "probe"),
	} {
		if !strings.Contains(out, "configuration_invalid") || !strings.Contains(out, hint) {
			t.Errorf("%s lacks the profile hint:\n%s", name, out)
		}
	}
	if err := os.MkdirAll(filepath.Join(e.home, ".gemini", "asura-agent"), 0o700); err != nil {
		t.Fatal(err)
	}
	if out := run("runtime", "inventory", "--socket", ""); !strings.Contains(out, "antigravity registration=registered availability=available") {
		t.Errorf("inventory with profile:\n%s", out)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("agy invoked during admission or inventory")
	}
}
