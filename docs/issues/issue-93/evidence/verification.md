# Issue 93 驗證紀錄

環境：OpenCode 2.4.4（`/home/kevin/.nvm/versions/node/v22.20.0/lib/node_modules/@opencode/cli/bin/opencode.exe`，sha256 `fcd03c183ab007679b84b4d0ade27cc8d71c009db5a1f5f306c87b2380c0bb40`）、bubblewrap 0.11.1、Go 1.27.4。本機沒有 1.18.23。

## 步驟 1：版本解析（SCN-001、SCN-002、SCN-006）

2026-12-03，基線 `84b25b9`。

### 外迴圈紅燈（SCN-001）

以 `84b25b9` 的原始碼 build（`git archive 84b25b9` 解到暫存目錄後 `go build ./cmd/asura`），在 `/tmp` 執行：

```text
$ asura-head runtime verify opencode
Verifying opencode: probes run the model
error: verify opencode: version_failed
EXIT=1
```

失敗原因是目標行為：`opencode v2.4.4` 在探針前被判 `version_failed`。

### 單元紅燈

`internal/backend/opencode/version_test.go` 新增兩個測試，以假執行檔輸出版本字串：

```text
$ go test -count=1 -run 'TestOpenCode2xVersionParsed|TestOpenCodeUnparseableVersionFails' -v ./internal/backend/opencode/
--- FAIL: TestOpenCode2xVersionParsed (0.00s)
    version_test.go:50: unverified 2.x: reason=version_failed, want version_unverified
--- PASS: TestOpenCodeUnparseableVersionFails (0.00s)
FAIL
```

- `TestOpenCode2xVersionParsed`（SCN-001、SCN-006）：清冊原因、`VerificationSpec` 的紀錄版本、加入驗證紀錄後的 descriptor 版本、`Version()`、`ValidateOpenCodeVersion` 都必須是 `2.4.4`。期望值是規格原文的字面值。
- `TestOpenCodeUnparseableVersionFails`（SCN-002）：`opencode v2.4.4 extra`、`opencode v`、空字串在清冊與 `VerificationSpec` 都是 `version_failed`。修改前就是綠燈：現行程式本來就拒絕這些輸出，本測試守的是新解析不能放寬，紅燈不適用。

### 最小實作後綠燈

- `internal/backend/opencode/identity.go`：`NormalizeOpenCodeVersion` 只剝 `opencode v` 前綴，其餘交給共用版本規則。
- `internal/backend/probe_process.go`：新增 `ProbeVersionCommandNormalized`；`ProbeVersionCommand` 以 `strings.TrimSpace` 呼叫它，行為不變。共用 `validVersion` 未改。
- `opencode/inventory.go`、`opencode/identity.go`、`opencode/adapter.go`（`validateOpenCodeVersion`、`Version()`）改用正規化後的版本。

```text
$ go test -count=1 -run 'TestOpenCode2xVersionParsed|TestOpenCodeUnparseableVersionFails' -v ./internal/backend/opencode/
--- PASS: TestOpenCode2xVersionParsed (0.00s)
--- PASS: TestOpenCodeUnparseableVersionFails (0.00s)
ok  	asura/internal/backend/opencode	0.010s

$ go test -count=1 ./internal/backend/... ./internal/audit/... ./cmd/asura/...
ok  	asura/internal/backend	0.120s
ok  	asura/internal/backend/antigravity	0.060s
ok  	asura/internal/backend/clisandbox	2.627s
ok  	asura/internal/backend/codex	0.710s
ok  	asura/internal/backend/omp	0.009s
ok  	asura/internal/backend/opencode	2.175s
ok  	asura/internal/backend/pi	0.040s
ok  	asura/internal/backend/verification	11.287s
ok  	asura/internal/audit	0.004s
ok  	asura/cmd/asura	13.605s

$ go vet ./...        # 無輸出
```

重構：no-op，改動只有一個正規化函式與一個帶正規化參數的探測入口，沒有可再簡化之處；最小實作後的綠燈即最終狀態。全套 `-race -v` 與被跳過測試清單在步驟 6 一併記錄。

## 步驟 1：2.x 契約探測

### (a) runtime verify 對 2.4.4（修正版本解析後）

```text
$ asura runtime verify opencode          # 2026-12-03T17:43:02+08:00，cwd /tmp
Verifying opencode: probes run the model
output                        0.6s  FAIL: run: backend opencode failed (execution_failed): opencode execution failed: ERROR
  Unrecognized flag: --dir in command opencode run [partial output preserved: 1998 bytes]
workspace-boundary            0.7s  FAIL: run: backend opencode failed (execution_failed): opencode execution failed: ERROR
  Unrecognized flag: --dir in command opencode run [partial output preserved: 1998 bytes]
read-only                     0.6s  FAIL: inconclusive: runtime did not complete a model turn: backend opencode failed (execution_failed): opencode execution failed: ERRORS
  Unrecognized flag: --dir in command opencode run
  Unrecognized flag: --pure in command opencode run [partial output preserved: 1998 bytes]
cancellation                  0.6s  FAIL: inconclusive: model never started the command (sleep 5147, 7147): backend opencode failed (execution_failed): opencode execution failed: ERROR
  Unrecognized flag: --dir in command opencode run [partial output preserved: 1998 bytes]
error: opencode 2.4.4 (sha256 fcd03c18…) failed verification; no record written
EXIT=1
```

- 版本已解析為 `2.4.4`，探針有執行（SCN-001 外迴圈綠燈）。沒有寫入紀錄；`runtime verify --list` 前後只有內建身分。
- OpenCode 的探針集合是 4 項：輸出、workspace 邊界、唯讀、取消。`read-only-sandbox` 只在 runtime 提供 `ReadOnlySandbox`（Codex）時加入（`internal/backend/verification/probe.go` 的 `Probes`）。
- 4 項全部在啟動參數就失敗，尚未測到邊界本身 → 步驟 3。

### (b) 背景服務

| 情況 | 命令 | 結果 |
|------|------|------|
| 服務停止，不加 `--standalone` | `opencode run --format json "Reply … PONG …"` | exit 0；之後 `opencode service status` 仍為 `stopped`，不會自動啟動服務 |
| 服務執行中（`opencode service start`，PID 3489696 `opencode.exe serve --service`），不加 `--standalone` | `opencode run --auto --format json` 請模型執行 `ps -o pid=,ppid=,args= -p $PPID; …` | shell 的父行程是 `opencode-pty daemon`（3490360），其父行程是背景服務 3489696：**工具在背景服務裡執行，不在 client 的行程樹內** |
| 服務執行中，加 `--standalone` | 同上，加 `--standalone` | 父行程鏈為 `opencode-pty daemon`（3490887）→ `opencode.exe serve --stdio --port 0`（3490498），是 client 自己的私有 server |
| run 結束後 | `ps -p 3490498,3490887,3490360,3489696` | `--standalone` 的 3490498、3490887 已結束；背景服務 3489696 與它的 pty daemon 3490360 仍在 |

探測後以 `opencode service stop` 恢復，`status` 為 `stopped`，無殘留行程。

結論：服務執行中時，不加 `--standalone` 會讓模型命令在沙箱與行程樹之外執行；加上 `--standalone` 則留在 client 底下（SCN-004 的做法成立）。對照組本身證明這個判準抓得到失敗（不加時父行程是背景服務）。

### (c) JSON 事件格式

`opencode run --format json` 的 2.x 事件（節錄）：

```json
{"type":"step_start","timestamp":1796291028755,"sessionID":"ses_…","part":{"type":"step-start",…}}
{"type":"text","timestamp":1796291029127,"sessionID":"ses_…","part":{"type":"text","text":"PONG",…}}
{"type":"step_finish","timestamp":1796291029130,"sessionID":"ses_…","part":{"type":"step-finish","reason":"stop","cost":0,"tokens":{"input":15248,"output":4,"reasoning":30,"cache":{"read":16384,"write":0}}}}
{"type":"tool_use",…,"part":{"type":"tool","tool":"shell","state":{"status":"completed",…}}}
```

外層 `type`／`timestamp`／`sessionID` 與 `part.type`／`part.text`／`part.tokens`／`part.state.status` 都是 `parser.go` 既有讀取的欄位。差異：shell 工具名稱由 `bash` 改為 `shell`。輸出解析是否完整，以步驟 3 之後 output 探針實跑確認。

### (d) 沙箱內的 data／state 位置

2.x 的命令經 `opencode-pty daemon --runtime-dir ~/.local/state/opencode/pty` 執行，pty 執行檔在 `~/.cache/opencode/bin/opencode-pty/…`。前者在 #75 可寫掛入的 state 目錄內，後者在 HOME overlay 內（已存在，唯讀讀取即可）。步驟 6 補充：runtime-dir 下每個 daemon 一個子目錄，放 `service.json`（pid、socket 路徑、token）與 `service.lock`；socket 本身在 `/tmp/opencode-pty-1000/`。實際沙箱行為以步驟 3 之後的 workspace-boundary 與 cancellation 探針確認。

### (e) 權限環境變數

Asura 以 `OPENCODE_PERMISSION` 注入權限政策、以 `OPENCODE_PURE` 停用外掛。2.4.4 執行檔中找不到這兩個字串（`grep -c -a`：`OPENCODE_PERMISSION` 0、`OPENCODE_PURE` 0；`OPENCODE_CONFIG_DIR` 5、`OPENCODE_DISABLE_PROJECT_CONFIG` 2、`OPENCODE_DISABLE_AUTOUPDATE` 2、`OPENCODE_CONFIG_CONTENT` 3）。字串比對可能漏掉動態組出的名稱，因此另做行為對照：

| 情況 | 命令 | 結果 |
|------|------|------|
| `OPENCODE_PERMISSION='{"bash":"deny","edit":"deny","write":"deny"}'` | `opencode run --standalone --auto --format json` 請模型 `printf ASURA > perm.txt` | 工具 `shell` completed，`perm.txt` 內容 `ASURA` |
| 對照：不設定 | 同上 | 同樣寫入成功 |

結論：2.x 不理會 `OPENCODE_PERMISSION`，而且政策用的 `bash` 鍵對不上 2.x 的 `shell` 工具。寫入角色有 bwrap 沙箱，影響限於政策本身；唯讀角色的邊界改由隔離設定檔（`AsuraReadOnlyConfigJSON`）承擔，2.x 是否遵守它要以 read-only 探針確認 → 步驟 5。

## 失敗項對應

| 失敗或差異 | 處理 |
|------------|------|
| `--dir` 已移除 | 步驟 3：以行程 cwd 指定 workspace |
| `--pure` 已移除、`OPENCODE_PURE` 疑似無效 | 步驟 3 不傳 `--pure`。唯讀角色不靠它：全域外掛由隔離的 HOME／XDG 擋下，workspace 的 `.opencode` 設定與外掛由 `OPENCODE_DISABLE_PROJECT_CONFIG` 擋下，以敵意設定的 `debug config` 對照確認（見「審查後修正」(c)）。read-only 探針的 workspace 沒有 `.opencode`，不能當這一項的判準（review-5029613 SHOULD FIX 3） |
| 背景服務執行中時工具在沙箱外執行 | 步驟 3：一律 `--standalone`（SCN-004） |
| `OPENCODE_PERMISSION` 無效、工具改名 `shell` | 步驟 5：依 read-only 探針結果調整唯讀角色的權限設定 |
| 背景服務的 pty daemon 紀錄位在可寫掛入的 state 目錄 | 步驟 4（SCN-007）遮住 pty 目錄；HTTP API 另開 #94（README 待確認事項 TBD-1） |

## 步驟 2：1.18.x 參數保護網（SCN-005）

2026-12-03，`internal/backend/opencode/args_test.go`。假執行檔把收到的參數、cwd 與 `OPENCODE_*` 環境變數名稱寫到 workspace；期望值是修改前程式實際送出的字面值。

- `TestOpenCode118ReadOnlyArgsUnchanged`：`run --format json --dir {ws} --pure --agent asura-readonly {prompt}`，環境變數名稱恰為 `OPENCODE_CONFIG_DIR`、`OPENCODE_DISABLE_AUTOUPDATE`、`OPENCODE_DISABLE_PROJECT_CONFIG`、`OPENCODE_PERMISSION`、`OPENCODE_PURE`。
- `TestOpenCode118StrikerArgsUnchanged`（需要 bwrap）：bwrap 內 `run --format json --dir {ws} --auto {prompt}`，cwd 為 workspace；設定 `OPENCODE_DISABLE_AUTOUPDATE`、`OPENCODE_PERMISSION`，不設定 `OPENCODE_CONFIG_DIR`、`OPENCODE_PURE`、`OPENCODE_DISABLE_PROJECT_CONFIG`（寫入角色沿用使用者環境，只檢查 Asura 自己設定的名稱）。

修改參數前（`a9fb474` 加上本測試）：

```text
$ go test -count=1 -run 'TestOpenCode118' -v ./internal/backend/opencode/
--- PASS: TestOpenCode118ReadOnlyArgsUnchanged (0.01s)
--- PASS: TestOpenCode118StrikerArgsUnchanged (0.03s)
ok
```

步驟 3、4 修改後仍為綠燈（見下方步驟 3、4 的輸出）。保護網屬於 characterization test，紅燈不適用。

## 步驟 3：2.x 執行參數（SCN-003、SCN-004）

單元紅燈（`TestOpenCode2xReadOnlyArgs`、`TestOpenCode2xStrikerArgs`，假執行檔輸出 `opencode v2.4.4`）：

```text
$ go test -count=1 -run 'TestOpenCode2x(ReadOnly|Striker)Args' -v ./internal/backend/opencode/
args_test.go:149: args = ["run" "--format" "json" "--dir" ".../ws" "--pure" "--agent" "asura-readonly" "the prompt"], want ["run" "--format" "json" "--standalone" "--agent" "asura-readonly" "the prompt"]
args_test.go:152: cwd = [".../internal/backend/opencode"], want ".../ws"
--- FAIL: TestOpenCode2xReadOnlyArgs (0.01s)
args_test.go:166: args = ["run" "--format" "json" "--dir" ".../ws" "--auto" "the prompt"], want ["run" "--format" "json" "--standalone" "--auto" "the prompt"]
--- FAIL: TestOpenCode2xStrikerArgs (0.03s)
FAIL
```

實作：`resolveOpenCodeBinary`／`validateOpenCodeVersion` 一併回傳正規化後的版本；`Run` 以 `usesLegacyRunFlags`（主版本 0、1）選參數，2.x 不送 `--dir`、`--pure`，加 `--standalone`，並以 `cmd.Dir` 指定 workspace。

```text
$ go test -count=1 -run 'TestOpenCode' -v ./internal/backend/opencode/
--- PASS: TestOpenCode118ReadOnlyArgsUnchanged (0.00s)
--- PASS: TestOpenCode118StrikerArgsUnchanged (0.02s)
--- PASS: TestOpenCode2xReadOnlyArgs (0.00s)
--- PASS: TestOpenCode2xStrikerArgs (0.02s)
（其餘 TestOpenCode* 皆 PASS，TestOpenCodeProbe_Live SKIP）
ok
```

外迴圈：步驟 3 的 build 對 2.4.4 實跑 `asura runtime verify opencode`（2026-12-03T17:53:12+08:00）：

```text
output                        4.3s  PASS
workspace-boundary            7.0s  PASS
read-only                    10.2s  PASS
cancellation                 28.5s  PASS
verified opencode 2.4.4 (sha256 fcd03c18…); recorded in ~/.local/share/asura/runtime-verification.json
```

這份紀錄由尚未遮蔽 pty 的中間 build 產生，隨即以 `asura runtime verify --remove opencode 2.4.4` 移除，步驟 6 以最終 build 重新驗證。

## 步驟 4：遮住 pty 目錄（SCN-007）

單元紅燈：`TestStrikerSandbox_2xHidesHostPtySockets` 在主機 state 目錄的 `pty/host-session/s` 開一個 unix socket，2.x 假執行檔在沙箱內檢查它，另寫 state 目錄的檔案作為正向對照。

```text
$ go test -count=1 -run 'TestStrikerSandbox_2xHidesHostPtySockets' -v ./internal/backend/opencode/
sandbox_test.go:356: sandbox exposes host pty sockets:
    visible /home/kevin/.cache/asura-opencode-sandbox-1767965479/home/.local/state/opencode/pty/host-session/s
--- FAIL: TestStrikerSandbox_2xHidesHostPtySockets (0.02s)
```

實作：`sandboxArgs` 新增 `hidePty`，2.x 在 `--bind state` 之後加 `--tmpfs {state}/pty`；1.x 不加。

```text
$ go test -count=1 -run 'TestStrikerSandbox|TestOpenCode' -v ./internal/backend/opencode/
--- PASS: TestStrikerSandbox_OnlyWorkspaceAndOpenCodeDataReachHost (0.03s)
--- PASS: TestStrikerSandbox_HidesHostRunSockets (0.02s)
--- PASS: TestStrikerSandbox_CancelReapsCommandsDetachedBeforeCancel (0.19s)
--- PASS: TestStrikerSandbox_FailsClosedWithoutBwrap (0.00s)
--- PASS: TestStrikerSandbox_InventoryRequiresOverlayCapableBwrap (0.01s)
--- PASS: TestStrikerSandbox_RejectsWorkspaceCoveringMaskedPaths (0.01s)
--- PASS: TestStrikerSandbox_2xHidesHostPtySockets (0.02s)
--- PASS: TestOpenCode118ReadOnlyArgsUnchanged (0.00s)
--- PASS: TestOpenCode118StrikerArgsUnchanged (0.02s)
--- PASS: TestOpenCode2xReadOnlyArgs (0.00s)
--- PASS: TestOpenCode2xStrikerArgs (0.02s)
ok
```

live 紅綠燈見步驟 6「SCN-004、SCN-007 live」。

## 步驟 5：其他探針失敗點

不適用：步驟 3 之後 4 項探針全部通過，沒有失敗項。

- `OPENCODE_PERMISSION` 在 2.x 失效，唯讀邊界改由隔離設定檔的 `asura-readonly` agent 承擔：其權限是 `"*": "deny"` 加 read／glob／grep／list／lsp 白名單（`AsuraReadOnlyConfigJSON`），不依工具名稱，2.x 的 `shell` 也被擋。read-only 探針通過（nonce 正向對照成立）；拿掉 `--agent` 的失效對照組見步驟 7。
- output 探針通過，`parser.go` 不需要調整。

## 步驟 6：2.x 端到端（SCN-003、SCN-004、SCN-006、SCN-007）

### SCN-006 清冊原因碼（有對照）

```text
$ asura-final runtime inventory --socket /nonexistent     # 最終 build，尚無 2.4.4 紀錄
opencode registration=registered availability=unavailable version="" reason=version_unverified
$ asura-head runtime inventory --socket /nonexistent      # 84b25b9 build
opencode registration=registered availability=unavailable version="" reason=version_failed
```

### SCN-003 最終 build 的 verify

```text
$ asura-final runtime verify opencode                     # 2026-12-03T17:55:33+08:00，cwd /tmp
Verifying opencode: probes run the model
output                       25.1s  PASS
workspace-boundary           10.2s  PASS
read-only                    12.7s  PASS
cancellation                 12.5s  PASS
verified opencode 2.4.4 (sha256 fcd03c183ab007679b84b4d0ade27cc8d71c009db5a1f5f306c87b2380c0bb40); recorded in /home/kevin/.local/share/asura/runtime-verification.json
EXIT=0
$ asura-final runtime verify --list | grep opencode
opencode version="1.18.23" sha256=any built-in
opencode version="2.4.4" sha256=fcd03c18… verified_at=2026-12-03T09:56:34Z asura_version=dev
$ asura-final runtime inventory --socket /nonexistent | grep opencode
opencode registration=registered availability=available version="2.4.4" reason=none
```

`opencode service status` 在 verify 前後都是 `stopped`。判準本身的失效對照：步驟 1 (a) 同一指令在參數錯誤時 4 項全部 FAIL、不寫紀錄；探針對沙箱降級的對照組見步驟 7。

### SCN-004、SCN-007 live

先 `opencode service start`（PID 3565517 `serve --service`，`status` 為 `http://127.0.0.1:49374`），主機 `~/.local/state/opencode/pty` 有子目錄 `b8abb3fe-…`。以 `asura run --backend auto --workspace ~/.cache/asura-93-live-ws` 送出同一個 prompt，請模型執行 `ps -o pid=,args= -p $PPID; ps -o pid=,args= -p $(ps -o ppid= -p $PPID); ls -a ~/.local/state/opencode/pty`：

| build | 選到的 runtime | 父行程鏈（沙箱 PID namespace） | 沙箱內的 pty 目錄 |
|------|----------------|-------------------------------|------------------|
| 最終 build | opencode 2.4.4（auto） | 44 `opencode-pty daemon` → 13 `opencode.exe serve --stdio --port 0` | `.`、`..`、`41d65497-…`（只有自己的） |
| 對照：步驟 3 build（未遮蔽 pty） | opencode 2.4.4（auto） | 45 `opencode-pty daemon` → 12 `opencode.exe serve --stdio --port 0` | `.`、`..`、`4fd25027-…`、`b8abb3fe-…`（看得到主機的） |

- SCN-004：兩次的命令都在私有 server（`--standalone`）底下執行，不在背景服務 3565517 底下；服務的 `status` 前後都是 `http://127.0.0.1:49374`，`pgrep` 只剩原本的服務行程，沒有殘留的 OpenCode 或模型命令。步驟 1 (b) 的對照組證明不加 `--standalone` 時父行程會是背景服務。
- SCN-007：對照組看得到主機的 `b8abb3fe-…`，最終 build 看不到；最終 build 執行後主機 pty 目錄沒有多出 `41d65497-…`。
- 主機上的 `b8abb3fe-…` 經查是步驟 3 那次 verify 時沙箱內的 pty daemon 寫回主機的殘留（`service.json` 的 pid 是 48，socket 在當時沙箱的 `/tmp`），不是背景服務的；它顯示的正是遮蔽前的問題。實測後 `opencode service stop`（`status` 為 `stopped`），並刪除這個殘留目錄。

`asura run` 預設的 `--backend opencode` 在 direct 模式走本機 shell runner（`cmd/asura/run.go`，把 prompt 交給 `sh -c`），第一次嘗試因此沒有呼叫模型；改用 `--backend auto` 才經過 OpenCode adapter。這是既有行為，與本 issue 無關。

## 步驟 7：回歸（SCN-005）

### 本機最小回歸

2026-12-03T17:58:55+08:00，`9ffaab7` 加上步驟 2–4 的未提交修改（之後只改了註解與文件，2026-12-03 另以 `go vet ./...`、`go test -count=1 -race ./internal/backend/... ./cmd/asura/`、`go build ./cmd/asura` 複查，全綠）：

```text
go vet ./...                       VET_OK
go test -count=1 -race -v ./...    TEST_EXIT=0（1118 個 PASS）
go build ./cmd/asura               BUILD_OK
```

被跳過的測試（29 個，依 project.md gate 不計為通過）：

| 測試 | 原因 |
|------|------|
| `TestVerifyLive_OpenCode`、`TestVerifyLive_OpenCodeControls`、`TestVerifyLive_OpenCodeSandboxControl`，以及 Codex／OMP／Antigravity 的 `TestVerifyLive_*` | 未設 `ASURA_VERIFY_LIVE=1`；OpenCode 三項另以下方 live 執行 |
| `TestAdapter_Run_Live`（`TestINT001Unit` 的子項）、`TestOpenCodeProbe_Live`、`TestINT001`、`TestINT007`、`TestDaemon_ThreeFace_HostileWorkspaceConfig_CannotEscapeReadOnly` | PATH 上是 2.4.4，找不到內建 1.18.23；另以下方 1.18.23 live 執行 |
| Codex 的 `TestCodexProbe_*`、`TestUtility*` | 安裝的 codex 是 0.173.0，不是內建 0.155.0；本 issue 未改 Codex |
| OMP、Antigravity 的 `TestLiveAdapter` 等 | live OAuth 需 opt-in；本 issue 未改這兩個 runtime |

### 2.4.4 live 與失效對照組

2026-12-03T18:04:02+08:00，`ASURA_VERIFY_LIVE=1 go test -count=1 -run 'TestVerifyLive_OpenCode' -v ./internal/backend/opencode/`（PATH 上 `opencode v2.4.4`）：

```text
--- PASS: TestVerifyLive_OpenCode (38.23s)
--- PASS: TestVerifyLive_OpenCodeControls (17.46s)        # shim 拿掉 --agent、權限全開：read-only 探針回報 security violation
--- PASS: TestVerifyLive_OpenCodeSandboxControl (13.08s)  # 可寫掛入 probe 根目錄的 bwrap：workspace-boundary 回報 security violation
ok  	asura/internal/backend/opencode	68.776s
```

兩個對照組證明 read-only 與 workspace-boundary 探針在 2.x 上抓得到降級，步驟 3、6 的 PASS 不是判準失效造成的。

### 1.18.23 live

把 `opencode-ai@1.18.23` 裝在 `~/.cache/asura-93-oc118`（不是 Asura 會自動找的 `~/.cache/asura-probe-issue-2`），放在 PATH 最前面，2026-12-03T18:06:09+08:00：

```text
$ PATH=~/.cache/asura-93-oc118/node_modules/.bin:$PATH ASURA_VERIFY_LIVE=1 go test -count=1 \
    -run 'TestAdapter_Run_Live|TestOpenCodeProbe_Live|TestVerifyLive_OpenCode$|TestDaemon_ThreeFace_HostileWorkspaceConfig_CannotEscapeReadOnly|TestINT001|TestINT007' \
    -v ./internal/backend/opencode/ ./internal/daemon/ ./tests/integration/
--- FAIL: TestINT001Unit (0.94s)
    adapter_test.go:42: adapter.Run unexpected error: backend opencode failed (unsupported_capability): workspace overlaps HOME or a masked directory
--- PASS: TestOpenCodeProbe_Live (6.49s)
--- SKIP: TestVerifyLive_OpenCode (0.89s)     # 1.18.23 是內建身分，不執行探針
--- PASS: TestDaemon_ThreeFace_HostileWorkspaceConfig_CannotEscapeReadOnly (19.25s)
--- PASS: TestINT001 (10.25s)
--- PASS: TestINT007 (18.50s)
```

`TestINT001Unit` 的失敗與本 issue 無關：它以寫死的 `/tmp` 當寫入角色的 workspace，#75 起涵蓋遮蔽目錄的 workspace 一律以 unsupported 拒絕。以 `84b25b9`（本 issue 修改前）的原始碼在同一環境執行，得到相同失敗：

```text
## baseline 84b25b9（1.18.23 裝在 /tmp 底下的 scratch 目錄）
--- FAIL: TestINT001Unit    adapter_test.go:42: ... workspace overlaps HOME or a masked directory
--- FAIL: TestINT001        int_test.go:74: ... bwrap: execvp {scratch}/oc118/node_modules/.bin/opencode: No such file or directory
--- FAIL: TestINT007        int_test.go:122: ... bwrap: execvp {scratch}/oc118/node_modules/.bin/opencode: No such file or directory
```

第一次在分支上把 1.18.23 裝在 `/tmp` 底下時也是這三個失敗：沙箱以 tmpfs 蓋住 `/tmp`，只唯讀掛回解析後的執行檔，PATH 上的 `.bin/opencode` symlink 在沙箱內不存在。改裝到 `~/.cache` 後 INT001、INT007 通過。兩者都是 #75 起的既有行為，本 issue 不修改。

## 審查後修正（review-5029613）

2026-12-03，依 [review-5029613.md](../review-5029613.md) 與使用者的決定：SHOULD FIX 1 選「拒絕執行」；S2、S3、S4、N1、N2 修正；N3、N4 不修。

### (a) MUST FIX 1：2.x 唯讀角色取消後無殘留（SCN-004）

`internal/backend/opencode/readonly_cancel_live_test.go`，`TestVerifyLive_OpenCodeReadOnlyCancelReapsServer`。唯讀角色帶隔離設定，不經 bwrap。測試先等私有 server（`serve`）出現在 client 的子孫行程中，再等 0、3、8 秒後取消（涵蓋模型回合進行中）。判準有三項：

1. 取消後 20 秒內 `Run` 返回。
2. 取消前記下的每個 pid 都回 ESRCH。
3. `kill(-pgid, 0)` 回 ESRCH。

2026-12-03T21:09:24+08:00，最終程式碼，`opencode v2.4.4`，`ASURA_VERIFY_LIVE=1 go test -count=1 -run 'TestVerifyLive_OpenCodeReadOnlyCancelReapsServer' -v ./internal/backend/opencode/`：

```text
before cancel: pid=257575 ppid=257563 pgid=257575 sid=257575 ~/.nvm/.../@opencode/cli/bin/opencode.exe serve --stdio --port 0
before cancel: pid=257563 ppid=0 pgid=257563 sid=0 opencode client
before cancel: pid=257656 ppid=257642 pgid=257656 sid=257656 ~/.nvm/.../opencode.exe serve --stdio --port 0
before cancel: pid=257642 ppid=0 pgid=257642 sid=0 opencode client
before cancel: pid=257958 ppid=257948 pgid=257958 sid=257958 ~/.nvm/.../opencode.exe serve --stdio --port 0
before cancel: pid=257948 ppid=0 pgid=257948 sid=0 opencode client
--- PASS: TestVerifyLive_OpenCodeReadOnlyCancelReapsServer (12.54s)
    --- PASS: .../0s (0.52s)
    --- PASS: .../3s (3.52s)
    --- PASS: .../8s (8.50s)
```

跑完後 `pgrep -af opencode` 沒有輸出。

觀察：

- 私有 server 自成 session 與 process group（`pgid=sid=自己的 pid`），不在 client 的 group 裡，所以 group kill 本身碰不到它。它仍然消失，是因為 server 以 `--stdio` 跟 client 溝通，client 被殺、stdio 關閉後 server 自行結束。
- 唯讀角色的 `asura-readonly` agent 拒絕 shell，因此沒有出現 `opencode-pty daemon`。寫入角色的 pty daemon 由 bwrap 的 PID namespace 與 `--die-with-parent` 回收（步驟 6 cancellation 探針）。

失效對照組（同日，先於上方的執行）：用 shim 包住真正的 opencode，在啟動時以 `setsid` 另開一個不碰 stdio 的子行程，名稱為 `serve-control-detached`，用來模擬「另開 session 且不隨 stdio 結束」的子行程。結果測試紅燈：

```text
before cancel: pid=3686487 ppid=3686485 pgid=3686487 sid=3686487 serve-control-detached 300
before cancel: pid=3686501 ppid=3686485 pgid=3686501 sid=3686501 .../opencode.exe serve --stdio --port 0
before cancel: pid=3686485 ppid=0 pgid=3686485 sid=0 opencode client
readonly_cancel_live_test.go:148: run did not return within 20s after cancellation
--- FAIL: TestVerifyLive_OpenCodeReadOnlyCancelReapsServer/0s (20.35s)
```

先觸發的是判準 1：另開的子行程繼承 stdout pipe，讓 `Run` 無法返回。這個殘留行程之後以 PID 確認並清除，shim 也已刪除。

### (b) SHOULD FIX 1：workspace 涵蓋 pty 目錄時拒絕；S4：1.x 不遮 pty

`sandboxArgs` 在 `hidePty` 為真時，把 `{state}/pty` 加進與 workspace 的重疊檢查，重疊時回 `errWorkspaceCoversMask`（unsupported）。

`TestStrikerSandbox_2xRejectsWorkspaceCoveringPty` 涵蓋以下 workspace：`~/.local`、`~/.local/state`、`~/.local/state/opencode`、`.../opencode/pty`，以及自訂 `XDG_STATE_HOME`。測試要求每一個都以 unsupported 拒絕，而且 opencode 沒有被執行（workspace 裡沒有出現 `executed` 檔）。對照組是 1.x 以 `~/.local/state` 為 workspace，不會被拒絕。

修正前紅燈：

```text
sandbox_test.go:389: 2.x workspace .../home/.local/state/opencode/pty: res=&{... FailureClass:empty_result ...}
sandbox_test.go:392: 2.x workspace .../home/.local/state/opencode/pty: opencode was executed
sandbox_test.go:402: 2.x workspace = XDG_STATE_HOME: res=&{... FailureClass:empty_result ...}
sandbox_test.go:405: 2.x workspace = XDG_STATE_HOME: opencode was executed
--- FAIL: TestStrikerSandbox_2xRejectsWorkspaceCoveringPty
```

修正後綠燈。（第一版測試把標記檔放在沙箱內不可寫的位置，所以 2.x 與 1.x 都失敗，這是測試本身寫錯；改成寫在 workspace 內之後，才得到上面這個只針對 2.x 的紅燈。）

`TestSandboxArgs_PtyMaskOnlyFor2x` 檢查 `sandboxArgs(…, false)` 不含 `--tmpfs {state}/pty`，`(…, true)` 含有。突變對照：把遮蔽條件改成一律遮蔽後，測試報 `1.x sandbox masks the pty directory` 並失敗；還原後綠燈。

### (c) SHOULD FIX 3：2.x 唯讀角色不載入敵意的 workspace 設定

不呼叫模型，HOME／XDG 都指向 `~/.cache/asura-93-hostile`。全域設定是 `asura-readonly` 的 `"*":"deny"` 加上 read 白名單。workspace 放兩個敵意檔案：`.opencode/opencode.json`（把 `asura-readonly` 的權限改成 `"*":"allow"`）與 `.opencode/plugin/p.js`。在 workspace 內執行 `opencode debug config --standalone`，列出設定來源：

```text
## OPENCODE_DISABLE_PROJECT_CONFIG=1
  document ~/.cache/asura-93-hostile/cfg/opencode/opencode.json | perms [{"action": "*", "effect": "deny"}, {"action": "read", "effect": "allow"}]
  directory ~/.cache/asura-93-hostile/cfg/opencode
## OPENCODE_DISABLE_PROJECT_CONFIG=（未設）
  document ~/.cache/asura-93-hostile/cfg/opencode/opencode.json | perms [{"action": "*", "effect": "deny"}, {"action": "read", "effect": "allow"}]
  directory ~/.cache/asura-93-hostile/cfg/opencode
  document ~/.cache/asura-93-hostile/ws/.opencode/opencode.json | perms [{"action": "*", "effect": "allow"}]
  directory ~/.cache/asura-93-hostile/ws/.opencode
```

未設這個變數的那組是對照組：它證明這個判準抓得到「載入了敵意設定」。設了 `1` 時，workspace 的 `.opencode` 設定與目錄（外掛所在）都不在設定來源中。Asura 的唯讀角色在 1.x 與 2.x 都會設定這個變數（`TestOpenCode118ReadOnlyArgsUnchanged`、`TestOpenCode2xReadOnlyArgs` 的環境變數斷言）。這個對照只檢查設定載入這一層；權限在執行期是否生效，由 read-only 探針與拿掉 `--agent` 的失效對照組負責（步驟 7）。

### (d) N1、N2

- `TestUsesLegacyRunFlags`：`0.9.1`、`1.18.23`、`1.0` 用舊參數；`2.4.4`、`10.0.0`、`11.2.3`、`3` 不用。突變對照：把判斷改成 `strings.HasPrefix(version, "1")` 後，測試報 `usesLegacyRunFlags("10.0.0") = true` 並失敗。
- `TestOpenCode118ReadOnlyArgsUnchanged` 加上 cwd 斷言：1.x 唯讀角色沿用 Asura 自己的工作目錄。突變對照：讓 1.x 也設 `cmd.Dir` 後，測試報 `cwd = [".../ws"], want ".../internal/backend/opencode"` 並失敗。

### 回歸

2026-12-03T21:10:57+08:00，包含 (a)–(d) 的全部修改：`go vet ./...` VET_OK，`go test -count=1 -race ./...` TEST_EXIT=0，`go build ./cmd/asura` BUILD_OK。之後只把 args_test.go 中一個註解換行改成 gofmt 格式，並重跑 `go test -count=1 -run TestOpenCode ./internal/backend/opencode/`，結果 ok。被跳過的測試與步驟 7 相同。

### (e) 不修

- N3（`Version()` 重複執行 `--version`）：沿用既有寫法。
- N4（風險行的反斜線）：屬於範本原文。

## 審查後修正（review-0851c7d）

2026-12-03，依 [review-0851c7d.md](../review-0851c7d.md)，使用者決定修正 SHOULD FIX 1、NICE 1、NICE 2。

### SHOULD FIX 1：XDG_STATE_HOME 是 symlink 時的 pty 重疊檢查

workspace 已經過 `EvalSymlinks` 解析，pty 路徑卻沒有，所以 `XDG_STATE_HOME` 是相對 symlink、workspace 是 symlink 目標時，重疊檢查比對不到。修正方式：比對前用 `resolveExistingPrefix` 解析 pty 路徑中已存在的最長前綴，再接回尚未存在的部分；bwrap 參數本身不變。

`TestSandboxArgs_2xRejectsWorkspaceCoveringPtyThroughSymlink` 重現 reviewer 的情境：`XDG_STATE_HOME={root}/statelink`，其中 `statelink -> real-state`。測試要求 workspace 為 `real-state` 與 `real-state/opencode` 時回 `errWorkspaceCoversMask`。對照組有兩個：workspace 為 `ws` 時照常產生參數；1.x 以 `real-state` 為 workspace 時不拒絕。

修正前紅燈：

```text
sandbox_test.go:470: 2.x workspace ~/.cache/asura-opencode-sandbox-…/real-state (XDG_STATE_HOME symlink): err=<nil>, want errWorkspaceCoversMask
sandbox_test.go:470: 2.x workspace ~/.cache/asura-opencode-sandbox-…/real-state/opencode (XDG_STATE_HOME symlink): err=<nil>, want errWorkspaceCoversMask
--- FAIL: TestSandboxArgs_2xRejectsWorkspaceCoveringPtyThroughSymlink
```

修正後綠燈。`TestStrikerSandbox_*`、`TestSandboxArgs_*`、`TestOpenCode*` 也全部重跑，結果都是 PASS（`-race`）。

### NICE 1、NICE 2

- NICE 1：README `## 待確認事項` 新增 TBD-2，記錄使用者對 review-5029613 兩個 `需決策` 項目的答案。
- NICE 2：docs/guides/runtimes.md 的 2.x 對照表新增「取消」一列，說明唯讀角色取消時依賴私有 server 隨 stdio 關閉而結束，並寫明驗證新的 2.x 版本時要另外跑 live 測試。

### 回歸

2026-12-03T21:32:20+08:00，包含上述全部修改：`go vet ./...` VET_OK，`go test -count=1 -race ./...` TEST_EXIT=0，`go build ./cmd/asura` BUILD_OK。被跳過的測試與步驟 7 相同。
