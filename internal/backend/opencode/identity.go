package opencode

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"

	"asura/internal/backend"
	"asura/internal/backend/verification"
)

// Builtin 是免驗證即可使用的 OpenCode 身分（只比版本，2026-10-22 issue-73）。
var Builtin = verification.Identity{Runtime: "opencode", Version: BuiltinVersion}

// NormalizeOpenCodeVersion 2026-12-03：issue-93，2.x 的 --version 輸出 "opencode vX.Y.Z"，取出 X.Y.Z；
// 1.x 輸出純版本號，原樣回傳。其餘部分仍由呼叫端以版本規則檢查，不在這裡放寬。
func NormalizeOpenCodeVersion(raw string) string {
	version := strings.TrimSpace(raw)
	if rest, ok := strings.CutPrefix(version, "opencode v"); ok {
		return rest
	}
	return version
}

// admitOpenCode 2026-10-21：issue-73，內建 expected 版本精確比對；其他版本需要本機驗證紀錄。
func admitOpenCode(version, bin, expected, recordsPath string) error {
	_, err := verification.Admit("opencode", version, func() (string, error) {
		real, err := filepath.EvalSymlinks(bin)
		if err != nil {
			return "", err
		}
		return verification.FileDigest(real)
	}, []verification.Identity{{Runtime: "opencode", Version: expected}}, recordsPath)
	return err
}

// VerificationSpec 2026-10-22：issue-73，候選執行檔與 resolveOpenCodeBinary 的順序相同：
// 隔離安裝的內建版本優先，否則 PATH；OpenCode 跑唯讀角色 probe。
func (a *Adapter) VerificationSpec(ctx context.Context) (verification.Spec, error) {
	bin := a.cfg.BinaryPath
	if bin == "" {
		path, _, err := resolveOpenCodeBinary(ctx, "", a.cfg.ExpectedVersion, "")
		if err != nil {
			if path, err = exec.LookPath("opencode"); err != nil {
				return verification.Spec{}, ErrNoBinary
			}
		}
		bin = path
	}
	version, err := backend.ProbeVersionCommandNormalized(ctx, bin, NormalizeOpenCodeVersion)
	if err != nil {
		return verification.Spec{}, err
	}
	spec := verification.Spec{Options: verification.Options{ReadOnlyRoles: true}}
	spec.Record.Runtime, spec.Record.Version = "opencode", version
	if version == a.cfg.ExpectedVersion {
		spec.Builtin = true
		return spec, nil
	}
	real, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return verification.Spec{}, err
	}
	spec.Record.Digest, err = verification.FileDigest(real)
	return spec, err
}
