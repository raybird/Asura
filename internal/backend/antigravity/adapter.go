package antigravity

import (
	"asura/internal/backend"
	"asura/internal/backend/clisandbox"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// 2026-12-02：改由 agy 管理專用 HOME 登入後，以 1.5.21 實測通過 runtime verify（含失效對照組）。
const Version = "1.5.21"
const cliHash = "e8f95b916fc56ee3f79a00c246532cd38657735b1b7ae71a84a9933fbbc09813"
const Model = "gemini-4-hydrogen-high"

type AdapterConfig struct {
	BinaryPath, Home                  string
	VerificationPath                  string
	OnProcessStarted, OnProcessExited func(context.Context, int)
	BeforeStart                       func(context.Context) (func(), error)
}
type Adapter struct{ cfg AdapterConfig }

var _ backend.Backend = (*Adapter)(nil)

func NewAdapter(cfg AdapterConfig) *Adapter {
	if cfg.Home == "" {
		cfg.Home, _ = os.UserHomeDir()
	}
	if cfg.BinaryPath == "" {
		cfg.BinaryPath, _ = exec.LookPath("agy")
	}
	if p, e := filepath.EvalSymlinks(cfg.BinaryPath); e == nil {
		cfg.BinaryPath = p
	}
	return &Adapter{cfg}
}
func (a *Adapter) ID() string { return "antigravity" }
func (a *Adapter) Version(ctx context.Context) (string, error) {
	version, _, err := a.admit(ctx)
	return version, err
}
func (a *Adapter) Capabilities() []backend.Capability {
	return []backend.Capability{backend.CapWorkspaceWrite, backend.CapStructuredEvents, backend.CapProcessCancellation}
}
func (a *Adapter) HasCapability(cap backend.Capability) bool {
	for _, c := range a.Capabilities() {
		if c == cap {
			return true
		}
	}
	return false
}

// ProfileDir 是 Asura 專用的 agy HOME（2026-12-02）；原本的 ~/.gemini/antigravity-cli 與 keyring 登入保持隔離。
func ProfileDir(home string) string { return filepath.Join(home, ".gemini", "asura-agent") }

func (a *Adapter) Run(ctx context.Context, req *backend.ExecutionRequest) (*backend.ExecutionResult, error) {
	if req != nil && req.Role != backend.RoleStriker {
		return clisandbox.Run(ctx, req, clisandbox.Config{ID: a.ID()})
	}
	version, digest, err := a.admit(ctx)
	if err != nil {
		r := &backend.ExecutionResult{BackendID: a.ID(), FailureClass: backend.FailureUnavailable, StartedAt: time.Now(), CompletedAt: time.Now()}
		return r, backend.NewExecutionError(a.ID(), r.FailureClass, err, "")
	}
	if req == nil {
		return nil, errors.New("execution request cannot be nil")
	}
	if req.Model != "" && req.Model != Model {
		return &backend.ExecutionResult{BackendID: a.ID(), FailureClass: backend.FailureUnsupported}, backend.NewExecutionError(a.ID(), backend.FailureUnsupported, errors.New("model differs from fixed contract"), "")
	}
	// 2026-12-02：agy 自行讀寫專用 HOME 的檔案登入，Asura 不讀取或改寫 OAuth token；沙箱內沒有 D-Bus，agy 不會用 keyring。
	return clisandbox.Run(ctx, req, clisandbox.Config{ID: a.ID(), Version: version, Home: a.cfg.Home, ProfileDir: ProfileDir(a.cfg.Home), ProfileEnv: "HOME",
		// 主機上有 D-Bus 時 agy 會改寫 keyring 的原登入，登入步驟必須遮住 /run/user（2026-12-02）。
		ProfileHint: "log in without D-Bus as shown in docs/guides/runtimes.md, with HOME set to " + ProfileDir(a.cfg.Home),
		Program:     []string{a.cfg.BinaryPath}, PinnedFiles: []clisandbox.PinnedFile{{Path: a.cfg.BinaryPath, SHA256: digest}}, ReadOnlyPaths: []string{a.cfg.BinaryPath},
		Args: func(string) []string {
			return []string{"--mode", "accept-edits", "--model", Model, "--disable-slash-commands", "--dangerously-skip-permissions", "--output-format", "stream-json", "--print-timeout", "0", "--print=" + req.Prompt}
		},
		Parse: ExtractResultAndEvents, OnProcessStarted: a.cfg.OnProcessStarted, OnProcessExited: a.cfg.OnProcessExited, BeforeStart: a.cfg.BeforeStart})
}
