# CI 驗證紀錄（AC-1、AC-2）

## AC-2 判準對照組（2026-12-03，本機 Ubuntu 26.04.1）

AC-2 以「Test 步驟沒有以 bwrap 為原因的 `--- SKIP`」判定 bwrap 相依測試有跑到。先確認 bwrap 不可用時這個判準會轉紅：同一個測試，PATH 只留 `/snap/bin`（有 go、沒有 bwrap）與正常 PATH 各跑一次。

```bash
PATH=/snap/bin go test -count=1 -v -run 'TestProcessCancellation$' ./internal/backend/clisandbox
go test -count=1 -v -run 'TestProcessCancellation$' ./internal/backend/clisandbox
```

| 情境 | `go test` 結果 | 測試結果 |
|---|---|---|
| PATH 不含 bwrap | exit 0，`ok asura/internal/backend/clisandbox` | `run_test.go:29: bwrap unavailable`、`--- SKIP: TestProcessCancellation` |
| 正常 PATH | exit 0，`ok asura/internal/backend/clisandbox` | `--- PASS: TestProcessCancellation (2.53s)` |

兩種情境 `go test` 都回 ok，只看 exit code 分不出來；SKIP 原因含 bwrap 的判準能分出來。

另外，上次綠燈的 run 41752255372（ubuntu-24.04）也有 29 個 SKIP，其中 TestINT001、TestINT001Unit、TestINT007 與 TestDaemon_ThreeFace_HostileWorkspaceConfig_CannotEscapeReadOnly 的原因是 CI 沒有模型憑證，不是 bwrap；這幾項在 CI 本來就不會跑，不列入 AC-2。

## AC-1：26.04 runner 上的 bwrap 步驟（2026-12-03）

run 47078867588，被測提交 `608a8cd`（issue 分支 push）。紅燈基線：run 47069610968（同一個 runner 映像 20261122.9.1），舊步驟以 `bwrap: setting up uid map: Permission denied` 失敗。

- Set up job：Operating System Ubuntu 26.04.1 LTS；Runner Image ubuntu-26.04，Version 20261122.9.1
- `apt-get install -y bubblewrap`：`bubblewrap is already the newest version (0.11.1-1ubuntu0.3)`，映像已預裝
- `bwrap --version`：`bubblewrap 0.11.1`；`dpkg --compare-versions … ge 0.10` 通過
- `kernel.apparmor_restrict_unprivileged_userns = 1`；`/etc/apparmor.d` 有 `bwrap-userns-restrict`，`aa-status` 列出 `bwrap`、`unpriv_bwrap` profile
- PID／IPC namespace 與 HOME overlay 兩條驗證命令都成功，步驟結論 success

結論：runner 預裝的 bubblewrap 0.11.1 加系統 profile `bwrap` 即可建立 namespace。舊步驟把自行建置的 bwrap 裝到 `/usr/bin/bwrap`，再載入同樣掛在 `/usr/bin/bwrap` 的 `asura-ci-bwrap` profile；拿掉這兩件事後通過。兩件事各自的影響沒有分開驗證。

同一個 run 的其餘步驟：Vet、Test with Race Detector、Lifecycle performance probe、Web memory UI probe 為 success；Web Git memory browser probe 失敗（`Playwright does not support chromium on ubuntu26.04-x64`，Playwright 1.50.1），Build CLI 因此 skipped。AC-2 尚未成立。

Test with Race Detector：1109 個 `--- PASS`（含子測試）、0 個 FAIL、28 個 SKIP；SKIP 原因為 codex 不在 PATH（7）、沒有模型憑證（4）、需要 ASURA_VERIFY_LIVE=1（13）、live OAuth opt-in（2）、opt-in 探測（2），沒有以 bwrap 為原因的跳過。log 中的 `runtime_verify_test.go:153: bwrap unavailable:` 是 `expectRejected("bwrap unavailable", …)` 這個負向子案例的標籤，不是跳過。
