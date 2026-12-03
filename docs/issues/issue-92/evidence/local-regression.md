# 本機回歸：v1.3.0 程式（AC-3）

2026-12-03 在本機 Ubuntu 26.04.1 LTS 執行 project.md 登記的本機最小回歸。

- 被測提交：`576e29e`（main HEAD）。與 v1.3.0 tag 的 `4b29676` 只差 `docs/guides/setup.md`，`git diff --stat 4b29676 576e29e -- ':!docs'` 無輸出，程式相同。
- 環境：`bubblewrap 0.11.1`（Ubuntu 套件，系統 AppArmor profile `bwrap-userns-restrict`）、`go1.27.4`、`opencode v2.4.4`、`codex-cli 0.173.0`

```bash
go vet ./...
go test -count=1 -race -v ./...
go build ./cmd/asura
```

## 結果

- `go vet ./...`：通過
- `go test -count=1 -race -v ./...`：exit 0，25 個 package 全部 `ok`，732 個 `--- PASS`（只算頂層測試；CI 紀錄的 1109 含子測試），0 個 `--- FAIL`，29 個 `--- SKIP`
- `go build ./cmd/asura`：通過

## 跳過的測試（不計為通過）

| 原因 | 測試 |
|---|---|
| 本機 OpenCode 是 v2.4.4，不是固定的 1.18.23 | TestINT001、TestINT007、TestINT001Unit、TestOpenCodeProbe_Live、TestDaemon_ThreeFace_HostileWorkspaceConfig_CannotEscapeReadOnly |
| 本機 Codex 是 0.173.0，不是固定的 0.155.0 | TestCodexProbe_BinaryVersion、TestCodexProbe_NonInteractive_JSONL、TestCodexProbe_ReadOnlySandbox、TestCodexProbe_WorkspaceWriteSandbox、TestCodexProbe_ContextCancellation、TestAdapter_Run_Live、TestCodexProbe_Live |
| 需要 ASURA_VERIFY_LIVE=1（會呼叫模型） | TestVerifyLive_* 共 13 個（Antigravity、Codex、OMP、OpenCode） |
| 需要 live OAuth 或 opt-in 探測 | TestLiveAdapter ×2、TestUtilityLiveProbe、TestUtilityCapacityProbe |

依賴 OpenCode 1.18.23 加 bwrap 的 TestINT001、TestINT001Unit、TestINT007 與 ThreeFace 在本機沒跑到。CI 雖然安裝 OpenCode 1.18.23，但沒有模型憑證，這 4 項在 CI 同樣跳過（見 [ci-verification.md](ci-verification.md)「AC-2」），本 issue 沒有它們的執行結果。
