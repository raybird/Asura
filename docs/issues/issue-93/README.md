# Issue 93 - 支援 OpenCode 2.x：版本解析與以探針驗證 CLI 契約

## 文件清單
- [implementation-plan.md](./implementation-plan.md)

## 概述

GitHub [#93](https://github.com/raybird/Asura/issues/93)。2026-12-03 安裝 OpenCode v2.4.4 後執行 `asura runtime verify opencode`，結果為 `version_failed`，在任何探針之前就被擋下。Codex 0.173.0 以同一個指令通過 5 項探針，表示 #73「通過驗證即可使用」的機制本身可用。

本 issue 讓 OpenCode 2.x 能走完 `runtime verify`：先修版本解析，再以探針的真實結果決定 2.x 需要的調整。以探針結果判斷支援，不放寬成只看回應就算支援；內建身分維持 1.18.23，1.18.x 既有行為不變。與 #92（CI 紅燈）無關。

### 2026-12-03 本機 OpenCode v2.4.4 實測

- `opencode --version` 輸出 `opencode v2.4.4`。`ProbeVersionCommand` 以共用的 `validVersion` 檢查原始輸出，含空白直接判 `version_failed`；`validateOpenCodeVersion`、`Version()` 也都把原始字串交給 admission。1.18.x 輸出純版本號，所以沒遇到。
- `opencode run --help`：`--dir` 與 `--pure` 都已移除；`--format json`、`--agent`、`--auto`、`--model` 仍在。
- 2.x 的 `run` 預設連到「background service」（`opencode service start/stop/status` 管理），`--standalone` 才改用自己的私有 server，另有 `--server` 可指定網址。若 `run` 連到沙箱外的背景服務，模型的工具會在背景服務行程裡執行，#75 的 bwrap 沙箱、唯讀角色的隔離設定與取消回收都可能被繞過。本機實測時 `opencode service status` 為 `stopped`；`run` 是否會自動啟動服務、沙箱內能否找到沙箱外的服務，尚未實測。
- 本機沒有內建版本 1.18.23 的執行檔（`~/.cache/asura-probe-issue-2` 不存在，PATH 上是 2.4.4）；CI 以 `npm install -g opencode-ai@1.18.23` 安裝，但沒有模型憑證。

## 現況

**現行 review**: review-c00ec10.md

## 關鍵差異

| 項目 | 變更前 | 變更後 |
|------|--------|--------|
| OpenCode 2.x 的 `--version`（`opencode vX.Y.Z`） | `version_failed`，探針不執行 | 解析為 `X.Y.Z`，未驗證時為 `version_unverified`，可執行 `runtime verify` |
| 無法解析的版本輸出 | `version_failed` | 不變 |
| 2.x 的 workspace 指定 | `--dir`（2.x 已移除） | 依探針結果決定，預期以行程 cwd 指定 |
| 2.x 是否連到背景服務 | 未處理（預設會連） | 一律 `--standalone`，使用自己的私有 server |
| 2.x 寫入角色沙箱內的 `~/.local/state/opencode/pty` | 可寫掛入：看得到主機 pty daemon 的紀錄（`service.json`，含 socket 路徑與 token），沙箱內 pty daemon 的紀錄也寫回主機 | 以 tmpfs 遮住，只有這次執行自己的紀錄，執行結束即丟 |
| 1.18.x 的執行參數與內建身分 1.18.23 | `run --format json --dir …` | 不變 |

## 涉及檔案

```text
internal/backend/
├── probe_process.go          # 可改：讓 adapter 提供版本正規化（不改 validVersion）
├── inventory.go              # 不可觸及：共用 validVersion 不放寬
├── opencode/
│   ├── adapter.go            # 可改：版本解析、2.x 執行參數
│   ├── identity.go           # 可改：verify 規格使用解析後版本
│   ├── inventory.go          # 可改：Probe 使用解析後版本
│   ├── parser.go             # 視探針結果：2.x JSON 事件格式不同時才改
│   └── sandbox.go            # 可改：2.x 遮住 state 目錄下的 pty 紀錄；其他 bind 視探針結果
├── verification/             # 不可觸及：探針判準不放寬
└── codex/ omp/ antigravity/  # 不可觸及
internal/audit/               # 不可觸及
docs/guides/runtimes.md       # 可改：OpenCode 2.x 支援方式
```

## Gherkin 驗收劇本

```gherkin
Feature: OpenCode 2.x 經探針驗證後可使用

  Background:
    Given 主機有可建立 user namespace 的 bwrap
    And 內建身分仍是 OpenCode 1.18.23

  @SCN-001
  Scenario: 2.x 的版本字串可被解析
    Given PATH 上的 OpenCode 執行 --version 輸出 "opencode v2.4.4"
    When 使用者執行 asura runtime verify opencode
    Then 結果不是 version_failed
    And 探針以版本 "2.4.4" 的身分執行

  @SCN-002
  Scenario Outline: 無法解析的版本輸出仍判為 version_failed
    Given OpenCode 執行 --version 輸出 <輸出>
    When Asura 探測 OpenCode 或執行 asura runtime verify opencode
    Then 結果為 version_failed，不執行任何探針

    Examples:
      | 輸出                        |
      | "opencode v2.4.4 extra"    |
      | "opencode v"               |
      | 空字串                       |

  @SCN-003
  Scenario: 2.x 的探針結果寫入驗證紀錄
    Given PATH 上是 OpenCode 2.4.4，尚無驗證紀錄，模型憑證可用
    When 使用者執行 asura runtime verify opencode
    Then OpenCode 適用的探針（輸出、workspace 邊界、唯讀、取消）逐項印出結果
    And 全部通過時驗證紀錄寫入 2.4.4 與其執行檔雜湊，任一失敗時不寫入
    And 每個失敗項在本 issue 的證據記錄原因與處理決定

  @SCN-004
  Scenario: 2.x 不使用背景服務
    Given PATH 上是已驗證的 OpenCode 2.x
    When Asura 以任一角色執行 OpenCode 任務
    Then OpenCode 使用自己的私有 server，背景服務的狀態不因這次執行改變
    And 取消任務後沒有殘留的 OpenCode 或模型啟動的行程
    And 若 --standalone 仍會啟動或連上背景服務，2.x 不寫入驗證紀錄，判為不支援

  @SCN-007
  Scenario: 2.x 寫入角色看不到主機的 pty daemon 紀錄
    Given 主機的 ~/.local/state/opencode/pty 有 pty daemon 的紀錄（service.json，含 socket 路徑與 token）
    When Asura 以寫入角色執行 2.x 任務，模型在沙箱內列出或連線該目錄的 socket
    Then 沙箱內看不到主機 pty 目錄的內容，無法經由它在沙箱外執行命令
    And 任務本身的 shell 命令照常執行

  @SCN-005
  Scenario: 1.18.x 行為不變
    Given OpenCode 是內建身分 1.18.23
    When Asura 以唯讀角色與寫入角色執行任務
    Then 啟動參數與 issue 前相同，仍免驗證即可使用
    And 既有測試全部通過

  @SCN-006
  Scenario: 未驗證的 2.x 以 version_unverified 拒絕
    Given PATH 上是 OpenCode 2.4.4，尚無驗證紀錄
    When daemon 探測 runtime 清冊
    Then OpenCode 為 unavailable，原因是 version_unverified，而不是 version_failed
```

## Gherkin 核准紀錄
- **核准 commit**: `9ffaab7`
- **核准來源**: 2026-12-03 使用者在 GitHub #93 寫明驗收「OpenCode 2.x 的 `--version` 輸出能被解析，`runtime verify opencode` 不再因版本字串失敗」「2.x 的 5 項探針全部通過並寫入驗證紀錄，或每個失敗項都有記錄的原因與處理決定」「1.18.23 內建身分與既有測試不受影響」（SCN-001、SCN-003、SCN-005）。2026-12-03 使用者逐題回答：2.x「一律 --standalone」（SCN-004）、版本解析範圍「照建議」（SCN-002）、未驗證 2.x 改為 version_unverified「接受」（SCN-006）。2026-12-03 使用者回答 TBD-1：遮 pty socket、HTTP API 另開 issue（SCN-007）

全部 Scenario 於 2026-12-03 核准

## 實作步驟

任務清單見 [implementation-plan.md](./implementation-plan.md)「實作步驟」。

## 風險與首要驗證

- **最大風險**：2.x 的 CLI 契約（workspace 指定、背景服務、JSON 事件、data／state 位置）未經實測；若 `run` 連到沙箱外的背景服務，寫入角色的 bwrap 沙箱、唯讀角色的隔離設定與取消回收會被繞過，而輸出看起來仍然正常。
- **風險等級與理由**：High。核心外部行為尚未確認，且失敗會破壞安全邊界（沙箱、唯讀、取消）。
- **首要驗證**：先做最小的版本解析修正，讓 `asura runtime verify opencode` 能對 2.4.4 執行；同時以契約探測確認背景服務的行為（`run` 是否自動啟動或連上既有服務、`--standalone` 是否完全不碰它）與 2.x JSON 事件樣本。主要參數調整等這些結果出來再做。
- **選擇理由**：探針就是 #73 定義的支援判準，跑一次就能拿到 2.x 每個邊界的真實失敗點；背景服務是探針可能測不全的部分（例如服務剛好沒在跑），所以另做有對照組的契約探測。
- **完成證據**：`evidence/verification.md`（步驟 1 建立）記下 2.4.4 的探針逐項結果、背景服務對照組（不加與加 `--standalone` 時 `opencode service status` 與行程樹的差異）、2.x JSON 事件樣本，以及每個失敗項對應的後續步驟。

## 待確認事項

| 編號 | 事項 | 狀態 | 影響 |
|------|------|------|------|
| TBD-1 | 使用者自己啟動 OpenCode 背景服務時，服務的 pty daemon socket 在 `~/.local/state/opencode/pty`，而寫入角色沙箱以可寫方式掛入 state 目錄；服務的 HTTP API 也在 127.0.0.1 上。沙箱內的命令能否經由它們在沙箱外執行，尚未實測 | 已解決（2026-12-03）：使用者選「本 issue 先實測沙箱內能否連上主機的 pty socket 當紅燈，2.x 寫入角色沙箱用 tmpfs 遮住 state/opencode/pty；HTTP API 屬於沙箱未隔離網路的既有問題，另開 issue 追蹤」，pty 部分列為 SCN-007；追蹤：HTTP API 於 #94 | 影響 SCN-004 與寫入角色沙箱的範圍；見 evidence/verification.md「(b) 背景服務」 |
| TBD-2 | review-5029613 的兩個 `需決策`：MUST FIX 1（2.x 唯讀角色取消後可能殘留子行程）要補證據還是豁免；SHOULD FIX 1（workspace 涵蓋 state/pty 時遮蔽被蓋掉）要拒絕還是接受 | 已解決（2026-12-03）：使用者選 MUST FIX 1 補 live 證據（做法 A）、SHOULD FIX 1「拒絕執行」：2.x 寫入角色遇到 workspace 等於或包含 `{state}/pty`（兩邊先解析 symlink）時以 unsupported 拒絕，1.x 不受影響 | SCN-004 的唯讀角色證據；2.x 寫入角色可接受的 workspace 範圍；見 evidence/verification.md「審查後修正」 |

## Timeline

| 日期 | 異動 |
|------|------|
| 2026-12-03 | 建立；SCN-001、SCN-003、SCN-005 依 GitHub #93 的驗收核准；SCN-002、SCN-004、SCN-006 依使用者逐題回答核准 |
| 2026-12-03 | 依 TBD-1 的回答新增並核准 SCN-007；HTTP API 另開 #94 |
| 2026-12-03 | SCN-007 措辭修訂：實測發現 pty 目錄放的是各 pty daemon 的 service.json（socket 路徑與 token），socket 本身在 /tmp/opencode-pty-{uid}（沙箱已遮住 /tmp）；判準仍是沙箱內看不到主機 pty 目錄的內容，必要檢查不變 |
| 2026-12-03 | SCN-003 措辭修訂：issue 原文的「5 項探針」照 Codex 列入唯讀沙箱探針，OpenCode 的探針集合本來就是 4 項（`verification.Probes` 只對提供 ReadOnlySandbox 的 Codex 加入），必要檢查不變 |
| 2026-12-03 | review-5029613 RETURN TO execute-task。使用者決定 SHOULD FIX 1 拒絕執行（workspace 涵蓋 pty 目錄時 unsupported），S2、S3、S4、N1、N2 修正，N3、N4 不修；MUST FIX 1 補唯讀角色取消的 live 證據 |
| 2026-12-03 | review-0851c7d PASS，附 SHOULD FIX 1（XDG_STATE_HOME 是 symlink 時 pty 重疊檢查被繞過）與兩項 NICE；使用者決定三項都修，修正後重新覆審 |
| 2026-12-03 | review-c00ec10 PASS，附一項 NICE（symlink 測試未涵蓋 pty 目錄尚不存在的情境；reviewer 已實測函式正確）；使用者決定不補，記在 PR 限制 |

---
**建立日期**: 2026-12-03  
**分級**: Medium — 改動集中在 OpenCode adapter 單一 package，另有共用探測函式的小幅擴充  
**風險**: High\
**狀態**: 審查通過（review-c00ec10）
