# 審查報告
- 範圍：完整交付範圍（增量覆審）
- Reviewed BASE SHA：576e29e2b26594a5b4ef93a97c3412f878cccb2a
- Reviewed HEAD SHA：c00ec10c021eab79a54ee47b5a84d785163525ed
- Reviewed patch-id：451797f1cf23a70f780bc18a9d9c1eef3a8f4c1e
- 獨立 reviewer：Claude Code general-purpose subagent，未參與實作
- 審查日期：2026-12-03
- 增量覆審：上一份報告 review-0851c7d.md，增量範圍 0851c7d..c00ec10

## 問題與風險

### MUST FIX
無

### SHOULD FIX
無

### NICE TO HAVE

1. **新測試沒有涵蓋「pty 目錄還不存在」這個分支**
   - 位置：internal/backend/opencode/sandbox_test.go:452–480。測試先 `MkdirAll(real-state/opencode/pty)`，所以 `resolveExistingPrefix` 第一次呼叫 `EvalSymlinks(path)` 就成功，不會走到往上找、再接回剩餘路徑的迴圈。
   - 突變對照：reviewer 把 `resolveExistingPrefix` 改成只對完整路徑做 `EvalSymlinks`、失敗就回傳原路徑，不往上找。結果 `TestSandboxArgs_*` 與 `TestStrikerSandbox_*` 全部綠燈。
   - 實際情境：2.x 第一次以寫入角色執行時，`{state}/opencode/pty` 通常還不存在。`MkdirAll` 只建 `{state}/opencode`，pty 掛載點要等 bwrap 執行時才建立。這個分支正是第一次執行會走的路徑。
   - 函式本身是正確的：reviewer 在 scratch 實測 `XDG_STATE_HOME` 是相對 symlink、pty 不存在、workspace 是 symlink 目標的情況，結果回 `errWorkspaceCoversMask`（見下方案例 1）。這一項只是缺少回歸保護。
   - 建議：在既有測試中加一組 pty 不存在的情況，例如另建一個只有 `real-state2`、沒有 `opencode/pty` 的 symlink。

## 已查核維度

### 上一份報告的建議逐項確認

- **SHOULD FIX 1（`XDG_STATE_HOME` 是 symlink 時重疊檢查被繞過）**：已修。
  - sandbox.go:46 加入重疊檢查的 pty 路徑先經過 `resolveExistingPrefix`。bwrap 參數的 `--bind state state` 與 `--tmpfs {state}/pty` 仍用未解析的路徑，參數本身不變。
  - 突變對照：在 scratch worktree 把呼叫改回 `filepath.Join(state, "pty")`，`TestSandboxArgs_2xRejectsWorkspaceCoveringPtyThroughSymlink` 對 `real-state`、`real-state/opencode` 兩個 workspace 都報 `err=<nil>, want errWorkspaceCoversMask`，與 evidence「審查後修正（review-0851c7d）」記錄的紅燈一致。改回 HEAD 後綠燈。
  - 對照組成立：workspace 為 `ws` 時照常產生參數；1.x（`hidePty=false`）以 `real-state` 為 workspace 時不拒絕。
- **NICE 1（README 記下 review-5029613 的決定）**：已修。`## 待確認事項` 新增 TBD-2，狀態為「已解決（2026-12-03）」，寫明結論與日期。寫法符合 docs/AGENTS.md「待確認事項」：不含 `<`，行首沒有粗體或 `[`，以照範本寫成的表格補列。
- **NICE 2（runtimes.md 寫明唯讀角色取消的機制）**：已修。2.x 對照表新增「取消」一列。內容與程式碼核對結果一致：
  - cancellation 探針固定用 `RoleStriker`（internal/backend/verification/probe.go:120 等處）。
  - 文中提到的 `TestVerifyLive_OpenCodeReadOnlyCancelReapsServer` 存在（readonly_cancel_live_test.go:72），未設 `ASURA_VERIFY_LIVE=1` 時會 SKIP。

### `resolveExistingPrefix` 的邊界情況（reviewer 在 scratch 實測）

| 情況 | 結果 | 結論 |
|---|---|---|
| 1. 路徑不存在：`XDG_STATE_HOME` 是相對 symlink，pty 還沒建立，workspace 是 symlink 目標 | 往上找到解析得到的前綴，再接回 `opencode/pty`，回 `errWorkspaceCoversMask` | 正確（缺少測試，見 NICE 1） |
| 2. symlink 鏈 `link2 -> mid2 -> real2`，workspace 是 `real2` | 拒絕 | 正確，`EvalSymlinks` 會解析整條鏈 |
| 3a. `XDG_STATE_HOME=relstate`，路徑不存在 | 往上找到 `.`，`Join(".", …)` 得到 `relstate/opencode/pty`，與修改前相同。`filepath.Rel(絕對路徑, 相對路徑)` 出錯所以略過檢查，bwrap preflight 回 `Can't mkdir parents for relstate/opencode: Read-only file system` | 與修改前一致，失敗關閉 |
| 3b. 相對路徑，目錄已存在 | `EvalSymlinks` 回相對路徑 `relstate2/opencode/pty`，`Rel` 同樣出錯而略過 | 與修改前一致 |
| 3c. 相對路徑本身是指向絕對路徑的 symlink，workspace 是目標 | 解析成絕對路徑，現在回 `errWorkspaceCoversMask`（Unsupported）；修改前會走到 bwrap 才失敗 | 只會更嚴格，仍然失敗關閉 |
| 4. dangling symlink（`dangle -> missing`） | 解析不到，回傳原路徑，所以不拒絕；接著 `MkdirAll` 回 `mkdir …/dangle: file exists` | 失敗關閉 |
| 5. 根目錄終止：`/nonexist-zz/a/b` | 一路往上解析到 `/`，回 `/nonexist-zz/a/b`。`Dir("/") == "/"` 的守衛只在 `/` 本身也解析失敗時才會用到，迴圈一定會結束 | 正確 |
| 6. 絕對 symlink，workspace 是目標 | 現在回 `errWorkspaceCoversMask` | 只會更嚴格 |
| 6'. 絕對 symlink，workspace 是 `ws` | bwrap 回 `Can't mkdir …/abs6/opencode: No such file or directory` | 與上一份報告的結論相同，失敗關閉 |
| 7. `{state}/opencode/pty` 本身是相對 symlink（`-> ../ptyreal`），workspace 是 `{state}/opencode` | 修改前會拒絕，修改後接受。reviewer 實際跑 bwrap：沙箱內 `ls -a` pty 與 `ptyreal` 都只有 `.` 和 `..`，看不到主機的 `hostsess`，因為 tmpfs 跟著 symlink 掛在目標上。workspace 改成 `{state}` 時，因為涵蓋目標所以拒絕 | 放寬的範圍是正確的，遮蔽仍然有效 |

上一份報告「絕對 symlink、相對路徑都失敗關閉」的結論不變。改變的只有失敗分類：workspace 涵蓋解析後的目標時，現在在 bwrap 之前就以 Unsupported 拒絕，修改前是 bwrap preflight 的 Unavailable。兩者都不會執行 opencode。

### 受影響處
- `resolveExistingPrefix` 只有 sandbox.go:46 一個呼叫端。`sandboxArgs` 的唯一呼叫端是 adapter.go:484，沒有改動。`errWorkspaceCoversMask` 對應到 `FailureUnsupported` 的路徑沿用。
- 1.x（`hidePty=false`）不會呼叫新函式，遮蔽清單與檢查都和修改前相同。
- `MkdirAll` 仍在重疊檢查之後，所以拒絕時不會建立目錄。新函式只做 `Lstat`／`Readlink`，沒有副作用。

### 增量檔案結論

| 檔案 | 結論 |
|---|---|
| internal/backend/opencode/sandbox.go | 正確。邊界情況見上表；gofmt 乾淨 |
| internal/backend/opencode/sandbox_test.go | 新測試經突變對照證實抓得到 SHOULD FIX 1；pty 不存在的分支沒有覆蓋（NICE 1）；gofmt 乾淨 |
| docs/guides/runtimes.md | 「取消」列正確（NICE 2）。pty 段落補上「比對前兩邊都先解析 symlink」，與程式相符 |
| docs/issues/issue-93/README.md | 見下節 |
| docs/issues/issue-93/evidence/verification.md | 「審查後修正（review-0851c7d）」的紅燈摘錄與 reviewer 的突變輸出一致，NICE 1、NICE 2 的描述也與實際修改相符 |
| docs/issues/issue-93/review-0851c7d.md | 記帳提交 31517c9 原樣保存的上一份報告 |

### README 記帳欄位會不會讓流程判斷錯誤
- `**狀態**`：31517c9 改成「審查通過（review-0851c7d）」，c00ec10 再改回「審查中」。所以 0851c7d..c00ec10 的淨差異裡這一欄沒有變。HEAD 的修改涉及凍結內容（sandbox.go 等），review-0851c7d 的 PASS 已經失效，寫「審查中」是正確的。這個值不在 docs/AGENTS.md 那三個有特殊意義的狀態值裡，不會改變 dev-cycle 與懸置掃描的判定。
- `**現行 review**: review-0851c7d.md`：指向目前最新、已保存的報告，與 review-evidence.md「保存報告的同一個提交更新」的規則一致。保存本報告時，要在同一個提交改成 review-c00ec10.md。
- TBD-2 的狀態是「已解決」，附日期與結論；Timeline 新增的那一列寫明使用者決定三項都修。不會讓懸置掃描誤判有未決項目。

### 新 HEAD 重跑

```text
go vet ./...                                         VET_OK
go test -count=1 -race ./internal/backend/opencode/  ok  asura/internal/backend/opencode 3.304s
go test -count=1 -race -run 'TestSandboxArgs|TestStrikerSandbox' -v ./internal/backend/opencode/
  TestStrikerSandbox_* 8 個、TestSandboxArgs_PtyMaskOnlyFor2x、TestSandboxArgs_2xRejectsWorkspaceCoveringPtyThroughSymlink 皆 PASS
gofmt -l sandbox.go sandbox_test.go                  無輸出
```

### 限制
- 邊界實測與突變對照都在 `/tmp/claude-1000/s/154916437263/scratchpad/wt2` 的臨時 worktree 中進行，臨時測試檔也寫在那裡。跑完後已移除 worktree，`~/.cache/asura-opencode-sandbox-*` 已由測試清理。repo 的 `git status` 是乾淨的。
- 沒有重跑 `go test ./...` 全套；evidence 記錄作者跑過且 TEST_EXIT=0。也沒有重跑 live 測試。

其餘沿用 review-0851c7d.md

## 流程判定
PASS

PASS 只適用於上列 Reviewed HEAD SHA；之後提交 README 記帳區段與本報告以外的檔案會讓它失效，提交前先告知使用者（review-evidence.md「審查之後的提交」）。
