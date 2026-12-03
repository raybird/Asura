# 審查報告
- 範圍：完整交付範圍（TARGET main 576e29e，5 個提交 6a0f60a、608a8cd、023fb20、170eb45、84d2eef）
- Reviewed BASE SHA：576e29e2b26594a5b4ef93a97c3412f878cccb2a（`git merge-base main 84d2eef` 核對相符）
- Reviewed HEAD SHA：84d2eef4cca5cb030d0400a9aa3c89f6df271155
- Reviewed patch-id：96433b7547ee97f357e2b9c99de0d289b94ee9ad
- 獨立 reviewer：Claude Code 獨立 subagent（非實作者），審查日期 2026-12-03
- 風險：Medium（外部平台行為未知；只動 workflow 與文件，產品程式無變更）
- 核准基線：`**核准 commit**` 為 `6a0f60a`；以 acceptance.md 的 pattern 推導最後修改 `**核准來源**` 行的提交亦為 6a0f60af6f8148e52e171644a49f3bcef015363a，兩者一致

## 問題與風險

MUST FIX：無

SHOULD FIX

1. docs/issues/issue-92/evidence/local-regression.md:29 寫「依賴 OpenCode 1.18.23 加 bwrap 的 TestINT001、TestINT001Unit、TestINT007 與 ThreeFace 在本機沒跑到；CI 會安裝 OpenCode 1.18.23，這幾項由 AC-2 的 CI run 補上」。這句在 6a0f60a（CI 結果出來前）寫下，實際上 run 47112520303 這 4 項全部以「no model credentials configured in this environment」SKIP（我從 log 逐一核對），ci-verification.md:19 也承認「這幾項在 CI 本來就不會跑」。兩份證據互相矛盾，讀者只看 local-regression.md 會以為 v1.3.0 的 INT001／INT007／ThreeFace 已在某處跑過，實際上本機與 CI 都沒跑到。AC-3 只要求有跳過紀錄，紀錄本身完整（CI 側的跳過清單正確），所以不阻擋判定。建議：在 README `## 待確認事項` 補一列更正（記帳區段，PASS 沿用），寫明這 4 項在本機與 CI 都未執行、原因分別是本機 OpenCode 版本不符與 CI 無模型憑證；或直接改 evidence 後重新審查。
2. AC-2 判準與對照組只涵蓋「bwrap 不存在」這一種失敗模式，沒有涵蓋本 issue 實際的失敗模式「bwrap 存在但建立 namespace 被拒」（docs/issues/issue-92/evidence/ci-verification.md:5-17、docs/issues/issue-92/README.md:24 的檢查方式「確認不含 bwrap」）。我在本機放一個 `--version` 正常、其餘回 `bwrap: setting up uid map: Permission denied` 的假 bwrap 重跑 clisandbox、opencode、antigravity：clisandbox 的 SKIP 原因是 `run_test.go:59: namespace unavailable` 與 `run_test.go:251: namespace unavailable`，不含「bwrap」字樣；internal/backend/opencode/process_tree_test.go:67 在 namespace 不可用時只 `t.Log` 後略過 PID namespace 子案例，不產生任何 `--- SKIP`。只用「SKIP 原因含 bwrap」關鍵字比對會漏掉這些。本次結論不受影響：實作者在 evidence 把 28 個 SKIP 全部分類（我獨立重算 47112520303：codex 7、無模型憑證 4、ASURA_VERIFY_LIVE 13、live OAuth 2、opt-in 2，合計 28），我另查 `namespace unavailable`、`namespaces unavailable`、`cannot create a PID namespace` 在該 run 出現 0 次；且 ci.yml 的 bwrap 步驟在進測試前就會以 namespace 失敗擋下（紅燈基線 47069610968 證明）。但 AC-4 會沿用同一判準，建議 AC-4 觀察時同樣把所有 SKIP 原因完整分類，並額外搜尋 `namespace unavailable` 與 `cannot create a PID namespace`，記入 AC-4 證據。
3. AC-4 的狀態處理（docs/issues/issue-92/README.md:77）寫「合併後記為 `等待外部驗收窗`」。依 docs/AGENTS.md「有特殊意義的狀態值」，PR 已合併、仍有未豁免的未執行驗證時記 `等待外部驗收窗`，流程契約 2.7 起由合併後記錄觀察證據的提交改成 `已完成`。若等到合併後才另做提交改狀態，合併進 main 的 README 會停在 `待審查` 或 `審查通過`，懸置掃描與 dev-cycle 在那段時間會把已合併 issue 判讀錯。步驟 6 已寫好事件（main 的第一個 push run 完成）、判斷方式（`gh run list`）與判準（同 AC-2），符合該狀態值的必要記錄。建議在合併前最後一個記帳提交就把 `**狀態**` 寫成 `等待外部驗收窗`（記帳區段，PASS 沿用），合併後記錄 run 編號的提交再改 `已完成`。

NICE TO HAVE

4. .github/workflows/ci.yml:36-37 與 docs/agents/project.md:36 都說 AppArmor profile `bwrap-userns-restrict` 是「bubblewrap 套件自帶」。本機 Ubuntu 26.04.1 以 `dpkg -S /etc/apparmor.d/bwrap-userns-restrict` 查到的擁有者是 `apparmor` 套件，不是 `bubblewrap`。在 26.04 預設安裝下兩個套件都在，所以實際效果不變，只是歸屬寫錯。另外，原本 project.md 的「Ubuntu 需 AppArmor 放行，作法見 ci.yml」也適用 24.04 本機開發；改寫後 ci.yml 不再有 24.04 的 profile 範例，24.04 開發者只能從 git 歷史（576e29e 的 ci.yml）找。建議把措辭改成「Ubuntu 26.04 的 apparmor 套件自帶 profile」，需要時補一句 24.04 要自行載入 profile、可參考 576e29e 的 ci.yml。
5. docs/issues/issue-92/README.md:11「不在範圍：bwrap 步驟以外的 CI 步驟調整」與實際把 Playwright 升級到 1.65.1（ci.yml:71）不一致。授權可追溯：TBD-2 記了使用者原話「升級到 1.65.1」，涉及檔案也已更新，所以只是概述措辭過時，不影響判定。
6. docs/issues/issue-92/evidence/local-regression.md:17 的「732 個 `--- PASS`」只算頂層測試，ci-verification.md 的「1109 個（含子測試）」算法不同，兩份數字並排時容易誤讀成本機少跑很多。我核對過：CI 頂層 PASS 是 733，本機 732 加 29 個 SKIP 與 CI 733 加 28 個 SKIP 都是 761，差異只在 TestOpenCodeProbe_Live（CI PASS、本機 SKIP）。建議註明計數口徑。
7. docs/issues/issue-92/README.md:90 `**風險**: Medium\` 行尾是反斜線，其他 metadata 行用兩個空白換行。6a0f60a 就已如此，判讀看開頭的詞所以沒有影響，只是寫法不一致。

## 已查核維度

### 驗收與證據

- 核准來源：`git diff 6a0f60a 84d2eef -- docs/issues/issue-92/README.md` 只改了涉及檔案、核准 commit 回填（待提交改成 6a0f60a）、待確認事項（TBD-1 已解決、新增 TBD-2）、步驟狀態與完成證據、Timeline、狀態欄；`## 驗收條件` 的 AC-1～AC-4 條文與失敗路徑沒有任何改動，原核准有效。核准來源引用的兩句使用者原話與 `gh issue view 92` 的「驗收」段一致；逐題確認的答案無法從 repo 外部重新取得，以 README 記錄為準。Small 加 Medium 風險，每條 AC 都有失敗路徑，也記了 `**核准 commit**`，符合 acceptance.md。
- AC-1（26.04 runner 上 bwrap 步驟通過）：我重新核對 run 47078867588（push、608a8cd）。Set up job 為 Ubuntu 26.04.1 LTS、Image ubuntu-26.04、Version 20261122.9.1；步驟 log 有 `bubblewrap is already the newest version (0.11.1-1ubuntu0.3)`、`bubblewrap 0.11.1`、`kernel.apparmor_restrict_unprivileged_userns = 1`、`bwrap-userns-restrict`，aa-status 列出 bwrap、unpriv_bwrap；步驟結論 success。紅燈基線 run 47069610968（main、576e29e，同映像 20261122.9.1）的舊步驟以 `bwrap: setting up uid map: Permission denied` 失敗，Vet 之後全部 skipped。最終 HEAD 的 run 47112520303（映像 20261129.15.1）同一步驟也是 success。結論：成立，與 evidence 記錄一致。
- AC-2（分支 CI 全綠且沒有因 bwrap 跳過）：run 47112520303（push、170eb45）的 job 與 Install bubblewrap、Vet、Test with Race Detector、Lifecycle performance probe、Web memory UI probe、Web Git memory browser probe、Build CLI 全部 success，沒有 skipped。Test 步驟我自己算出 1109 個 `--- PASS`、0 個 `--- FAIL`、28 個 `--- SKIP`、25 個 package ok，SKIP 原因分布與 evidence 表格完全相符。`runtime_verify_test.go:153: bwrap unavailable:` 確實是負向子案例標籤，不是 SKIP（它下方是 antigravity 的預期拒絕輸出，所屬測試 PASS）。瀏覽器探測 log 有 `PASS real Chromium: ...`，而且沒有 Playwright 的「OS not officially supported」警告。對照組：我在本機照 evidence 命令重跑，`PATH=/snap/bin` 時 `run_test.go:29: bwrap unavailable`、`--- SKIP`、`ok`，正常 PATH 時 `--- PASS: TestProcessCancellation (2.53s)`，與記錄相符。170eb45 到 84d2eef 只有 issue 文件與 evidence 變動，workflow 與程式相同，證據可沿用到被審查 HEAD。判準的涵蓋缺口見 SHOULD FIX 2。結論：成立。
- AC-3（v1.3.0 測試紀錄）：`git rev-parse v1.3.0` 為 4b29676；`git diff --stat 4b29676 576e29e -- ':!docs'`、`git diff --stat 4b29676 170eb45 -- ':!docs' ':!.github'`、`git diff --stat 4b29676 84d2eef -- ':!docs' ':!.github'` 都沒有輸出，被測程式與 v1.3.0 相同。本機紀錄列了 vet、race 測試、build 的結果與 29 個跳過的原因；CI 紀錄是 run 47112520303 的 28 個跳過與原因。本機命令與輸出由實作者提供，我只重跑了對照組那一項，其餘本機數字無法獨立重現。結論：成立；local-regression.md:29 的錯誤預期見 SHOULD FIX 1。
- AC-4（合併後 main 的 push CI 綠燈）：合併後才能觀察，目前未執行，屬於合法的等待外部驗收窗。步驟 6 記了事件、判斷方式與判準，窗口前的工作（AC-1～AC-3）已有證據。狀態欄的轉換時機見 SHOULD FIX 3。結論：處理方式可接受，不阻擋 PASS。
- 其他 run：run 41752255372（main、b63dd6e，2026-11-04）是 ubuntu-24.04、映像 20261025.353.1，全部 success，29 個 SKIP（多出的一個是 TestOpenCodeProbe_Live 的 credential/network），與 evidence 描述相符。v1.3.0 的 Release run 47068557739（push、v1.3.0、4b29676）是 ubuntu-26.04、映像 20261122.9.1，所有步驟 success，與 TBD-1 結論相符。被 concurrency 取消的 run 47112303056（023fb20）確實是 cancelled。

### 相關失敗面

- bwrap 版本不足：輸入是 26.04 之後的 bubblewrap 降到 0.10 以下，或版本字串格式改變。預期步驟失敗。這個步驟用 `bash -e {0}`（log 確認），沒有 pipefail。不過 `dpkg --compare-versions` 本身是獨立命令，我在本機實測 `0.9.0` 與空字串都回 1，`bash -e` 下會讓步驟立即失敗；bwrap 不存在時，前一行 `bwrap --version` 就會先失敗。判定：有覆蓋。
- 診斷指令加 `|| true`：sysctl、`ls | grep`、`aa-status | grep` 只輸出診斷資訊，真正的閘門是後面兩條沒有 `|| true` 的 bwrap 命令；紅燈基線證明 namespace 被拒時這兩條會讓步驟失敗。判定：不會掩蓋問題。
- namespace 被拒但 bwrap 存在：在 CI 由 bwrap 步驟擋下，有 47069610968 這個紅燈；測試層的 SKIP 判準有缺口，見 SHOULD FIX 2。判定：CI 有覆蓋，判準文件需要補強。
- runner 映像滾動更新：ubuntu-26.04 只固定 OS 版本，映像版本仍會更新（本次已從 20261122.9.1 變成 20261129.15.1，兩次都綠燈）。apt 套件不鎖版本；如果 Ubuntu 更新改變了 bwrap 行為，版本檢查與兩條 namespace 驗證會讓步驟明確轉紅，不會靜默通過。判定：可接受。
- release.yml 改成 ubuntu-26.04：這個分支沒有實際觸發 Release。依據是 v1.3.0 的 Release 已在同一映像上成功，而且 scripts/release/build-archives.sh:15 以 `CGO_ENABLED=0` 建置靜態執行檔，runner 的 glibc 版本不影響使用者端相容性。用 `workflow_dispatch --ref {tag}` 補發舊 tag 時，會用該 tag 上的 workflow 檔，不受這次修改影響。判定：風險低，證據足夠。
- Playwright 1.65.1：npm 上 1.65.1 存在（目前 latest 是 1.65.2）。我下載 playwright-core 比對，1.60.0 沒有任何檔案提到 ubuntu26.04，1.61.0 與 1.65.1 都有，與 TBD-2 的說法相符。`install --with-deps` 在 26.04 以 sudo apt 安裝相依套件成功，下載 Chrome for Testing 159.0.8154.6，探測 PASS。判定：有覆蓋。
- 供應鏈：bubblewrap 從原本「固定 release 原始碼 sha256」改成 Ubuntu 官方簽章套件庫的發行版套件。來源信任度相當，但 CI 不再鎖定確切的 bubblewrap 版本，只保證 0.10 以上；development.md 已把「固定版本 bubblewrap」改成「bubblewrap 0.10 以上」，與做法一致。判定：可接受。

### 需求、架構、安全、品質（含重複與過度設計）

- 需求：只改 ci.yml、release.yml 與兩處常青文件，都在 README 涉及檔案範圍內；Playwright 升級與 runs-on 明寫分別有 TBD-2、TBD-1 的使用者決定。產品程式零變更。
- 架構與安全：沒有新的權限或 secret。舊做法載入的 `asura-ci-bwrap` 是 `flags=(unconfined)` 的寬鬆 profile；新做法改用系統 profile `bwrap`（搭配 unpriv_bwrap 堆疊），放行範圍沒有擴大。
- 常青文件：docs/agents/project.md:17（Playwright 1.65.1）、:36（AppArmor 敘述）與 docs/development.md:15 都和最終 ci.yml 一致；措辭上的小誤差見 NICE TO HAVE 4。docs/guides/runtimes.md:124 寫 Ubuntu 24.04、Debian 12 的套件是 0.9.0，對使用者仍然正確，不改是合理的。README.md 只說 OpenCode 需要 bwrap 0.10 以上，沒有提到 Ubuntu 版本或 CI，不需要改。CHANGELOG 只在發版時更新，CI 變更不觸發。
- 簡單優先與手術式修改：ci.yml 刪掉了自建 bwrap 與自訂 profile，淨減少行數。保留三行 `|| true` 診斷與一行版本檢查：版本檢查直接對應 AC-1 的「0.10 以上」；診斷行對這類 runner 變動的排查有實際價值，成本很低。我不認為這是過度設計。註解有日期與 issue 編號，沿用檔案既有風格。
- 重複：沒有。

### 豁免、待確認與限制

- Gate 豁免：無。
- TBD-1 已解決：使用者看過 runner 版本後選「兩個都明寫 ubuntu-26.04」；ci.yml:17、release.yml:23 的 grep 結果與決定一致。對交付的影響是 release.yml 未經實際觸發驗證，以 Release run 47068557739 與靜態建置作為依據，我核對後同意。
- TBD-2 已解決：使用者選「升級到 1.65.1」，相容性說法我已用 playwright-core 套件內容核對；分支 CI 的瀏覽器探測 PASS。
- 限制：本機 race 測試的完整輸出（732／29）、本機 Playwright 1.65.1 的 PASS 與逐題確認的原話，都是實作者的紀錄，我沒有重跑。AC-1 註明「兩件事各自的影響沒有分開驗證」（拿掉自建 bwrap、拿掉自訂 profile），26.04 上舊做法失敗的確切原因仍未定位。這屬於實作者揭露的限制，不構成缺失；若之後要回到自建 bwrap，需要重新調查。審查時 84d2eef 的分支 CI run 47114453182 仍在執行中，本報告沒有引用它；它與 170eb45 的差異只有 issue 文件。

## 流程判定
PASS

PASS 只適用於上列 Reviewed HEAD SHA；之後提交 README 記帳區段與本報告以外的檔案會讓它失效，提交前先告知使用者（review-evidence.md「審查之後的提交」）。
