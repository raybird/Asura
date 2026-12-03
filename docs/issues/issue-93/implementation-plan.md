# Issue 93 實作計畫 - 支援 OpenCode 2.x

風險與首要驗證見 [README「風險與首要驗證」](./README.md#風險與首要驗證)。

## 設計方案

### 版本解析

共用的 `validVersion` 不放寬（只認版本 token 與 Codex 前綴）。OpenCode adapter 自己把 `--version` 輸出正規化：去掉前後空白後，`opencode v` 開頭的取其後的部分，否則原樣；結果再交給 `validVersion`，不合格即 `version_failed`。

OpenCode 取版本的路徑都要換成正規化後的值：

- `backend.ProbeVersionCommand` 目前在回傳前就以 `validVersion` 檢查原始輸出。加一個接受正規化函式的版本（例如 `ProbeVersionCommandNormalized(ctx, path, normalize)`），原函式行為不變，Codex、Antigravity 不受影響。
- `opencode/inventory.go` 的 `Probe`、`opencode/identity.go` 的 `VerificationSpec` 改用上述函式。
- `adapter.go` 的 `validateOpenCodeVersion` 與 `Version()` 對 `--version` 輸出套同一個正規化。

驗證紀錄、清冊與稽核記錄的版本都是 `X.Y.Z`。

### 2.x 執行參數

依正規化後版本的主版本選參數；1.x 一律維持現行參數。2.x 的具體參數由步驟 1 的探針與契約探測決定，預期為：

```diff
-run --format json --dir {workspace} [--pure] [--agent …] [--auto] {prompt}
+run --format json --standalone [--agent …] [--auto] {prompt}    # 行程 cwd = workspace
```

- workspace：寫入角色在 bwrap 內已有 `--chdir workspace`；唯讀角色設定 `cmd.Dir`。
- `--pure`：2.x 已移除，環境變數 `OPENCODE_PURE` 照舊設定；2.x 是否仍認得它，由步驟 1 確認。
- `--standalone`：SCN-004，2.x 一律加上；`--standalone` 仍會啟動或連上背景服務時，2.x 判為不支援。

## 實作步驟

1. ✅ **版本解析與 2.x 契約探測**（SCN-001、SCN-002；首要驗證）
   - 產出：版本正規化與單元測試（`opencode v2.4.4` → `2.4.4`、1.x 純版本號不變；不合格輸出為 `version_failed`）；`evidence/verification.md`。
   - 契約探測：(a) `asura runtime verify opencode` 對 2.4.4 的探針逐項結果；(b) 背景服務對照組：服務停止時分別執行不加與加 `--standalone` 的 `opencode run`，記錄 `opencode service status` 與殘留行程；服務執行中時，不加 `--standalone` 的 `run` 是否連上它；(c) 2.x `--format json` 事件樣本與 `parser.go` 的對照；(d) 寫入角色沙箱內 2.x 實際寫入的 data／state 位置。
   - 相依：無。
   - 完成判準：單元測試先紅後綠；evidence 有上述四項的命令原文與輸出，每個失敗項對應到後續步驟或待確認事項。
   - 完成證據：[evidence/verification.md「步驟 1」](./evidence/verification.md#步驟-1版本解析scn-001scn-002scn-006)（外迴圈與單元紅綠燈）、[「2.x 契約探測」](./evidence/verification.md#步驟-12x-契約探測)（4 項探針都因 `--dir`／`--pure` 失敗；背景服務對照組；JSON 事件；另發現 `OPENCODE_PERMISSION` 無效）。
2. ✅ **1.18.x 參數保護網**（SCN-005）
   - 產出：以假執行檔記錄實際收到參數的測試，鎖定 1.18.23 唯讀與寫入角色目前的 `run` 參數與環境變數。
   - 相依：無（在步驟 3 修改參數前完成）。
   - 完成判準：測試在修改前的程式上即為綠燈，修改後仍綠。
   - 完成證據：[evidence「步驟 2」](./evidence/verification.md#步驟-2118x-參數保護網scn-005)：修改前後皆綠。
3. ✅ **2.x 執行參數**（SCN-003、SCN-004）
   - 產出：依主版本選參數；2.x 以行程 cwd 指定 workspace、不傳 `--dir`／`--pure`、一律加 `--standalone`；單元測試以假執行檔驗證 2.x 參數。
   - 相依：步驟 1、2。
   - 完成判準：2.x 參數測試綠燈；步驟 2 的保護網仍綠。
   - 完成證據：[evidence「步驟 3」](./evidence/verification.md#步驟-32x-執行參數scn-003scn-004)：單元紅→綠，保護網仍綠；中間 build 實跑 verify 4 項全過（紀錄已移除）。
4. ✅ **2.x 寫入角色遮住主機 pty 目錄**（SCN-007）
   - 產出：先以 live 對照組取得紅燈：使用者背景服務執行中時，沙箱內的命令看得到主機 `~/.local/state/opencode/pty` 的內容；再於 2.x 寫入角色的 bwrap 參數以 tmpfs 遮住該目錄，單元測試驗證 2.x 參數含遮蔽、1.x 不含。
   - 相依：步驟 3。
   - 完成判準：live 對照組由紅轉綠（沙箱內看不到主機 pty 目錄的內容），同一次執行的 shell 命令照常完成；實測後恢復背景服務原狀。
   - 完成證據：[evidence「步驟 4」](./evidence/verification.md#步驟-4遮住-pty-目錄scn-007)（單元紅→綠）與[「SCN-004、SCN-007 live」](./evidence/verification.md#scn-004scn-007-live)（未遮蔽的 build 看得到主機紀錄，最終 build 看不到）。
   - 審查後修正（review-5029613 SHOULD FIX 1、4）：workspace 涵蓋 pty 目錄時，2.x 寫入角色以 unsupported 拒絕；另補 1.x 不遮 pty 的斷言。證據見 [evidence「審查後修正」(b)](./evidence/verification.md#b-should-fix-1workspace-涵蓋-pty-目錄時拒絕s41x-不遮-pty)。
5. ✅ **依探針失敗點的其他調整**（SCN-003）
   - 已知項目（步驟 1）：2.x 不理會 `OPENCODE_PERMISSION`，shell 工具改名為 `shell`（政策鍵是 `bash`）；`OPENCODE_PURE` 疑似無效。唯讀角色的邊界要靠隔離設定檔，以 read-only 探針判定是否需要調整。
   - 產出：只處理步驟 1 與步驟 3 之後探針實際失敗的項目，例如唯讀角色權限設定、2.x JSON 事件解析（`parser.go`）、沙箱 bind 範圍（`sandbox.go`）；每項先以 2.x 事件樣本或沙箱探測寫失敗測試。無法在本 issue 修正的失敗項，記原因並以 `需決策` 交給使用者。
   - 相依：步驟 1、3、4。
   - 完成判準：每個失敗項有測試轉綠，或記錄的處理決定；沒有失敗項時本步驟記「不適用」與步驟 1 證據連結。
   - 完成證據：不適用，理由見 [evidence「步驟 5」](./evidence/verification.md#步驟-5其他探針失敗點)。
6. ✅ **2.x 端到端驗證**（SCN-003、SCN-004、SCN-006、SCN-007）
   - 產出：evidence 記錄：未驗證的 2.4.4 在 `asura status`（或清冊探測）為 `version_unverified`；`asura runtime verify opencode` OpenCode 適用的 4 項探針全過並寫入紀錄；之後清冊為 available；`--standalone` 生效的對照（服務停止時執行任務後狀態仍為 `stopped`、取消後無殘留行程）。
   - 相依：步驟 3–5。
   - 完成判準：evidence 有命令原文與輸出；判準先以步驟 1 的失敗結果當對照組，證明它抓得到失敗。
   - 完成證據：[evidence「步驟 6」](./evidence/verification.md#步驟-62x-端到端scn-003scn-004scn-006scn-007)。
7. ✅ **1.18.23 回歸**（SCN-005）
   - 產出：`go vet ./...`、`go test -count=1 -race -v ./...`、`go build ./cmd/asura` 全綠；把 `opencode-ai@1.18.23` 裝到 scratch 目錄並放在 PATH 最前面，以 `ASURA_VERIFY_LIVE=1` 跑 `internal/backend/opencode` 的 live 測試。
   - 相依：步驟 3–5。
   - 完成判準：evidence 記錄各命令結果；依 project.md gate 列出被跳過的測試名稱與原因，不計為通過。
   - 完成證據：[evidence「步驟 7」](./evidence/verification.md#步驟-7回歸scn-005)：最小回歸全綠；2.4.4 live 與兩個失效對照組通過；1.18.23 live 除 `TestINT001Unit`（寫死 `/tmp` workspace，修改前同樣失敗）外通過。
8. ✅ **常青文件**
   - 產出：`docs/guides/runtimes.md` 的 OpenCode 一節補 2.x 的版本解析、參數差異與背景服務處理。內建版本不變，README「安裝」的 runtime 表不改。
   - 相依：步驟 3–6。
   - 完成判準：文件內容與步驟 6 證據一致。
   - 完成證據：`docs/guides/runtimes.md` 新增「OpenCode 2.x」一節，並在「版本驗證」補版本解析、殘餘範圍補 #94、寫入角色沙箱補 pty 目錄遮蔽；人工對照步驟 6 的探針結果與 live 輸出。

## 測試策略

| 驗收 | 層級 | 做法 |
|------|------|------|
| SCN-001 | 單元 + live | 正規化單元測試；步驟 1、6 對 2.4.4 實跑 verify |
| SCN-002 | 單元 | 以假執行檔輸出各種版本字串，探測結果為 `version_failed` |
| SCN-003 | live | `asura runtime verify opencode` 對 2.4.4 實跑；判準本身由 verification 套件既有的失效對照組保障 |
| SCN-004 | 單元 + live 對照組 | 假執行檔驗證 2.x 參數含 `--standalone`；live 以服務狀態與殘留行程做有／無 `--standalone` 的對照；唯讀角色取消以 `TestVerifyLive_OpenCodeReadOnlyCancelReapsServer` 檢查無殘留，另做另開 session 子行程的失效對照（review-5029613 MUST FIX 1） |
| SCN-005 | 單元（保護網）+ 既有測試 + live | 步驟 2 保護網；全套測試；1.18.23 live 測試 |
| SCN-007 | 單元 + live 對照組 | 單元測試驗證 2.x 寫入角色的 bwrap 參數遮住 state/opencode/pty、1.x 不遮（`TestSandboxArgs_PtyMaskOnlyFor2x`），workspace 涵蓋 pty 目錄時拒絕；live 在背景服務執行中時比對遮蔽前後沙箱內能否看到主機 socket |
| SCN-006 | 單元 + live | 清冊探測以假執行檔輸出 `opencode v2.4.4` 且無紀錄，原因為 `version_unverified`；步驟 6 實查 |

live 探針需要模型憑證與 bwrap；缺少時測試以 `t.Skip` 跳過，依 project.md gate 記錄，不計為通過。

## 檢查清單

- [x] 共用 `validVersion` 與 audit 的版本檢查沒有被放寬
- [x] 1.18.x 參數保護網在修改前後都是綠燈
- [x] 2.x 探針結果逐項記錄，失敗項都有處理決定
- [x] 被跳過的測試已列名稱與原因
