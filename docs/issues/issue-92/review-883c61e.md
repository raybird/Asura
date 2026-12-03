# 審查報告
- 範圍：完整交付範圍（增量覆審）
- Reviewed BASE SHA：576e29e2b26594a5b4ef93a97c3412f878cccb2a（`git merge-base main 883c61e` 核對相符，與上一份報告的 BASE 相同）
- Reviewed HEAD SHA：883c61eb8415c1d91a4c335ebe9c42a12d298851
- Reviewed patch-id：16dfd7331aedff8b6c9a5b930ebffa5940fb6b28（`git diff 576e29e 883c61e | git patch-id --stable`）
- 獨立 reviewer：Claude Code 獨立 subagent（非實作者），審查日期 2026-12-03
- 增量覆審：上一份報告 review-84d2eef.md，增量範圍 84d2eef..883c61e，處理上一份 PASS 的建議

增量覆審條件（review-evidence.md「增量覆審」）：84d2eef 有綁定它、記完整交付範圍的 PASS 報告；84d2eef 是 883c61e 的祖先，中間只有 db60395、883c61e 兩個非 merge 提交，沒有改寫歷史；merge-base 仍是 576e29e。三項都成立。db60395 是記帳提交（新增 review-84d2eef.md、README `## 現況` 與 `**狀態**`），`verify-artifact.py --reviewed 84d2eef --head db60395` 回報 OK；883c61e 只處理使用者選了修正的建議與記錄建議結論，沒有夾帶其他修改，適用流程契約 2.8 的「處理建議後的增量覆審」。

## 問題與風險

MUST FIX：無

SHOULD FIX：無

NICE TO HAVE（都是增量引入，都不阻擋判定）

1. docs/issues/issue-92/README.md:57 TBD-5 的理由寫「docs/AGENTS.md 規定要等合併才能觀察的項目合併前維持實際階段，合併後依 dev-cycle 狀態表第一列改記等待外部驗收窗」，兩個出處寫反了。「要等合併的維持實際階段，合併後依狀態表第一列記等待」出自 dev-cycle 技能 SKILL.md 第 59 行；「狀態表第一列」是 docs/AGENTS.md「有特殊意義的狀態值」的 `等待外部驗收窗` 列。結論本身正確（我核對後同意上一份報告的 SHOULD FIX 3 不該修，合併前寫等待外部驗收窗反而違反 dev-cycle 的規則），只是讀者照出處去 docs/AGENTS.md 找不到這句。待確認事項屬記帳區段，修正時照寫法規則書寫即可沿用本報告的 PASS。
2. docs/issues/issue-92/README.md:84 步驟 5 的完成證據仍引用修正前的 project.md 原文「Ubuntu 26.04 的 bubblewrap 套件自帶放行的 AppArmor profile」，與 883c61e 之後的 project.md:36 不同。步驟 5 的完成判準（文件敘述與最終 ci.yml 做法一致）對目前的檔案仍成立，TBD-6 也記了這次更正，讀者可以追到。步驟 5 屬凍結內容，修改會讓 PASS 失效，維持現狀可以接受。

## 已查核維度

### 增量內每個變動檔案

- .github/workflows/ci.yml：唯一變動是第 37 行註解，`git diff 84d2eef 883c61e -- .github/workflows/ci.yml` 的增刪行都以 `#` 開頭，步驟、命令與條件沒有改動；`yaml.safe_load` 解析通過。新註解「26.04 的 apparmor 套件內建掛在 /usr/bin/bwrap 的 profile（bwrap-userns-restrict）」正確：本機 Ubuntu 26.04.1 `dpkg -S /etc/apparmor.d/bwrap-userns-restrict` 回 `apparmor`，`dpkg -S /usr/bin/bwrap` 回 `bubblewrap`，profile 檔第 15 行 `profile bwrap /usr/bin/bwrap` 確實掛在 /usr/bin/bwrap。第 36 行「bubblewrap 套件已是 0.11」講的是 bwrap 本身，歸屬正確。結論：建議 4 已修好，CI 行為不變。
- docs/agents/project.md：第 36 行改為「Ubuntu 26.04 的 apparmor 套件內建放行 bwrap 的 profile `bwrap-userns-restrict`，作法見 ci.yml」，歸屬正確，其餘文字不變。上一份建議 4 的後半句（補 24.04 的作法）寫的是「需要時」，TBD-6 只採歸屬更正，屬使用者選擇範圍內。結論：建議 4 已修好。
- docs/issues/issue-92/evidence/local-regression.md：第 17 行補「只算頂層測試；CI 紀錄的 1109 含子測試」；第 29 行改為 4 項在本機與 CI 都沒跑到、本 issue 沒有它們的執行結果。我用 `gh run view 47112520303 --log` 逐一核對：TestINT001（int_test.go:33）、TestINT007（int_test.go:95）、TestINT001Unit（adapter_test.go:34）、TestDaemon_ThreeFace_HostileWorkspaceConfig_CannotEscapeReadOnly（daemon_test.go:2347）都以「no model credentials configured in this environment」SKIP；同一個 log 的 Test 步驟頂層 `--- PASS` 為 733，與 1109 含子測試的口徑說明相符。引用的 ci-verification.md「AC-2」節（第 37 行起）的 SKIP 表確實列了這 4 項。結論：建議 1、建議 6 已修好，AC-3 的結論不變（跳過紀錄本來就完整，這次只消除兩份證據的矛盾）。
- docs/issues/issue-92/README.md：db60395 新增 `## 現況`（位在 `## 概述` 之後）與狀態改為審查通過，verify-artifact 判為記帳變更；883c61e 新增 TBD-3～TBD-8、Timeline 一列、狀態改為 `待覆審`（不是特殊狀態值，表示階段）。概述、涉及檔案、驗收條件、計畫步驟與其他欄位沒有改動，`**核准 commit**` 仍是 `6a0f60a`，核准有效。結論：無問題，TBD 寫法見下節。
- docs/issues/issue-92/review-84d2eef.md：db60395 新增，883c61e 沒有修改。

### 待確認事項 TBD-3～TBD-8 的寫法與內容

- 寫法：六列都照範本表格補列，狀態欄以 `已解決` 或 `不影響本次交付` 開頭並附 2026-12-03 與結論；整份 README 沒有小於號（grep 無結果）；行首都是 `|`，沒有粗體或 `[` 開頭的行。
- 與使用者選擇一致：建議 1、6 併入 TBD-3 為已解決，建議 4 為 TBD-6 已解決，兩者都有對應修改；建議 2 為 TBD-4 記入待確認，建議 3、5、7 為 TBD-5、TBD-7、TBD-8 不修，都沒有對應的檔案修改。
- 去向與理由：TBD-4 的追蹤是本 issue 尚待執行的 AC-4（步驟 6），並附當下不影響交付的具體理由（run 47112520303 的 28 個 SKIP 已全部分類，bwrap 步驟會先擋下 namespace 被拒），AC-4 的觀察者讀同一份 README，看得到這一列。我核對 internal/backend/opencode/process_tree_test.go:67 的略過訊息是「bwrap cannot create a PID namespace here; skipping the PID namespace case」，可以用來搜尋；run 47112520303 中 `cannot create a PID namespace` 與 `namespace unavailable` 出現 0 次。TBD-5 的結論正確，出處寫反見 NICE TO HAVE 1。TBD-7 以 TBD-2 的授權為理由，具體且可追溯。TBD-8 的說法屬實：docs/agents/readme-templates.md:126、:205 的範本就是 `**風險**: Low | Medium | High\`。

### 受影響之處

- ci.yml 只改註解，上一份報告對 AC-1、AC-2 的 CI 證據、失敗面與供應鏈的結論都不受影響。分支 run 47114453182（84d2eef）已 success；883c61e 的 run 47116179387 審查時仍在執行，本報告沒有引用它，它與已驗證的 170eb45 之間沒有 workflow 步驟或程式差異。
- `git diff --stat 4b29676 883c61e -- ':!docs' ':!.github'` 無輸出，被測程式仍與 v1.3.0 相同，AC-3 的範圍不變。
- project.md 是常青文件，改動只影響 AppArmor 歸屬的敘述；`grep` 全專案 docs 與 .github，舊說法只剩 README 步驟 5 的引文（NICE TO HAVE 2）與 TBD-6 本身的描述。
- 沒有程式碼變動，不需要重跑測試。

### 沿用

其餘查核維度（驗收與證據、相關失敗面、需求、架構、安全、品質、TBD-1、TBD-2、豁免）沿用 review-84d2eef.md。

### 本輪新增的限制

- 883c61e 的分支 CI run 47116179387 在審查時尚未完成，未引用；判定依據是增量沒有改動任何步驟或程式。
- local-regression.md 的本機數字（732、29）仍是實作者的紀錄，本輪只核對新增說明與 CI log 的一致性。

## 流程判定
PASS

PASS 只適用於上列 Reviewed HEAD SHA；之後提交 README 記帳區段與本報告以外的檔案會讓它失效，提交前先告知使用者（review-evidence.md「審查之後的提交」）。
