# 審查報告
- 範圍：完整交付範圍（增量覆審）
- Reviewed BASE SHA：576e29e2b26594a5b4ef93a97c3412f878cccb2a
- Reviewed HEAD SHA：0851c7d5246d2d98207f44c6b72629c5f4f74f4b
- Reviewed patch-id：f827cbaf980635f3914aca2d1151be4f5dbf9b61
- 獨立 reviewer：Claude Code general-purpose subagent，未參與實作
- 審查日期：2026-12-03
- 增量覆審：上一份報告 review-5029613.md，增量範圍 5029613..0851c7d（a09b559 只保存報告並補 `## 現況`；0851c7d 是修正提交）

## 問題與風險

### MUST FIX
無

### SHOULD FIX

1. **`XDG_STATE_HOME` 是相對目標的 symlink 時，新的 pty 重疊檢查會被繞過**
   - 位置：internal/backend/opencode/sandbox.go:41–51。workspace 經過 `EvalSymlinks` 解析，HOME 也解析了，但 `state` 直接取自 `xdgDir`，沒有解析。`filepath.Rel(已解析的 workspace, 未解析的 {state}/pty)` 因此比對不到重疊。
   - 重現：reviewer 在 scratch worktree 用 `sandboxRoot` 建立以下情境，接著實際執行 bwrap：
     - `XDG_STATE_HOME={root}/statelink`，而 `statelink -> real-state` 是相對 symlink。
     - 主機的 `real-state/opencode/pty/hostsess` 存在。
     - workspace 設成 `{root}/real-state`。
     - 結果：`sandboxArgs(…, true)` 回 `err=<nil>`，沙箱內 `ls -a {statelink}/opencode/pty` 的輸出是 `.\n..\nhostsess\n`，看得到主機紀錄。
     - 對照組：同一份設定，workspace 改用 `{root}/ws`，輸出是 `.\n..\n`，遮蔽有效。
   - 不會繞過的情況（reviewer 已實測）：
     - symlink 指向絕對路徑時（不論是 `XDG_STATE_HOME` 本身，還是 `~/.local`），bwrap 在 pivot 前解析不到目標，preflight 回 `Can't mkdir …`，以 Unavailable 失敗關閉。這是 #75 起的既有行為。
     - `XDG_STATE_HOME` 是相對路徑時，`filepath.Rel` 出錯而略過檢查，但 bwrap preflight 回 `Can't mkdir parents for relstate/opencode: Read-only file system`，同樣失敗關閉。
     - `XDG_STATE_HOME` 是空字串時，`envValue` 回空值，退回 `~/.local/state`，與 bwrap 的遮蔽路徑一致，檢查有效。
   - 影響：
     - 需要使用者自己把 `XDG_STATE_HOME` 設成相對 symlink，而且 workspace 是 symlink 目標或它的上層目錄。觸發機率比 review-5029613 SHOULD FIX 1 低。
     - 實際影響與上一份報告相同，範圍有限：socket 本身在 `/tmp`，仍被遮住。
     - 這是增量新增的檢查不完整。docs/guides/runtimes.md:133 寫「workspace 等於或包含這個 pty 目錄時……以 unsupported 拒絕」，在這種情況下不成立。
     - 既有的 HOME 遮蔽有先解析 symlink（sandbox.go:37），pty 這一項沒有跟進。
   - 建議：比對前先解析 `state`。例如先解析 state 已存在的最長前綴，或把 `MkdirAll` 移到檢查之前，再對 state 做 `EvalSymlinks`。補一個單元測試：`XDG_STATE_HOME` 是相對 symlink、workspace 是目標時，應回 unsupported。如果決定不修，就在 runtimes.md 寫明這個殘餘範圍。

### NICE TO HAVE

1. **README 沒有在對應章節記下「workspace 涵蓋 pty 目錄時拒絕」這個新的失敗行為**
   - 使用者對 review-5029613 兩個 `需決策` 項目的答案，目前只寫在 Timeline（README:149）。答案分別是：SHOULD FIX 1 拒絕執行，MUST FIX 1 採做法 A。
   - acceptance.md「逐題確認」規定，答案要寫進驗收條件、概述或對應章節。`## 關鍵差異` 的 pty 那一列也沒提到拒絕。
   - 不影響 dev-cycle 或懸置掃描的判斷，也沒有缺少核准來源（Timeline 已寫明是使用者的決定），所以只列 NICE。
   - 建議：在 `## 待確認事項` 補一列「已解決」，或在對應章節補一句。

2. **2.x 唯讀角色取消後不殘留，靠的是私有 server 在 stdio 關閉後自行結束，不是 group kill；這一點只寫在 evidence**
   - 增量的 live 實測發現：私有 server 自成 session 與 process group（`pgid=sid=自己的 pid`）。
   - `asura runtime verify` 的 cancellation 探針只跑寫入角色（verification/probe.go 固定用 `RoleStriker`）。如果日後的 2.x 版本改了 server 的結束方式，verify 不會發現，只有 `ASURA_VERIFY_LIVE` 的 `TestVerifyLive_OpenCodeReadOnlyCancelReapsServer` 抓得到。
   - 建議：在 docs/guides/runtimes.md 的 2.x 一節寫一行這個機制與殘餘範圍，讓驗證新版本的人知道要另外跑這個測試。

## 已查核維度

### 上一份報告的項目逐項確認

- **MUST FIX 1（2.x 唯讀角色取消後不殘留，做法 A）**：已處理。
  - `readonly_cancel_live_test.go` 的流程：用 `RoleOracle` 加隔離設定執行，等私有 server 出現在子孫行程中，再分別等 0、3、8 秒後取消。
  - 判準有三項：20 秒內返回；取消前快照的每個 pid 都回 ESRCH；`kill(-pgid,0)` 回 ESRCH。
  - 程式碼查核：
    - `descendants` 沿 ppid 往上走，條件正確。
    - 快照有含 client 本身。
    - 清理殘留時用 PID 精準 SIGKILL。
  - 作者記錄的結果：2.4.4 三個延遲都通過；跑完後 `pgrep -af opencode` 沒有輸出。
  - 失效對照組：shim 以 `setsid` 另開一個行程，測試在判準 1 紅燈，證明測試抓得到「另開 session 的子行程」。
  - 判準 2、3 沒有單獨紅燈過。另一個盲點是：二次 fork 後被 subreaper 接手的 daemon 不在快照內，三項判準都抓不到。不過作者在跑完後另外用 `pgrep -af opencode` 查過，涵蓋了這個盲點；觀察到的行程樹（client → `serve --stdio`，唯讀角色沒有 pty daemon）也沒有二次 fork。
  - 判定：SCN-004「任一角色取消無殘留」對 2.4.4 有效。reviewer 沒有重跑 live；在新 HEAD 未設 `ASURA_VERIFY_LIVE` 時，這個測試正確 SKIP。
- **SHOULD FIX 1（拒絕執行）**：已修。
  - `hidePty` 為真時，`{state}/pty` 加進重疊檢查。
  - reviewer 的突變對照：把 sandbox.go 換回 5029613 版，`TestStrikerSandbox_2xRejectsWorkspaceCoveringPty` 對 `~/.local`、`~/.local/state`、`…/opencode`、`…/opencode/pty` 和自訂 `XDG_STATE_HOME` 共 5 個 workspace 都報 `FailureClass=empty_result` 與 `opencode was executed`。改回 HEAD 後綠燈。
  - evidence 的紅燈摘錄只列了其中 2 個，屬於節錄，不影響結論。
  - 1.x 對照組（workspace 是 state 時照常執行）成立。
  - symlink 情境的缺口見本報告 SHOULD FIX 1。
- **SHOULD FIX 2**：已修。runtimes.md:117 改寫後與 evidence 步驟 1 (e)、(c) 一致：`OPENCODE_PURE` 2.4.4 不認得，防線是隔離的 HOME／XDG 加上 `OPENCODE_DISABLE_PROJECT_CONFIG`。1.x 唯讀角色另設這個變數，與 `TestOpenCode118ReadOnlyArgsUnchanged` 的環境變數期望值相符。
- **SHOULD FIX 3**：已修。
  - verification.md:136 的判準已改寫，並寫明 read-only 探針不能當這一項的判準。
  - evidence「審查後修正 (c)」補了 `debug config` 的敵意設定對照，未設變數的那組是失效對照組。
  - args_test.go 新增 2.x 唯讀角色必須設 `OPENCODE_DISABLE_PROJECT_CONFIG` 的斷言。reviewer 的突變對照：拿掉 `buildExecutionEnv` 中 Run 實際使用的那一處設定後，`TestOpenCode2xReadOnlyArgs` 報 `lacks OPENCODE_DISABLE_PROJECT_CONFIG`，1.18 測試也一起紅燈。
- **SHOULD FIX 4**：已修。reviewer 的突變對照：把 pty 遮蔽改成一律加入，`TestSandboxArgs_PtyMaskOnlyFor2x` 報 `1.x sandbox masks the pty directory`。計畫的驗證對照表已改寫。
- **NICE 1**：已修。reviewer 的突變對照：把判斷改成以前綴判斷主版本，`TestUsesLegacyRunFlags` 報 `usesLegacyRunFlags("10.0.0") = true`，`11.2.3` 也報錯。
- **NICE 2**：已修。reviewer 的突變對照：讓 1.x 也設 `cmd.Dir`，`TestOpenCode118ReadOnlyArgsUnchanged` 報 `cwd = [".../ws"], want ".../internal/backend/opencode"`。
- **NICE 3、4**：使用者決定不修，evidence (e) 有記錄。

### 增量檔案結論

| 檔案 | 結論 |
|---|---|
| internal/backend/opencode/sandbox.go | 正確，有一個缺口（SHOULD FIX 1）。`data`、`state` 的計算移到檢查之前；`xdgDir` 是純函式，`MkdirAll` 仍在檢查之後，拒絕時不會建立目錄。1.x（`hidePty=false`）的遮蔽清單與原本相同 |
| internal/backend/opencode/sandbox_test.go | 三個新測試都經突變對照證明抓得到錯誤。最後的 `t.Setenv("XDG_STATE_HOME", "")` 依賴「空字串等於未設定」，與 `xdgDir` 一致 |
| internal/backend/opencode/args_test.go | cwd 與環境變數斷言有效（突變對照見上） |
| internal/backend/opencode/readonly_cancel_live_test.go | 判準與對照組見 MUST FIX 1。gofmt 乾淨 |
| docs/guides/runtimes.md | :117 正確。:133 在相對 symlink 的情況下說法過寬（SHOULD FIX 1） |
| docs/issues/issue-93/README.md | `## 現況`／`**現行 review**` 的寫法符合流程契約 2.8，Timeline 有記錄。決定沒有寫進對應章節（NICE 1） |
| docs/issues/issue-93/implementation-plan.md | 步驟 4 與驗證對照表的修訂和測試名稱一致，任務狀態沒有被改錯 |
| docs/issues/issue-93/evidence/verification.md | 與 reviewer 重跑和突變對照的結果相符 |
| docs/issues/issue-93/review-5029613.md | 原樣保存的上一份報告 |

### 受影響處重新查核

- `sandboxArgs` 只有一個呼叫端：adapter.go:484，傳入 `!legacyCLI`。`errWorkspaceCoversMask` 由 adapter.go:485 對應到 `FailureUnsupported`，新增的遮蔽項沿用同一條路徑。`TestStrikerSandbox_RejectsWorkspaceCoveringMaskedPaths` 和 1.18 striker 保護網都還是綠燈。
- 各種 `XDG_STATE_HOME` 值的行為：
  - 空字串：退回 `~/.local/state`，檢查有效。
  - 相對路徑：檢查被略過，但 bwrap preflight 失敗關閉（Unavailable）。這是既有行為。
  - 絕對 symlink：失敗關閉。
  - 相對 symlink：被繞過（SHOULD FIX 1）。
- 新 HEAD 重跑結果：

```text
go vet ./...                                         VET_OK
go test -count=1 -race ./internal/backend/opencode/  ok  asura/internal/backend/opencode 3.330s
go test -count=1 -race -run 'TestStrikerSandbox|TestSandboxArgs|TestUsesLegacyRunFlags|TestOpenCode' -v ./internal/backend/opencode/
  TestStrikerSandbox_* 8 個、TestSandboxArgs_PtyMaskOnlyFor2x、TestUsesLegacyRunFlags、TestOpenCode* 皆 PASS；TestOpenCodeProbe_Live SKIP
go test -count=1 ./...                               TEST_EXIT=0
gofmt -l（增量的 4 個 Go 檔）                         無輸出
```

### 限制
- 沒有重跑有模型呼叫的 live 測試（`ASURA_VERIFY_LIVE`）。MUST FIX 1 依作者記錄的輸出與失效對照組判斷。
- 突變對照與 symlink 實測都在 `/tmp/claude-1000/s/154916437263/scratchpad/wt` 的臨時 worktree 中進行，暫存目錄位於 `~/.cache/asura-opencode-sandbox-*`，由測試清理。跑完後已移除 worktree，repo 的 `git status` 是乾淨的。

其餘沿用 review-5029613.md

## 流程判定
PASS

PASS 只適用於上列 Reviewed HEAD SHA；之後提交 README 記帳區段與本報告以外的檔案會讓它失效，提交前先告知使用者（review-evidence.md「審查之後的提交」）。
