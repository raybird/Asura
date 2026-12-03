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

2.x 的命令經 `opencode-pty daemon --runtime-dir ~/.local/state/opencode/pty` 執行，pty 執行檔在 `~/.cache/opencode/bin/opencode-pty/…`。前者在 #75 可寫掛入的 state 目錄內，後者在 HOME overlay 內（已存在，唯讀讀取即可）。實際沙箱行為以步驟 3 之後的 workspace-boundary 與 cancellation 探針確認。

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
| `--pure` 已移除、`OPENCODE_PURE` 疑似無效 | 步驟 3 不傳 `--pure`；外掛載入對唯讀角色的影響由 read-only 探針判定，失敗時步驟 5 處理 |
| 背景服務執行中時工具在沙箱外執行 | 步驟 3：一律 `--standalone`（SCN-004） |
| `OPENCODE_PERMISSION` 無效、工具改名 `shell` | 步驟 5：依 read-only 探針結果調整唯讀角色的權限設定 |
| 背景服務的 pty daemon socket 位在可寫掛入的 state 目錄 | 步驟 4（SCN-007）遮住 pty socket；HTTP API 另開 #94（README 待確認事項 TBD-1） |
