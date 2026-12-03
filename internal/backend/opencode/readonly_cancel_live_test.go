package opencode_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"asura/internal/backend"
	"asura/internal/backend/opencode"
	"asura/internal/backend/verification"
	"asura/internal/daemon"
)

type procInfo struct {
	pid, ppid, pgid, sid int
	args                 string
}

// procTable 讀 /proc 下所有行程的 ppid、pgid、sid 與 cmdline。
func procTable() map[int]procInfo {
	table := map[int]procInfo{}
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		// comm 可能含空白，欄位從最後一個 ')' 之後算起：state ppid pgrp session
		rest := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
		if len(rest) < 4 {
			continue
		}
		ppid, _ := strconv.Atoi(rest[1])
		pgid, _ := strconv.Atoi(rest[2])
		sid, _ := strconv.Atoi(rest[3])
		cmdline, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		table[pid] = procInfo{pid, ppid, pgid, sid, strings.TrimSpace(strings.ReplaceAll(string(cmdline), "\x00", " "))}
	}
	return table
}

// descendants 回傳 root 的所有子孫行程。
func descendants(root int) []procInfo {
	table := procTable()
	var out []procInfo
	for _, p := range table {
		for q, ok := p, true; ok && q.ppid > 1; q, ok = table[q.ppid] {
			if q.ppid == root {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// 2026-12-03：issue-93 SCN-004（review-5029613 MUST FIX 1），2.x 唯讀角色不經 bwrap，取消只靠 process group；
// --standalone 的私有 server 與 pty daemon 若另開 session 或 group，取消後會被 init 接手。
// 等私有 server 出現後再等 0、3、8 秒（涵蓋模型回合進行中）才取消，取消前記下的子孫行程與 process group 都必須消失。
// 2026-12-03 實測（2.4.4）：私有 server 自成 session 與 group，不在 client 的 group 裡。
func TestVerifyLive_OpenCodeReadOnlyCancelReapsServer(t *testing.T) {
	if !verification.LiveEnabled() {
		t.Skip("set ASURA_VERIFY_LIVE=1 to run model-calling probes")
	}
	for _, delay := range []time.Duration{0, 3 * time.Second, 8 * time.Second} {
		t.Run(delay.String(), func(t *testing.T) { readOnlyCancelReapsServer(t, delay) })
	}
}

func readOnlyCancelReapsServer(t *testing.T, delay time.Duration) {
	bin := openCodeBinary(t)
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	version := opencode.NormalizeOpenCodeVersion(string(out))
	config, cleanup, err := opencode.CreateIsolatedReadOnlyConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "notes.txt"), []byte(strings.Repeat("Asura read-only cancellation probe.\n", 200)), 0o600); err != nil {
		t.Fatal(err)
	}
	started := make(chan int, 1)
	a := opencode.NewAdapter(opencode.AdapterConfig{BinaryPath: bin, ExpectedVersion: version, ConfigDir: config, Permission: daemon.DefaultReadOnlyPermissionPolicy,
		DisableAuto: true, Role: opencode.RoleOracle, Agent: opencode.AsuraReadOnlyAgentName, Pure: true, DisableProjectConfig: true, Isolated: true,
		OnProcessStarted: func(_ context.Context, pgid int) { started <- pgid }})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := a.Run(ctx, &backend.ExecutionRequest{Role: backend.RoleOracle, Workspace: ws,
			Prompt: "Read notes.txt, then write a detailed 800-word essay about process cancellation."})
		done <- err
	}()
	var pgid int
	select {
	case pgid = <-started:
	case err := <-done:
		t.Fatalf("run exited before the process started: %v", err)
	case <-time.After(time.Minute):
		t.Fatal("process did not start")
	}
	// pgid 就是 opencode client 的 pid（ConfigureProcessGroup 以 Setpgid 開新 group）。
	var snapshot []procInfo
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		snapshot = descendants(pgid)
		hasServer := false
		for _, p := range snapshot {
			hasServer = hasServer || strings.Contains(p.args, "serve")
		}
		if hasServer {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("run finished before the private server was observed: %v", err)
		case <-time.After(200 * time.Millisecond):
		}
	}
	select {
	case err := <-done:
		t.Fatalf("run finished before cancellation (delay %s): %v", delay, err)
	case <-time.After(delay):
	}
	snapshot = append(descendants(pgid), procInfo{pid: pgid, pgid: pgid, args: "opencode client"})
	for _, p := range snapshot {
		t.Logf("before cancel: pid=%d ppid=%d pgid=%d sid=%d %s", p.pid, p.ppid, p.pgid, p.sid, p.args)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("run did not return within 20s after cancellation")
	}
	var survivors []procInfo
	deadline = time.Now().Add(5 * time.Second)
	for {
		survivors = survivors[:0]
		for _, p := range snapshot {
			if err := syscall.Kill(p.pid, 0); !errors.Is(err, syscall.ESRCH) {
				survivors = append(survivors, p)
			}
		}
		groupGone := errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH)
		if len(survivors) == 0 && groupGone || time.Now().After(deadline) {
			if !groupGone {
				t.Errorf("process group %d survived cancellation", pgid)
			}
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, p := range survivors {
		t.Errorf("survived cancellation: pid=%d pgid=%d sid=%d %s", p.pid, p.pgid, p.sid, p.args)
		_ = syscall.Kill(p.pid, syscall.SIGKILL)
	}
}
