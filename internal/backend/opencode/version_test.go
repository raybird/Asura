package opencode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"asura/internal/backend"
	"asura/internal/backend/verification"
)

// 2026-12-03：issue-93，以假執行檔模擬 --version 輸出，回傳清冊探測用的 logical backend 與 striker adapter。
func fakeVersionBackend(t *testing.T, output string) (*RoleRoutingBackend, *Adapter, string, string) {
	t.Helper()
	dir := t.TempDir()
	records := filepath.Join(dir, "data", "runtime-verification.json")
	bin := filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n[ \"$1\" = --version ] && { printf '%s\\n' '"+output+"'; exit 0; }\nexit 9\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config")
	if err := os.MkdirAll(filepath.Join(config, "opencode"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "opencode", "opencode.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := NewAdapter(AdapterConfig{BinaryPath: bin, VerificationPath: records, ConfigDir: config, Isolated: true, DisableAuto: true, Pure: true, DisableProjectConfig: true})
	striker := NewAdapter(AdapterConfig{BinaryPath: bin, VerificationPath: records})
	return NewRoleRoutingBackend(read, striker), striker, bin, records
}

func inventoryEntry(t *testing.T, b backend.Backend) backend.RuntimeInventoryEntry {
	t.Helper()
	s, err := backend.CaptureInventory(context.Background(), []backend.RegisteredRuntime{{ID: "opencode", Backend: b}})
	if err != nil {
		t.Fatal(err)
	}
	return s.Entries[0]
}

// SCN-001、SCN-006：2.x 的 "opencode vX.Y.Z" 解析為 X.Y.Z；未驗證時是 version_unverified，驗證紀錄以 X.Y.Z 放行。
func TestOpenCode2xVersionParsed(t *testing.T) {
	logical, striker, bin, records := fakeVersionBackend(t, "opencode v2.4.4")

	if got := inventoryEntry(t, logical).ReasonCode; got != backend.VersionUnverified {
		t.Fatalf("unverified 2.x: reason=%s, want %s", got, backend.VersionUnverified)
	}
	spec, err := striker.VerificationSpec(context.Background())
	if err != nil {
		t.Fatalf("VerificationSpec: %v", err)
	}
	if spec.Builtin || spec.Record.Version != "2.4.4" || spec.Record.Digest == "" {
		t.Fatalf("spec=%+v", spec)
	}

	if err := verification.Add(records, verification.Record{Identity: spec.Record.Identity, VerifiedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	entry := inventoryEntry(t, logical)
	if entry.ReasonCode != backend.ProbeOK || entry.Descriptor == nil || entry.Descriptor.Version != "2.4.4" {
		t.Fatalf("verified 2.x: %+v", entry)
	}
	if v, err := striker.Version(context.Background()); err != nil || v != "2.4.4" {
		t.Fatalf("Version()=%q %v", v, err)
	}
	if err := ValidateOpenCodeVersion(bin, "2.4.4"); err != nil {
		t.Fatalf("ValidateOpenCodeVersion with 2.4.4 as expected: %v", err)
	}
}

// SCN-002：只剝 "opencode v" 前綴，其他輸出仍是 version_failed，verify 不會執行探針。
func TestOpenCodeUnparseableVersionFails(t *testing.T) {
	for _, output := range []string{"opencode v2.4.4 extra", "opencode v", ""} {
		t.Run(output, func(t *testing.T) {
			logical, striker, _, _ := fakeVersionBackend(t, output)
			if got := inventoryEntry(t, logical).ReasonCode; got != backend.VersionFailed {
				t.Fatalf("reason=%s, want %s", got, backend.VersionFailed)
			}
			var pe *backend.ProbeError
			if _, err := striker.VerificationSpec(context.Background()); !errors.As(err, &pe) || pe.Reason != backend.VersionFailed {
				t.Fatalf("VerificationSpec err=%v, want version_failed", err)
			}
		})
	}
}
