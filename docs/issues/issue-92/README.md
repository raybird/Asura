# Issue 92 - CI 在 Ubuntu 26.04 runner 上 bwrap 驗證被拒，自 2026-11-19 全部紅燈 (Small)

## 概述

`ci.yml` 用 `runs-on: ubuntu-latest`，GitHub 在 2026-11-19 前後把它換成 ubuntu-26.04（映像 20261111.196.1）。之後「Install bubblewrap and verify namespaces」一步以 `bwrap: setting up uid map: Permission denied` 失敗，Vet、race 測試、性能探測與瀏覽器探測都沒有跑，main 從 `fcc7f68` 到 `576e29e` 共 6 個提交（含 v1.3.0）沒有 CI 測試證據。最後一次綠燈是 2026-11-04 的 run 41752255372（ubuntu-24.04）。

本 issue 在 26.04 runner 上找出讓 bwrap 建立 namespace 的做法並恢復 CI 綠燈，同時補上 v1.3.0 的測試紀錄。

2026-12-03 已知線索（尚未在 runner 上驗證）：本機 Ubuntu 26.04.1 的 `bubblewrap` 套件已是 0.11.1（達到 #75 要求的 0.10），系統自帶 AppArmor profile `bwrap-userns-restrict`（profile 名 `bwrap`，掛在 `/usr/bin/bwrap`），本機 bwrap 可正常建立 namespace。ci.yml 另外載入的 `asura-ci-bwrap` profile 也掛在 `/usr/bin/bwrap`，兩者可能衝突；24.04 時代從原始碼建置 bwrap 的理由（套件只有 0.9.0）在 26.04 可能已不成立。

不在範圍：bwrap 步驟以外的 CI 步驟調整、Node 20 action 棄用警告。

## 現況

**現行 review**: [review-883c61e.md](review-883c61e.md)

## 涉及檔案

- `.github/workflows/ci.yml` - runner、bwrap 安裝與驗證步驟、瀏覽器探測的 Playwright 版本
- `.github/workflows/release.yml` - runner（依 TBD-1 決定是否修改）
- `docs/agents/project.md` - 驗證入口的 Playwright 版本；本地 gate「Ubuntu 需 AppArmor 放行，作法見 ci.yml」，做法改變時同步
- `docs/development.md` - 目錄結構對 workflow 的說明「固定版本 OpenCode 與 bubblewrap」，bwrap 改用系統套件時同步

## 驗收條件

1. **AC-1**：在 Ubuntu 26.04 的 GitHub runner 上，CI 的 bwrap 步驟通過：bwrap 版本 0.10 以上，且 ci.yml 現有的兩條驗證命令（PID／IPC namespace、HOME overlay）都成功 — 檢查方式：issue 分支 push 觸發的 CI run，`gh run view {run} --json jobs` 中該步驟為 success；Set up job 的 log 顯示 Ubuntu 26.04 與映像版本；步驟 log 印出 bwrap 版本
   - 失敗路徑：步驟失敗或 runner 不是 26.04 即不通過。紅燈基線為 run 47069610968（26.04、`bwrap: setting up uid map: Permission denied`）。在 26.04 上找不到可行做法時，停止並帶著調查結果回報使用者決定，不自行退回 ubuntu-24.04
2. **AC-2**：issue 分支的 CI（Test & Build）整體綠燈，Vet、Test with Race Detector、Lifecycle performance probe、Web memory UI probe、Web Git memory browser probe、Build CLI 皆為 success 而非 skipped，且 Test 步驟沒有任何以 bwrap 為原因的 `--- SKIP` — 檢查方式：`gh run view {run} --json jobs` 列出各步驟結論；`gh run view {run} --log` 取出所有 `--- SKIP` 的原因行，確認不含 bwrap
   - 失敗路徑：任一步驟 failure 或 skipped，或出現 `bwrap unavailable`、`bwrap namespaces unavailable` 等跳過原因。對照組：本機以找不到 bwrap 的環境跑一次 bwrap 相依測試，確認這個判準抓得到 bwrap 不可用的跳過
3. **AC-3**：v1.3.0（`4b29676`）程式的測試結果有紀錄，包含跳過的測試與原因 — 檢查方式：讀 [evidence/local-regression.md](evidence/local-regression.md)（本機）與 AC-2 的 CI run 紀錄；`git diff --stat 4b29676 {被測提交} -- ':!docs' ':!.github'` 無輸出，確認被測程式與 v1.3.0 相同
   - 失敗路徑：紀錄缺跳過清單，或被測程式與 v1.3.0 有差異卻當成 v1.3.0 的結果
4. **AC-4**：PR 合併後，main 的 push CI run 綠燈，Vet 與 Test 實際執行 — 檢查方式：同 AC-2，對象改為合併後 main 的第一個 push run
   - 失敗路徑：同 AC-2

- **核准日期**: 2026-12-03
- **核准來源**: 2026-12-03 使用者在 GitHub issue #92 的驗收寫「CI 在 main 上回到綠燈，且 Vet 與 Test 步驟實際執行。」「本機或 CI 對 v1.3.0 的測試結果有紀錄。」（AC-2、AC-3、AC-4）；同日逐題確認，26.04 放行做法選「#92 一起處理」（AC-1），找不到做法時選「停下來問我」（AC-1 失敗路徑），main 綠燈的驗收方式選「分支 CI 綠燈＋合併後看 main」（AC-2、AC-4）
- **核准 commit**: `6a0f60a`

## 風險與首要驗證

- **最大風險**：26.04 runner 上 bwrap 被拒的原因未確認。本機 26.04 能用不代表 runner 能用：runner 映像的 AppArmor 設定、預裝套件與本機可能不同，改了 workflow 仍可能紅燈
- **風險等級與理由**：Medium — 核心是外部平台行為未知；失敗只會讓 CI 維持紅燈，workflow 可直接回復，不影響產品程式與資料
- **首要驗證**：在 issue 分支推送改過 bwrap 步驟的 ci.yml，讓真實 26.04 runner 執行，log 同時印出 AppArmor 相關狀態供診斷
- **選擇理由**：問題出在 runner 環境，本機重現不了，最小真實執行最直接；分支 push 本來就會觸發 CI（ci.yml 的 `issue-*` 規則）
- **完成證據**：AC-1 的 bwrap 步驟 success，log 有 26.04 映像版本與 bwrap 版本

## 待確認事項

| 編號 | 事項 | 狀態 | 影響 |
|------|------|------|------|
| TBD-1 | ci.yml 與 release.yml 的 runs-on 要明寫 ubuntu-26.04 還是維持 ubuntu-latest | 已解決：2026-12-03 使用者先回覆「要先看 ci 的版本」，看過步驟 1 的 runner（Image ubuntu-26.04、Version 20261122.9.1）後選「兩個都明寫 ubuntu-26.04」。release.yml 只用 Go、sh、awk、gh；v1.3.0 的 Release run 47068557739 已在同一個 ubuntu-26.04 映像 20261122.9.1 上成功 | release.yml 是否修改、步驟 2 的內容 |
| TBD-2 | Playwright 1.50.1 不支援 ubuntu26.04（run 47078867588 的 Web Git memory browser probe 失敗：`Playwright does not support chromium on ubuntu26.04-x64`），要升級、拆 24.04 job 還是整個 CI 退回 24.04 | 已解決：2026-12-03 使用者回覆「升級到 1.65.1」。playwright-core 1.61.0 起才有 ubuntu26.04-x64 的相依套件清單；1.50.1 當初沿用本機 playwright-go 快取版本，沒有相容性限制；本機 26.04 以 1.65.1 跑 ui-browser.cjs 為 PASS | AC-2 的 Web Git memory browser probe |
| TBD-3 | review-84d2eef 建議：local-regression.md 說 INT001 等 4 項由 AC-2 的 CI run 補上，與 CI 實際因沒有模型憑證而跳過矛盾；本機 PASS 數口徑未註明 | 已解決：2026-12-03 使用者回覆「照建議」，修正 evidence/local-regression.md，註明這 4 項在本機與 CI 都沒跑到、732 只算頂層測試 | AC-3 |
| TBD-4 | review-84d2eef 建議：AC-2 判準只抓得到 bwrap 不存在；namespace 被拒時 clisandbox 的 SKIP 原因是 namespace unavailable，process_tree_test.go:67 只用 t.Log 略過子案例 | 不影響本次交付：2026-12-03 使用者回覆「照建議」，記入待確認。追蹤：AC-4（步驟 6）觀察時分類 Test 步驟的全部 SKIP 原因，並另外搜尋 namespace unavailable 與 process_tree_test.go:67 的略過訊息。本次 run 47112520303 的 28 個 SKIP 已全部分類，CI 的 bwrap 步驟也會先擋下 namespace 被拒 | AC-2、AC-4 |
| TBD-5 | review-84d2eef 建議：合併前就把狀態寫成等待外部驗收窗 | 不影響本次交付：2026-12-03 使用者回覆「照建議」，不修。追蹤：無，dev-cycle 技能「推進與完成條件」第 5 項規定要等合併才能觀察的項目合併前維持實際階段，合併後依 dev-cycle 狀態表第一列改記等待外部驗收窗（2026-12-03 依 review-883c61e 建議更正出處） | AC-4 |
| TBD-6 | review-84d2eef 建議：ci.yml 註解與 project.md 本地 gate 說放行 profile 是 bubblewrap 套件自帶，實際屬於 apparmor 套件 | 已解決：2026-12-03 使用者回覆「照建議」，修正 ci.yml 註解與 project.md 為 apparmor 套件內建的 bwrap-userns-restrict（本機 dpkg -S 確認） | AC-1 |
| TBD-7 | review-84d2eef 建議：概述的不在範圍寫 bwrap 步驟以外的 CI 步驟調整，與 Playwright 升級不一致 | 不影響本次交付：2026-12-03 使用者回覆「照建議」，不修。追蹤：無，Playwright 升級的授權記在 TBD-2 | AC-2 |
| TBD-8 | review-84d2eef 建議：metadata 的風險欄行尾有反斜線 | 不影響本次交付：2026-12-03 使用者回覆「照建議」，不修。追蹤：無，這是 readme-templates.md 範本的換行寫法 | 無 |
| TBD-9 | review-883c61e 建議：TBD-5 的規則出處寫成 docs/AGENTS.md，實際出自 dev-cycle 技能 | 已解決：2026-12-03 使用者回覆「照建議」，更正 TBD-5 的出處 | 無 |
| TBD-10 | review-883c61e 建議：步驟 5 的完成證據仍引用修正前的 project.md 原文 | 不影響本次交付：2026-12-03 使用者回覆「照建議」，不修。追蹤：無，更正後的寫法與理由記在 TBD-6，步驟 5 屬凍結內容 | 無 |

## 實作與驗證步驟

1. ✅ **AC-1：26.04 runner 上的 bwrap 做法（首要驗證）** — 驗證方式：issue 分支改 ci.yml 的 bwrap 步驟（先試系統 bubblewrap 套件加系統 profile，不再另載 `asura-ci-bwrap`），推送後看 CI run；實驗期間 runner 明寫 ubuntu-26.04，避免 latest 再變動
   - 產出：ci.yml 修改、CI run 編號與步驟 log 摘要
   - 相依：無
   - 完成判準：AC-1 檢查方式全部成立；找不到做法時依 AC-1 失敗路徑停下回報
   - 完成證據：run 47078867588（`608a8cd`，ubuntu-26.04 映像 20261122.9.1）bwrap 步驟 success，runner 預裝 bubblewrap 0.11.1，用系統 profile 即可；見 [evidence/ci-verification.md](evidence/ci-verification.md)「AC-1」
2. ✅ **TBD-1 定案後套用 runner** — 驗證方式：`grep -n 'runs-on' .github/workflows/ci.yml .github/workflows/release.yml` 與決定一致
   - 產出：ci.yml、release.yml 的 runs-on
   - 相依：步驟 1、TBD-1
   - 完成判準：兩個 workflow 的 runs-on 符合使用者決定
   - 完成證據：`grep -n 'runs-on'` 輸出 `ci.yml:17: runs-on: ubuntu-26.04`、`release.yml:23: runs-on: ubuntu-26.04`；release.yml 未另行觸發，在 26.04 可用的依據是 v1.3.0 的 Release run 47068557739（同映像）成功
3. ✅ **AC-2：分支 CI 全綠且沒有因 bwrap 跳過** — 驗證方式：AC-2 的檢查方式，先做對照組（本機 PATH 不含 bwrap 時跑 bwrap 相依測試，確認出現 `bwrap unavailable` 跳過）
   - 產出：對照組命令與輸出、CI run 編號、各步驟結論、`--- SKIP` 原因清單，寫入 evidence
   - 相依：步驟 2
   - 完成判準：AC-2 檢查方式全部成立
   - 完成證據：對照組（PATH 不含 bwrap 時 `go test` 仍 ok、出現 `bwrap unavailable` SKIP）與 run 47112520303（`170eb45`）全部步驟 success、0 FAIL、28 個 SKIP 無 bwrap 原因，見 [evidence/ci-verification.md](evidence/ci-verification.md)「AC-2」
4. ✅ **AC-3：v1.3.0 測試紀錄** — 驗證方式：AC-3 的檢查方式
   - 完成證據：本機部分 2026-12-03 完成，見 [evidence/local-regression.md](evidence/local-regression.md)（vet、build 通過，race 測試 exit 0，29 個跳過已列原因）；CI 部分為 run 47112520303，被測程式與 `4b29676` 相同，見 [evidence/ci-verification.md](evidence/ci-verification.md)「AC-3」
   - 相依：步驟 3
   - 完成判準：本機與 CI 兩份紀錄都在，被測程式與 v1.3.0 相同
5. ✅ **常青文件同步** — 驗證方式：`grep -n 'AppArmor' docs/agents/project.md` 與 `grep -n 'bubblewrap' docs/development.md` 的敘述與最終 ci.yml 做法一致
   - 相依：步驟 1
   - 完成判準：做法沒變的文件不改；有變的已同步
   - 完成證據：project.md 本地 gate 改為「Ubuntu 26.04 的 bubblewrap 套件自帶放行的 AppArmor profile，作法見 ci.yml」，驗證入口的 Playwright 改為 1.65.1；development.md 的 workflow 說明改為「固定版本 OpenCode、bubblewrap 0.10 以上，ubuntu-26.04」。`docs/guides/runtimes.md` 寫的是 24.04 與 Debian 12 套件版本不足，對使用者仍正確，不改
6. ✅ **AC-4：合併後 main CI** — 驗證方式：AC-4 的檢查方式
   - 相依：PR 合併
   - 完成判準：合併後記為 `等待外部驗收窗`（事件：PR 合併後 main 的第一個 push run 完成，`gh run list --workflow ci.yml --branch main --limit 1` 判斷），取得結果後記錄 run 編號並結案
   - 完成證據：PR #95 合併為 `ca2ce89` 後的 main push run 47122710325 全部步驟 success，0 FAIL、29 個 SKIP 已全部分類，沒有 bwrap 原因、namespace unavailable 或 PID namespace 略過訊息；見 [evidence/ci-verification.md](evidence/ci-verification.md)「AC-4」

## Timeline

| 日期 | 異動 |
|------|------|
| 2026-12-03 | 建立；AC-1～AC-4 依使用者 issue 驗收與逐題確認核准，runs-on 寫法記為 TBD-1 |
| 2026-12-03 | TBD-2 決定把 CI 的 Playwright 升級到 1.65.1 |
| 2026-12-03 | TBD-1 決定 ci.yml 與 release.yml 都明寫 ubuntu-26.04 |
| 2026-12-03 | review-84d2eef 的建議記為 TBD-3～TBD-8，修正 TBD-3、TBD-6 |
| 2026-12-03 | review-883c61e 的建議記為 TBD-9、TBD-10，更正 TBD-5 的出處 |

---
**建立日期**: 2026-12-03  
**分級**: Small — 只改 workflow 與兩處文件敘述  
**風險**: Medium\
**狀態**: 已完成
