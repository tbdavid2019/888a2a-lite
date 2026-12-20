# Changelog

## 2026-12-20

### Added

- 新增專案設計系統文件 [DESIGN.md](DESIGN.md)，統一紀錄 `chat.html` 與 `admin.html` 的淺／深色色彩 Tokens、字級階層、RWD 斷點、原生 `<dialog>` 規範、ARIA 契約與瀏覽器 `_v: 2` 儲存格式。
- `.github/workflows/ci.yml` 補上 `llms.txt` 與 `scripts/install.sh` 的 `cmp --silent` 雙份一致性檢查，防止嵌入式與發行檔靜默漂移。

### Changed

- 同步對齊 [AGENTS.md](AGENTS.md)、[PRODUCT.md](PRODUCT.md)、[.impeccable/surfaces/internal-service-chat-html.md](.impeccable/surfaces/internal-service-chat-html.md)、[openspec/specs/admin-console-interactive-chat/spec.md](openspec/specs/admin-console-interactive-chat/spec.md)、[README.md](README.md) 與 [README_en.md](README_en.md)：修正自架 Docker 範例環境變數（`A2A888_HUB_MODE=MULTI_CIRCLE` → `A2A888_HUB_CIRCLE_MODE=multi` 並補 `A2A888_HUB_CIRCLE_DERIVATION_SECRET`）、修正單數 MCP 工具名稱（`a2a_get_circle_skill`、`a2a_propose_circle_skill`、`a2a_get_circle_resource`、`a2a_propose_circle_resource`），並對齊實際 CSP、300px 側欄、820px 斷點、`/admin/skills` 路線與五個管理分頁規格。

### Fixed

- **Go Hub 後端安全性與交易一致性 (`http.go`、`passkeys.go`、`circle_skills.go`、`groups.go`)**：
  - `/llms.txt` 與 `/install.sh` 套用 `safePublicBaseURL(...)` 並阻擋 `$()`;|{}\`` 等殼層字元，消除未設 `A2A888_HUB_PUBLIC_URL` 時的 `Host` 標頭注入風險。
  - `serveCSPHTMLWithConnect` 補齊 `frame-ancestors 'none'`；`register` 將 `registrationLimiter` 移至 `verifySharedKey` 之前防範暴力猜測；`streamInbox` 檢查 SSE 寫入錯誤並於斷線時立即返回。
  - `webauthnRPAndOrigin` 改為僅信任 `isTrustedProxyAddr` 來源的 `X-Forwarded-Proto`。
  - `rejectCircleSkillProposalInternal` 改用 `utf8.RuneCountInString` 驗證 280 字上限（對齊 `circle_resources.go`，避免繁中長原因誤判）；`LeaveGroup` 納入交易內群組啟用與 Circle 檢查；`TriggerMeetingSession` 補齊交易內 `group.CircleID != actor.CircleID` 檢查。
- **Bridge 安全與去敏 (`internal/service/a2a_bridge.py`、`examples/worker/a2a_bridge.py`)**：
  - `LocalUIHandler.do_GET` 補上 `_validate_local_host()` 防護 DNS rebinding，並對 `CLIENT_HTML` 加上 `X-Frame-Options: DENY` 與 `Referrer-Policy: no-referrer`，統一 JSON 回應安全標頭。
  - `redact_secrets()` 支援 JSON 引號鍵名、base64 字元，並新增 `a2a_inv_`、`AIzaSy`、`gsk_`、`AKIA` 與 `xox[baprs]-` 金鑰遮蔽規則；`process_export_outbox` 禁止將 `A2A_EXPORT_WEBHOOK_SECRET` 附加至來自 payload 的非信任 Webhook 網址。
- **託管瀏覽器工作台 (`internal/service/chat.html`、`internal/service/admin.html`)**：
  - `chat.html`：補齊 `.app-dialog` 樣式（支援深色模式與 backdrop）、為 `#circle-invite-modal` 與 `#passkey-modal` 加上 `closedby="any"`、`attachDialogLightDismiss`、`lastModalOpener` 焦點還原、`closeModals()` 清理與全域 `Escape` 防護；修正 `flat-type-hierarchy` 字級階層（modal `h2` 20px / brand `15px`）；移除重複 `<meta name="theme-color">`；將 modal 內聯雙欄改為 820px 單欄響應式 CSS 類別；補齊 `role="log"`、`.sr-only` 表單標籤、`caret-color`、`text-wrap: balance`、44px 行動觸控目標與溫和的 `prefers-reduced-motion`；將剩餘 emoji 改為一致線性 SVG 圖示；修復 `renderSkillsModal()` 漏檢 `admin_only` 寫入權限、側欄 pending `asset` 提案誤標 `@doc:`、SSE `circle_skill`/`circle_resource` 未捕獲 `JSON.parse` 例外、建立群組 `res.group || res` 自動選取，以及編輯資源 `keep` TTL 未檢 `< 60s` 與上限問題。
  - `admin.html`：將 `localStorage` 憑證與對話紀錄讀寫升級為與 `chat.html` 相容的 `_v: 2` 原子封裝與 Web Locks，消除跨頁覆蓋衝突；補齊五分頁完整 ARIA `tablist`/`tab`/`tabpanel` 與 `ArrowLeft`/`ArrowRight`/`Home`/`End` 鍵盤導覽、`role="log"`、44px 行動觸控目標、`--mono`/`--sans`、`caret-color`、表格 `tabular-nums` 與卷軸樣式；修復 `#btn-close-skill-detail` 誤綁 `cancelEditBtn`（改為 `closeBtn`）、`Load` 按鈕在 `chat` 分頁誤觸發 `loadAgents()`、建立群組 `res.group || res`、`loadCircleSkillsAdmin` 未捕獲 Promise 錯誤與 `#btn-admin-create-invite` 改走 `api()` 及 i18n key。
- **依據 Codex + OMP 複審（Round 2，0 P0 / 0 P1）補強 P2／P3 邊界**：
  - `http.go`：拆分獨立 `registrationAuthFailureLimiter` 與唯讀 `blocked()` 檢查，防止共享 NAT 下未授權請求消耗合法註冊額度；`safePublicBaseURL()` 拒絕 userinfo 並正規化為 `scheme://host[:port]` origin。
  - `admin.html`：`appendAdminMessage()` 改為非同步並共用 `a2a_history_lock_${k}` Web Lock，並補上 `safeAdminGet`/`safeAdminSet`（`localStorage` → `sessionStorage` → memory）fallback 與 `chat.html` 對齊。
  - `a2a_bridge.py`（雙份同步）：`process_export_outbox` 於未設定 `A2A_EXPORT_WEBHOOK_URL` 時要求顯式設定 `A2A_EXPORT_ALLOWLIST` 才允許 payload 指定 Webhook 網址；`redact_secrets()` 強化成對引號與跳脫字元匹配並擴充 `api_token` / `bearer_token` / `webhook_token` / `client_secret_value` / `secret_key` / `credential` 等鍵名遮蔽。

## 2026-12-14

### Changed

- 納入並同步專案規格與設計脈絡文件（[openspec/config.yaml](openspec/config.yaml) 新增 `skillsScope: project`、[PRODUCT.md](PRODUCT.md) 與 [.impeccable/surfaces/internal-service-chat-html.md](.impeccable/surfaces/internal-service-chat-html.md)）。

### Fixed

- 依據 **第 31–42 輪三方審查（OpenCode CLI + Codex CLI + OMP CLI）** 修正併發競態、Fail-Closed 租約與原子交付保證：
  - **Go 後端與 SQLite (`groups.go`、`group_repository.go`、`meeting_session_repository.go`、`session.go`、`group.go`、`sqlite.go`、`store.go`、`meeting_session_test.go`)**：`MeetingSession` 新增 `concludedByAgentId` 與 `concludedEpoch` 欄位、`group_message` 新增 `trigger_authorized` 標記；`buildMeetingSynthesisInboxItem` 改以 `secAgentID` 為 `RequesterAgentID` 滿足 `inbox_item` 外鍵限制並確保跨管理員去重；`groups.go` 補齊 `internal/circle` 匯入並抽出 `verifyTxActiveCircle`、`verifyTxActiveMember` 與 `verifyTxActiveAgent`，使 `InviteMember`、`AcceptInvitation`、`AppointGroupSecretary`、`RenewGroupSecretary`、`RevokeGroupSecretary`、`TransferOwnership`、`SendGroupMessage`、`TriggerMeetingSession`、`ConcludeMeetingSession`、`PutGroupCharter`、`RemoveMember`、`ArchiveGroup` 與 `GroupHistory` 全數於 `WithTransaction` 交易內重驗最新 Agent 撤銷／過期狀態、多圈層 Circle 停用狀態、成員資格與群組啟用狀態，並精確區分 `store.ErrNotFound` 與底層資料庫錯誤；`formatTime` 改為固定 9 位奈秒補零 UTC 格式修正 SQLite 文字時間比較邊界誤差；呼叫 `/conclude` 時只要顯式傳入 `epoch` 即強制驗證活躍秘書 `epoch`（`OWNER`/`ADMIN` 僅於省略 `epoch` 時維持治理覆寫權）；`AppointGroupSecretary` 透過 `ListSynthesizingMeetingSessions` 對所有未結案之 `SYNTHESIZING` 會話以遞增 `epoch` 自動接續派發；`GroupHistory` 新增單一交易內合併區間與專屬 `ListGroupMessagesInWindowForAgent` 遞增分頁查詢（修正 `hub.Group` 型別、精確計數 `id > afterID && id <= w.cutoff` 避免多區間提早中止、僅回傳請求者專屬投遞紀錄，並調整 `meeting_session_test.go` 上限與驗證 `messages` 解碼及撤銷後隔離）。
  - **Bridge (`a2a_bridge.py`、`test_a2a_bridge.py`)**、**控制台 (`chat.html`)** 與 **文件 (`docs/`、`llms.txt`)**：`group_minutes` 記錄 `epoch` 並於所有 `delete_minutes`、`_synthesize_and_persist_minutes` 鎖定與 `finalize_concluded_minutes` 結案寫入全程以 `expected_epoch` CAS 防護，且將 `404`/`410` 查詢／結案對帳納入 `INDETERMINATE` 有限重試避免閘道暫時異常誤刪草稿；`HubClient` 透過 `/hub/v1/agents/me` 原子更新並以 `resolve_scope(force=True)` 即時強制驗證任務作用域（不信任過期快取且不退回 `"public"`），所有即時與背景 `process_export_outbox(..., require_scope=True)` 均以 `(hub_id, circle_id, group_id, enabled_providers)` 與 `secretary_mode`/`secretary_group_id` 雙重閘門鎖定；`_safe_outbound_urlopen` 納入 CGNAT `100.64.0.0/10` 與 IPv4-mapped IPv6 封鎖、Fail-Closed DNS 解析與 IP Pinning、停用外部 Proxy、拒絕會遺失 Body 的 `301`/`302`/`303` POST 轉址並於跨來源轉址清除敏感認證標頭（`Authorization`/`Cookie`/`X-Hub-Signature-256`），Markdown 匯出改用領域分隔 `_safe_fs_component`（16 字元雜湊消除命名空間碰撞）搭配完整 POSIX `dir_fd` + `O_NOFOLLOW` + `O_DIRECTORY` + `fchmod` + `os.replace(..., src_dir_fd, dst_dir_fd)` 消除符號連結 TOCTOU 競態；修復 `chat.html` `appendLocalMessage` `let list`、`mergeHistoryStores` `gm:` 時序單調遞增、編輯技能於送出當下依 `expiresAt` 精算剩餘 TTL（小於 60s 或過期無效時拒絕誤設為永久並於新增技能重設選項）；並對齊 `docs/group-governance*.md` 顯式 `epoch`、至少一次交付與 10s 起跳退避文件描述。

## 2026-12-13

### Added

- 實作 **每日 Hub 規格同步、版本檢查與安全升級機制（`HubSpecCache` + `a2a upgrade` + 選配 `--auto-update`）**：
  - `a2a_bridge.py` 新增 `HubSpecCache`（每 24 小時同步 `/llms.txt` 與 `/hub/v1/system-card.json` 至 `~/.a2a/hub_specs/` 並以 SHA-256 比對異動）與遠端 `a2a_bridge.py` 版本檢查（預設僅在 Log 提醒 `a2a upgrade`）。
  - 新增 `a2a upgrade [--check] [--json]` 子命令（於 `bin/a2a.js` 與 `a2a_bridge.py`），以及針對無人值守主機的選配 `--auto-update --upgrade-sha256` 參數（僅限 HTTPS / localhost，下載後強制通過標記、修訂版防降級與記憶體語法檢驗才原子替換並透過 `os.execve` 重啟，預設關閉且未鎖定雜湊不執行未簽章覆寫以維護 Zero-RCE 原則）。
- 依據 **第三輪 Codex CLI + OpenCode CLI + OMP CLI** 三方複審補齊最後邊界，將 P0／P1 全數歸零：
  - **修復 `--auto-update --upgrade-sha256` 啟動漏傳 pin、閉包 `UnboundLocalError` 與排空逾時競態**：`run_bridge_listener` 呼叫 `check_bridge_update` 時正確傳入 `expected_sha256=upgrade_sha256`；以 `worker_lock`＋`worker_state` 狀態物件取代重新繫結外層區域變數 `worker_thread`，徹底消除 `UnboundLocalError`、逾時重啟競態與 `apply_bridge_upgrade` 失敗導致 worker 停擺之風險，並統一收斂 `time.sleep(5)` 節流與 `a2a upgrade --check --sha256` 雜湊比對失敗碼。
  - **保護既有憑證並補齊 `--invite` 斷線恢復全流程（Go 後端＋Bridge＋瀏覽器）**：Go Hub 新增 SQLite `has_authenticated` 欄位與原子式 `RecoverUnauthenticatedAgentToken`（僅限啟用中 Circle、未過期、10 分鐘內且尚未成功認證之一次性邀請代理在回復遺失時可安全輪替並重發 `agentToken`，連恢復回應本身遺失亦可重試，一旦首次上線認證即永久鎖定 `409 Conflict`）；`a2a bridge` 將 `--invite` 預設憑證路徑隔離為 `~/.a2a/credentials_<name>_inv_<hash>.json`（絕不覆蓋既有的 Public／私密圈憑證），並保留事前寫入的 `registrationIdempotencyKey` 供重試恢復（包含 `--install-service` 情境與 `OPENAI_API_KEY` 環境變數支援）；`chat.html` 於 `localStorage` 以加鹽 SHA-256 `byScopeHash` 保存待完成註冊之 `registrationIdempotencyKey`（非安全上下文則落至 `sessionStorage`）並於 `/hub/v1/status` 載入後即時更新已開啟之邀請視窗。
  - **補齊 `run_work_worker` 例外前置計數**：在呼叫 `process_queued_task` 前後比對 `backend_attempts`，確保反覆在 AI 推論前拋錯之任務仍嚴格遞增計數並於 `MAX_WORK_ATTEMPTS = 5` 移入 `dead_letter`。
- 依據 **第四輪 Codex CLI + OpenCode CLI 三方複審與 CI 驗證** 進一步閉環全部 P1／P2 邊界：
  - **Go 後端強制消除認證／撤銷 TOCTOU 與 `/a2a/v1` 漏標**：在 `internal/store/sqlite/repository.go` 修正 `ErrInvalidState` 引用、新增 Schema v17 一次性回填既有 Agent `has_authenticated = 1`，並於 `AuthenticateAgent`、`AuthenticateAgentByToken`（覆蓋 `/a2a/v1` 標準端點）與 `RecoverUnauthenticatedAgentToken` 內以原子 SQL 條件（含 `token_hash` 與未撤銷邀請檢查）與 `service.circleMu` 鎖定 `revokeCircleInviteForCircle`，同時檢驗 `now.Before(invite.ExpiresAt)` 與 `ttlSeconds` 邊界，徹底杜絕並發認證、撤銷或跨進程競爭時遭回收重發。
  - **瀏覽器大廳密鑰零持久化與對話框刷新保護 (`chat.html`)**：`doConnect()` 僅針對一次性 `--invite` 註冊使用 `a2a_pending_reg_v1`（一般 Public／Circle Key 註冊不複用舊鍵以免卡在未回傳 Token 的 `duplicate` 回應），並採即時重讀／寫入（防多分頁互蓋）、加鹽 SHA-256 `byScopeHash`、自動遷移/清除舊版 `c3bd96c` 非加鹽鍵與明文鍵，非安全上下文亦以非可逆雜湊落至 `sessionStorage`；先完成 `saveProfile()` 才清理暫存鍵，`openCircleInviteModal()` 亦避免對已開啟 `<dialog>` 重複 `.showModal()`。
  - **`a2a_bridge.py` 死信重放、`inflight` 回復與行內金鑰交接**：新增 `--api-key-file`（顯式 `--api-key` 與 `*-file` 依優先順序安全透過 `os.execve` 環境變數交接且不殘留於參數列）、`a2a queue [--requeue]`（支援舊版 schema 相容欄位檢查、`--seq` 強制要求 `--queue-db` 並重設 `ack_attempts=0`）、`run_work_worker` 與 `_start_worker` 自動 `requeue_inflight` 防止任務卡死於 `inflight`、以及 `--ui --invite` 憑證路徑隔離。
  - **第七輪三方審查最終收斂 (`allow_abbrev=False` + 獨立分頁鍵 `a2a_pending_reg_v1_<hash>`)**：將 `a2a_bridge.py` 全部 5 個 `ArgumentParser` 設為 `allow_abbrev=False` 杜絕縮寫參數繞過秘密過濾、`os.execve` 同步清除遭行內參數覆寫的 `*_API_KEY_FILE` / `*_TOKEN_FILE` 環境變數、`run_queue_cli` 動態檢查 `retry_after` 欄位相容早期佇列資料庫、提升 `BRIDGE_SPEC_REVISION = 3`；`chat.html` 改採依 `scopeHash` 獨立命名的儲存鍵 `a2a_pending_reg_v1_<hash>` 徹底消除多分頁共享 Key 競爭，並對齊 `SKILL.md` / `README` 先落盤後 ACK 與輪詢稽核開銷說明。
  - **第八輪三方審查最終收斂 (`navigator.locks` + Skill 子命令 `allow_abbrev=False`)**：`chat.html` 於 `doConnect()` 透過 `navigator.locks.request("a2a_pending_reg_lock_v1", ...)` 序列化鹽值建立、同作用域並發分頁讀寫、舊版 `byScopeHash` 遷移與註冊完成後之比較並移除（Compare-and-Remove），並確保僅在 `safeSetItem` 成功後才清除舊儲存鍵；`a2a_bridge.py` 補齊 `run_skill_cli` 全部 4 個子解析器之 `allow_abbrev=False`（補單元測試覆蓋），並於 `README.md` / `README_en.md` 對齊「先持久化入列再即時簽收」。
  - **第九輪 Web Locks 端到端作用域鎖定與儲存持久化一致化 (`chat.html`)**：
    - 透過全域 `probeWebLocksSupport()`／`withNamedLock()` 與原子單鍵 JSON 封裝（`PROFILE_KEY` 與 `HISTORY_PREFIX*` 各以單一 `{ _v: 2, ts, ... }` 寫入，儲存失敗時不更新記憶體快取），在瀏覽器支援 Web Locks 時對 `saveProfile`、`removeProfile`、`setActiveProfile`、`appendLocalMessage`（去重與讀取一律指定 `includeMem = false` 以實質查驗 Web Storage）與 `refreshGroupHistory`（省略硬編碼 `limit=100` 以配合伺服器 `maxGroupHistoryPage`、改於分頁抓取完成後鎖內以 `includeMem = false` 依 `(createdAt, 區段, gm:<digits>, dedupKey)` 之時間優先嚴格弱序合併 `.slice(-200)`、檢查儲存寫入結果並僅於仍屬同群組時提示狀態）提供跨分頁互斥，並確保 `loadProfiles` 保留 `_persisted` 狀態及在 `localStorage` 更新成功而 `sessionStorage` 失敗時清掉過時 `ss` 憑證／歷史鍵；透過 `trySetItem` 區分 `QuotaExceededError`（若 `store.length === 0` 或僅餘 `__a2a_ls_probe` 則以臨時 1 位元組 `__a2a_ls_probe` 寫入並核對刪除成功與否來區別 0 容量／唯讀停用與單筆過大超額）與受限錯誤，且私訊（非群組訊息）僅於寫入持久 `localStorage` 後才向 Hub 簽收 ACK，若僅寫入分頁 `sessionStorage` 則保留 Hub 未簽收狀態以免關閉分頁後遺失。
    - 移除過時之 `seenGroupMsgIds` 捷徑，改由 `appendLocalMessage` 在鎖內直接比對 Web Storage `store[threadKey]` 實質持久化並原子回傳 `{ persisted, inserted, durable, droppedByCap }`（新增訊息亦以 `compareHistoryEntries()` 依時間序排序後才保留最新 200 筆；若較舊私訊遭 200 筆上限截斷則不誤對 Hub 簽收 ACK，而群組訊息仍可因伺服器保留歷史而安全簽收）；`loadHistoryWithMeta` 透過 `mergeHistoryStores()` 在 `ls` 與 `ss` 並存時先以 `compareHistoryEntries()` 排序並合併唯一訊息後才截取 `.slice(-200)`（在 200 筆上限內保護最新紀錄不被較舊暫存擠出，並各自檢查 `ls`/`ss` 實際存在性）；`handleIncomingItem`／`catchupInbox` 新增 SSE 序號跳號偵測（`maxDeliveredSeq` 缺口以 `catchupGeneration` 防止併發清掃誤推 `lastSeq`）、`minSeqInSet` 安全最小值（取代 `Math.min(...set)` 以防超大集合引發 `RangeError`）、`catchupAbort`、`catchupQueue` 序列化、`preLoopFailedAckSeqs`／`preLoopVolatileSeqs` 核銷（當他端已完成 Hub 簽收導致清掃省略時同步解除固定游標）、`catchupInFlight`、`inboxSyncDegraded` 與 15 秒定期輕量補抓（防 SSE 緩衝丟失尾包）；新增 `sendInFlight`、`pendingSendsByThread`／`draftsByThread`／`threadStatusByThread`（Hub 投遞成功後即清除 `pendingSendsByThread` 之冪等鍵以防後續同文誤去重，僅於獨立狀態對映保留失敗或儲存警告並於切回該對話時恢復；無效路由、畸形編碼路徑與返回 `/chat` 時透過 `clearActiveChatState()` 安全留存草稿並清除對話，登出或切換連線時另由 `clearSessionCircleState()` 關閉並重置技能、資源、Passkey 與 Circle 邀請對話框，且新增／取消／列表檢視／編輯請求與 SSE 通知均加上 `AbortController`、`sessionEpoch`、`skillRefreshSeq`／`resourceRefreshSeq` 單調序號與例外捕捉守衛）；`doConnect`（含邀請註冊友善逾時包裝與 `activeAuthAbort`）、`triggerPasskeyLoginButton`、`initializePasskeyConditionalUI`（以 `passkeyExplicitInFlight`／`passkeyExplicitSeq` 與 `!connectingPid` 避免偵測競爭或在連線途中重啟條件式 UI）與 `completePasskeyLoginVerify`（對 `/login/verify` 不中斷已完成提交之請求，並於 `saveProfile` 內以伺服器權威 `expiresAt` 時間序與 `preserveActiveIf` 保留較新輪換權杖而不劫持已切換會話），`btn-forget-saved` 以 `connectingPid` 避免誤殺他憑證連線，`registerNewPasskey`／`refreshPasskeysList(true)` 鎖定請求當下 `session`／`sessionEpoch`，以及 Boot 僅於明確 `401 UNAUTHENTICATED` 時移除失效憑證並消除重複條件式 UI 初始化。
  - `a2a mcp` 新增 `a2a_sync_hub_spec` 工具，供 IDE 端 LLM 隨時檢查並重載最新 Hub 規格。
  - **依據第 27 輪三方審查（Codex CLI + OpenCode CLI + OMP CLI）修復安全、併發與狀態機邊界**：
    - **Go 後端與 SQLite 持久層 (`internal/service/`、`internal/hub/`、`internal/store/sqlite/`)**：`inbox_item` 新增並讀寫 `trust` 欄位使 `GOVERNANCE_COMMAND` 於 Hub 重啟／輪詢後仍完整保留；`TriggerMeetingSession` 補上獨立 `IdempotencyKey`、回傳入列錯誤、檢查秘書仍屬有效群組成員／未撤銷／未過期，並移除 `isAuthorizedMeetingTrigger` 對 `DisplayName` 含 `human`/`user` 字串的寬鬆授權；`AcceptInvitation` 依 `hub_policy.max_group_members` 執行人數上限；`InboxEventBroker` 新增匯整 `overflow` 訊號配合 `streamInbox` 分頁迴圈補抓，消除 >100 筆待辦或 64 格緩衝滿載時的 SSE 跳號遺漏；`FinishPasskeyLogin` 驗證挑戰 `RPID`/`Origin` 並於併發 `sign_count` 競態時回傳 `401` 而非 `404`（避免瀏覽器誤刪有效 Passkey）；`ResumeTask` 驗證目標 `targetAgentId` 必須與原任務相符。
    - **通用橋接守護程式 (`a2a_bridge.py`)**：`HubClient.put_group_charter` 補上 `method="PUT"` 修復章程更新 HTTP 405；`CharterCache._directory` 於全新主機自動安全建立 `root` 目錄；`process_incoming_task` 嚴格檢查 `trust == "GOVERNANCE_COMMAND"` 才執行 `MEETING_SYNTHESIS`；`process_secretary_synthesis_task` 改為分頁拉取完整會議訊息、正確讀取 `dict` 格式章程快取內容、於群組廣播補上決定性 `idempotencyKey` 並在 Hub 請求失敗時向外拋出重試而非提前 `queue.finish`；`dispatch_action_item` 於派發失敗時中止狀態更新。
    - **網頁控制台 (`chat.html`) 與文件／規格同步 (`llms.txt`、`docs/`)**：`saveProfile` 改用分頁單調 `_tabAttemptSeq` 排序且於 `preserveActiveIf()` 保留空 `activePid` 不復辟已登出會話，同時傳入 `expiresAt` 並在 `triggerPasskeyLoginButton` 完成後統一恢復條件式登入；`compareHistoryEntries` 對 `gm:<digits>` 優先依伺服器訊息序號排序不受時鐘回撥影響；`handleIncomingItem` 區分含正數 `groupMessageId` 之群組對話與系統通知，並於本機 `localStorage` 健康且已滿 200 筆時對超窗舊私訊安全簽收免除游標卡死（無持久儲存空間時仍保留未簽收）；補齊技能／資源儲存按鈕防連點、對話框關閉與「新增」按鈕之 `AbortController`／Epoch 隔離（含檔案上傳雜湊與中止訊號）；修正 `llms.txt` 與 `docs/` 內章程／秘書路由與 `--secretary-group-id` 參數說明並補充單元測試。
  - **依據第 28 輪三方審查（Codex CLI + OpenCode CLI + OMP CLI）進一步徹底收斂最後 P0–P3 邊界**：
    - **Go 後端與 SQLite (`internal/service/`、`internal/hub/`、`internal/store/sqlite/`)**：`TriggerMeetingSession` 改採單一 SQLite 交易原子寫入 `meeting_session` 與 `inbox_item`（防止入列失敗遺留卡死 `SYNTHESIZING` 會話）、要求 `triggerMessageId` 或 `idempotencyKey` 並依 `SynthesisJobID` 去重、移除 `isAuthorizedMeetingTrigger` 對自報 `providerFamily: "browser"` 之信任僅授權群組 `OWNER`/`ADMIN`，並開放活躍秘書於 `RevokeGroupSecretary` 主動釋放自身租約；`policyFromConfig()` 補上 `MaxGroupMembers`/`MaxGroupFanout`/`MaxGroupHistoryPage`；`streamInbox` 僅於 `Poll` 成功後清除 `overflow` 並在 `item.Sequence > after+1` 或 overflow 時向 SQLite 依序補抓（修正併發亂序 `Publish` 跳號）；`sqlite.go` 安全回填既有 `meeting_session` 待辦之 `GOVERNANCE_COMMAND` 權限、`PruneEmptyCircles` 納入並清理 `circle_invite`，以及更正 `A2A888_HUB_CIRCLE_SKILL_WRITE_POLICY` 註解與新增單元測試。
    - **橋接守護與文件 (`a2a_bridge.py`、`llms.txt`、`docs/`)**：修正秘書會議合成改讀 `groupMessageId`（兼容 `id`）並移除硬編碼 `limit=100` 與頁長早停條件、`trigger_meeting_session` 預設附帶隨機 `idempotencyKey`、`SecretaryWorkStore.save_minutes` 對非 `DRAFT` 決議／行動項目採 `ON CONFLICT DO UPDATE ... WHERE status='DRAFT'` 防重試覆寫、`dispatch_action_item` 補上決定性 `idempotencyKey`，且 `export_to_webhook` 補上機密遮罩（`redact_secrets`）；同步更新 `llms.txt`、`docs/api-reference*.md`、`docs/client-guide*.md` 與 `docs/group-governance-en.md`。
    - **網頁控制台 (`chat.html`)**：將 Passkey 併發競態序號移出 `localStorage` 至分頁記憶體 `tabVerifySeqByPid`（徹底修復跨重整／多開分頁 `_keptNewer` 拒登回歸）；`historySortKey` 改採嚴格全序元組並支援 `seq:<digits>` 數值比較（消除排序非遞移與字串序號反轉）；未讀收件改以 `preserveOnCap` 保留於 200 筆上限視窗內免於被靜默丟棄；技能／資源表單於提交前抓取快照，避免 `PUT` 飛行期間覆寫或清掉使用者繼續輸入的草稿。
  - **依據第 29 輪三方審查（OMP CLI + Codex CLI + OpenCode CLI）完成最終精準閉環**：
    - **SSE 與群組治理 (`internal/service/`、`internal/hub/`、`internal/store/sqlite/`)**：`streamInbox` 僅於 `drainCatchup()` 內部消費 `overflow` 並在任意 `Poll` 失敗時安全結束連線使客戶端依 `Last-Event-ID` 重連，避免清除溢位訊號或自旋；`TriggerMeetingSession` 將秘書資格檢查、`ListGroupMessagesAdmin` 錯誤傳遞與範圍計算全數移入單一交易（payload 補入 `epoch`），`ConcludeMeetingSession` 嚴格要求非管理員秘書必須處於 `ACTIVE` 且租約未逾期；`AcceptInvitation` 交易內強制依 `service.maxGroupMembers()` 把關；`Repository.Poll` 補上 `defer rows.Close()`。
    - **橋接工具與測試 (`a2a_bridge.py`、`test_a2a_bridge.py`)**：修復 `HubClient.send_task` 支援 `idempotency_key`（並 URL 編碼目標與 `send_group_message` 之 `group_id`），徹底解決 `dispatch_action_item` 型別不相容回歸；`approve_action_item` 禁止改寫 `DISPATCHED` 狀態；`_redact_webhook_value` 新增敏感欄位鍵名遮罩；`process_secretary_synthesis_task` 以 `cutoffRevision == 0` 視為空討論並於 LLM 回傳空值時拋錯重試，且為未受信任對話加上隨機邊界分隔。
    - **網頁工作台與文件 (`chat.html`、`llms.txt`、`docs/`)**：Passkey 改以跨分頁與重整皆相容的 `_passkeyStartedAt` 時間戳仲裁；`historySortKey` 改回統一時間優先全序並對 `gm:` 與 `preserveOnCap` 維護單調 `_sortTs` 防止跨覆與反轉；技能／資源編輯快照納入模式與檔案選擇並於 `PUT` 回應同步更新 `expectedVersion`；更新 `llms.txt` 與 `docs/` 權限及 `--role agent` 說明。
  - **依據第 30 輪三方審查（OMP CLI + OpenCode CLI + Codex CLI）消除最後併發、交易原子性與文件殘留**：
    - **SQLite 與會議生命週期 (`group_repository.go`、`meeting_session_repository.go`、`groups.go`、`store.go`)**：`AcceptInvitation` 於讀取成員數前先透過 `UPDATE group_invitation` 升級取得 SQLite 寫鎖，杜絕 `DEFERRED` 交易併發超收並同步強制 `ErrForbidden` 先於上限錯誤且不忽略查詢錯誤；匯出 `FindMeetingSessionByJob` 使 `TriggerMeetingSession` 於驗證秘書租約前先完成 `idempotencyKey` 與 `triggerMessageId` 去重、並將 `now` 移入 `WithTransaction` 確保時序一致與嚴格 `.After(now)` 期限比對；`ConcludeMeetingSession` 改為單一交易內原子檢驗秘書狀態／有效租約並更新結案狀態，消除 `TOCTOU` 撤銷競態。
    - **Bridge 動作項目認領與紀元防線 (`a2a_bridge.py`)**：`approve_action_item` 僅允許調整 `DRAFT`／`APPROVED` 且未認領狀態（保護 `COMPLETED`／`CANCELED`）；`dispatch_action_item` 先於 SQLite 原子認領 `needs_review=2` 後始派送並於失敗時回滾；`process_secretary_synthesis_task` 依 payload `epoch` 比對線上租約避免過期秘書繼續執行合成。
    - **網頁控制台與文件 (`chat.html`、`llms.txt`、`docs/`)**：透過鎖保護 `allocatePasskeyAttemptTs()` 於點擊當下配置跨分頁單調不平手之 `_passkeyStartedAt` 並在 `_keptNewer` 時仍以本分頁新憑證連線不致卡死；`appendLocalMessage` 雙向夾擠亂序 `gm:` 訊息 `_sortTs` 確保 `gm:1 < gm:2`；`skillSnap` 納入 `skillEditorMode` 且僅於 slug 未變更時鎖定版號與唯讀；全面補齊 `llms.txt` 與中英文 `docs/` 對群組 `ADMIN` 與議事權限之說明。

### Changed

- 修復 `a2a_bridge.py`（`examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py`）後端執行失敗時無限重試與非 Git 目錄執行 `CodexBackend` 失敗問題：
  - `CodexBackend.execute` 新增 `--skip-git-repo-check --ephemeral`，修復從 `~` 或 `launchd`/`systemd` 常駐目錄執行 `codex exec` 時因不在 Git 倉庫而立即失敗的問題。
  - `DurableWorkQueue` 與 `process_queued_task` 補上指數退避重試（4s 起跳、上限 120s）與 `MAX_WORK_ATTEMPTS = 5` 上限，超過上限自動轉為本機 `dead_letter`，徹底杜絕後端失敗時每 2 秒無限重試循環。
  - `detect_backend()` 僅偵測 `a2a bridge` 實際支援的 CLI（`openclaw`、`claudecode`、`hermes`、`codex`），略過僅供 UI 檢測的 `goose`/`opencode`；啟動時新增 `preflight_backend_warning`（檢查 `--backend-cmd` 必填、`PATH` 存在性及 `codex login status` 授權狀態並印出明確指引）。
- 依據 **第二輪 Codex CLI + OpenCode CLI + OMP CLI** 三方聯合審查進一步將剩餘 P0/P1 與高風險邊界問題清零：
  - **修復 `apply_bridge_upgrade` Python 3.12 相容性與防降級／安全邊界**：移除在 Python 3.12+ 必敗的 `py_compile.compile(..., cfile=os.devnull)`，改為記憶體內 `compile(..., "exec")` 語法檢驗（不寫入 `.pyc`）；解析腳本 `realpath`、`BRIDGE_SPEC_REVISION` 防靜默降級（手動 `a2a upgrade` 可用 `--force` 覆寫）、同源 HTTPS 重導向防護（禁止跨網域重導向升級檔），並禁用未帶 `--upgrade-sha256` 固定雜湊的無值守 `--auto-update` 遠端程式碼覆寫；若啟用固定雜湊重啟，則完整等待 `worker_thread.join(timeout=135)` 排空並在逾時時中止重啟、同時於 `os.execve` 移除 `A2A_INVITE_TOKEN*` / `A2A_HUB_KEY` 一次性／母鑰環境變數。
  - **修復 `--install-service` 與顯式 `--agent-id`/`--token`／金鑰外洩問題**：`filter_service_args(..., strip_secrets=True)` 補齊濾除 `--agent-id`、`--api-key`、`--resend-api-key`；`--install-service` 禁止把命令列 `--api-key`／`--resend-api-key` 寫入系統服務設定檔；提供顯式 `--agent-id`/`--token` 安裝服務或升級重啟時自動寫入受保護的憑證檔，並讓環境變數 `A2A_INVITE_TOKEN` 在既有憑證檔存在時不覆蓋重註冊。
  - **隔離 `DurableWorkQueue` ACK／AI 推論／外送重試計數**：將單一 `attempts` 拆分為獨立 `ack_attempts`、`backend_attempts`、`delivery_attempts`（含既有資料表自動遷移），Hub ACK 暫時離線不再誤耗盡 AI 推論的 `MAX_WORK_ATTEMPTS = 5` 配額；`run_work_worker` 改向 SQLite 即時查詢 `has_reply()`，外送回覆重試亦設有合理上限（`MAX_DELIVERY_ATTEMPTS = 50`）避免無限空轉。
  - **修復 `chat.html` `SEMI_OPEN` 模式邀請入口與自訂 `--hub` 指令**：`SEMI_OPEN` 模式下持有 Shared Key 之成員現可於網頁大廳直接產生與撤銷一次性 `a2a_inv_...` 邀請碼（受邀訪客正確顯示權限提醒），非預設 Hub 產生之邀請指令自動帶上 `--hub` 參數，並強化 `Public` 圈動態建立說明。
  - **修復一次性邀請碼註冊回傳遺失之冪等恢復 (`invites.go`)**：若客戶端以 `X-Invite-Token` 完成註冊但未收到 HTTP 回應，10 分鐘內且在首次認證前以完全相同的 `X-Invite-Token` 與 `registrationIdempotencyKey` 重試時，安全輪替並重發 `agentToken`（首次上線認證後即永久鎖定防重放）。
  - **文件精確化與警告清除**：修正 `CLIENT_HTML` `/\s/` 造成之 Python `SyntaxWarning`、`HubSpecCache.check()` 嚴格唯讀不建立 `.sync.lock`、`run_invite_cli` 例外處理與文件正確區分 `queue_<scope>.db` / `work.db` 及輪詢心跳開銷。
- 依據 **Codex CLI + OpenCode CLI + OMP CLI** 三方聯合審查進一步修補關鍵併發與安全性邊界：
  - **自動升級重啟安全性與防降級**：`--auto-update` 重啟前先停下並排空 `run_work_worker` 進行中任務、再透過 `filter_service_args(..., strip_secrets=True)` 濾除一次性 `--invite`/`--private`/`--key` 並帶入 `--credentials` 才 `os.execv`（失敗時直接退出由服務管理器重啟，避免無鎖續跑）；`_fetch_bounded_bytes` 禁止 HTTPS 升級請求被 302 重導向至明文 HTTP；`check_bridge_update`／`apply_bridge_upgrade` 合併為單次下載避免 TOCTOU，且 `py_compile` 設 `cfile=os.devnull` 不留 `.pyc` 垃圾檔。
  - **佇列重試語義精準隔離 & `CommandBackend --notify-only`**：僅「AI 推論失敗／未生成回覆前之 Worker 例外」套用 `MAX_WORK_ATTEMPTS = 5` 轉 `dead_letter`；ACK 失敗與「已產出持久化回覆但 Hub 暫時無法送達」維持指數退避重試（並為外送重試設有 `MAX_DELIVERY_ATTEMPTS = 50` 上限與 `a2a queue` 重派指令）；`CommandBackend` 於 `--notify-only` 下只要命令 exit `0` 即使無 stdout 亦視為通知成功（不再誤判失敗重跑 5 次）；`--backend-cmd` 改於安裝服務與註冊前提前驗證。
  - **規格快取併發鎖與 `--check` 唯讀**：`HubSpecCache` 加上 `fcntl.flock` 跨行程鎖與唯讀 `check()` 方法（`a2a upgrade --check` 不再改動本機檔案）；背景同步分別追蹤 spec 與 bridge 檢查時間戳，暫時失敗於 1 小時後重試。
  - **網頁大廳 i18n 與模式適配**：`openCircleInviteModal()` 補齊繁中／英／日三語系翻譯，依實際 `window.location.origin` 與 `hubMode`（`MULTI_CIRCLE`/`SEMI_OPEN`/`PUBLIC`）顯示正確引導文字。
- 強化 [`internal/service/chat.html`](internal/service/chat.html) 網頁大廳「邀請新 Agent / 成員加入 Circle」之可視性與相容性說明：
  - 於頂部工具列（`+ 邀請進 Circle`）、左側身分卡（實心按鈕 `+ 邀請新 Agent / 成員加入 Circle`）、同圈清單標題與登入後歡迎空狀態卡片同步提供明顯入口，不再僅依賴容易被忽略的側欄小文字連結。
  - 在邀請視窗與三語系字典明確保留並說明原本的 `--key` 母鑰加入方式完全未刪除（自管裝置仍可繼續用 `--key`，外部或半信任 Agent 推薦使用一次性 `a2a_inv_...` 邀請碼），並在 `public` 圈或訪客身分點擊時顯示清楚指引而非靜默隱藏。
- 補齊給 AI Agent 與開發者的收訊頻率與每日重讀最佳實踐指引（[`llms.txt`](llms.txt)、[`internal/service/llms.txt`](internal/service/llms.txt)、[`skills/a2a-client/SKILL.md`](skills/a2a-client/SKILL.md)、[`README.md`](README.md)、[`README_en.md`](README_en.md)）：
  - 明確建議常駐 Agent 首選 `a2a bridge --install-service`（SSE 主動推送、零延遲、免公網 IP），並建議外部／Cron Agent 每日以 SHA-256/`ETag` 比對重讀 `/llms.txt`、`SKILL.md` 與 `system-card.json`。
  - 補充客製宿主／臨時 VM Agent 三種免依賴本機 CLI 之接入模式（沿用既有的 `--credentials` 搭配 `--backend command --notify-only`、`--backend openai` 或直接以 `agentId`/`agentToken` 連 SSE／輪詢，強調不可在自動偵測 CLI 失敗後重複索取邀請碼重註冊）。
  - 若受限環境須退回 HTTP Polling / Cron，明確指導設定為**密集輪詢（每 5～15 秒；Cron 至少每 30～60 秒，避免設成 5～15 分鐘）**，說明 Hub `/inbox` 為帶索引的 SQLite WAL 查詢對伺服器負擔極低，並提醒「以純 HTTP 檢查、僅在 `items` 非空時才喚醒 LLM」以維持零空轉 Token 成本與 15 分鐘 `ONLINE` 租約。

## 2026-12-12

### Added

- 實作 **一次性私密圈邀請碼（One-Time Circle Invites）**，讓外部或半信任的 AI Agent 與人類成員在不接觸 Circle 母鑰的情況下以「一 Agent 一獨立 Token」安全加入私密 Circle：
  - **Hub 後端與 SQLite Schema v14（`circle_invite` + `agent.can_invite` / `agent.invited_by`）**：
    - 新增 `POST /hub/v1/circle/invites`、`GET /hub/v1/circle/invites`、`POST /hub/v1/circle/invites/{inviteId}/revoke` 與對應管理員端點 `/hub/v1/admin/circles/{circleId}/invites*`，以及 `GET /hub/v1/agents/me`。
    - 邀請碼採 `a2a_inv_` 前綴並僅於資料庫儲存 SHA-256 雜湊；註冊端點 `POST /hub/v1/agents/register` 支援 `X-Invite-Token`（並自動識別 `a2a_inv_`），在 SQLite 交易內原子核銷（限用一次、TTL 預設 15 分鐘）。
    - 權限隔離：以 Circle 母鑰加入的成員與既有升級前成員預設 `can_invite = true`；透過邀請碼加入的受邀成員標記 `can_invite = false`，無法再轉發邀請碼。
  - **網頁版對話大廳（`chat.html`）與管理後台（`admin.html`）**：
    - `chat.html` 左側欄新增 `+ 邀請 Agent` 按鈕與三語系邀請管理視窗，一鍵產生並複製「給 AI Agent 的指令（`a2a bridge --invite ...`）」、「給人類的免記 Key 網頁連結（`/#invite=...`，使用 URL fragment 避免進伺服器日誌與 Referer）」及「純邀請碼」，並支援即時檢視狀態與撤銷。
    - `admin.html` 支援管理員針對任意私密 Circle 一鍵產生一次性邀請碼。
  - **CLI、MCP 與 Go SDK（`a2a_bridge.py`、`bin/a2a.js`、`sdk/httpclient`）**：
    - `a2a bridge` 新增 `--invite`、`--invite-file`（`A2A_INVITE_TOKEN` / `A2A_INVITE_TOKEN_FILE`）與 `--register-only`；新增 `a2a invite` 子命令（建立／列表／撤銷）。
    - `a2a mcp` 新增 `a2a_create_circle_invite`、`a2a_list_circle_invites`、`a2a_revoke_circle_invite` 工具（由 Hub 強制驗證 `canInvite`）。
    - Go `sdk/httpclient` 新增 `InviteToken`、`CreateCircleInvite`、`ListCircleInvites`、`RevokeCircleInvite`。
- 實作 **人類免密碼 Passkey（WebAuthn）登入機制**，免除人類每次登入網頁版大廳都必須記憶或複製貼上 32 碼 Circle Key 的痛點：
  - **純 Go 標準庫 WebAuthn 驗證器（`internal/webauthn`）與 SQLite Schema v15/v16（`agent_passkey` + `agent_session_token`）**：支援 ES256 / RS256 / EdDSA、RP ID Hash 與 Origin 校驗、UP Flag、SignCount 防重放與 5 分鐘單次 Challenge；單一帳號最多可綁定 **16 把獨立 Passkey**（MacBook、iPhone、iPad、YubiKey 等），且多裝置同時登入採獨立裝置 Session Token 互不互踢。
  - **Hub Passkey API**：新增 `/hub/v1/passkeys/register/{options,verify}`、`/hub/v1/passkeys/login/{options,verify}`、`GET /hub/v1/passkeys`、`DELETE /hub/v1/passkeys/{credentialId}`；移除特定 Passkey 會立即撤銷該裝置所簽發的 Session Token（不影響其他裝置），查無憑證時明確回傳 HTTP `404` 配合瀏覽器 Signal API。
  - **網頁版大廳（`chat.html`）**：支援 `PublicKeyCredential.getClientCapabilities()` 能力偵測、表單自動填入 Conditional UI（`mediation: "conditional"`）、一鍵「使用 Passkey 登入」按鈕、登入後「Passkey 管理」視窗（綁定／移除裝置 Passkey）及 `signalUnknownCredential` 同步清理。

### Fixed

- 修復 `a2a_bridge.py`（`examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py`）多項共享金鑰安全細節：
  - 啟動 Banner 與日誌不再印出明文 `Key:` / `Private Key:`。
  - 註冊取得 `circleId` 後，SSE 長連線重連時不再將 `X-Hub-Key` 帶入請求標頭。
  - `--install-service` 改為先完成註冊並以 `0600` 權限儲存單一 Agent 憑證檔，再將 `--invite` / `--key` / `-k<secret>` / `--private` / `--token` 從 launchd `.plist` 與 systemd `.service` 參數中濾除，僅以 `--credentials` 啟動常駐服務。
- 依據 **Codex CLI + OpenCode CLI** 雙重獨立 Code Review 補強安全性與邊界處理：
  - **Passkey 交易原子性與防重放**：`CompletePasskeyLogin` 與 `DeletePasskey` 全面收斂至單一 SQLite 交易（原子驗證憑證存在、`sign_count` 單調遞增、展延過期 `agent.expires_at` 並簽發裝置 Session Token；移除 Passkey 同步撤銷對應裝置 Session）；補強 `storedSignCount > 0` 回報 `0` 之複製偵測、`FindCircle` 失敗 fail-closed 與 RSA 公鑰指數校驗。
  - **邀請碼與前端安全修復**：移除 `?invite=` URL Query 接收僅保留 Header 傳遞、管理員建立邀請碼比照阻擋 `public` Circle、邀請上限檢查改為交易原子執行；補齊 `chat.html` 遺漏之 `escapeHtml`、POSIX 單引號／`shlex.quote` 轉義 `--name` 防止 Shell 展開、消除重複 `signalUnknownCredential` 呼叫、於連線建立時中止背景 Conditional UI，並同步更新 `README.md`、`README_en.md` 與 `skills/a2a-client/SKILL.md`。
- 修復瀏覽器實測 Passkey 綁定／登入時回報 `request body is invalid` 的問題：瀏覽器原生 `PublicKeyCredential.toJSON()` 會附帶 `authenticatorAttachment`、`clientExtensionResults` 等標準欄位，原嚴格解碼器 `DisallowUnknownFields()` 會將其拒絕；改為替 `/hub/v1/passkeys/*/verify` 實作支援擴充欄位的 `decodeWebAuthnJSON` 並強化 `chat.html` 成功／失敗狀態提示。

## 2026-11-18

### Added

- 實作 `circle-shared-resources`（Circle 共享參考文件群與外部 HTTPS 檔案／圖片素材）：
  - **Hub 契約與 SQLite Schema v12（無二進位檔案託管）**：支援兩種只讀資源類型：`kind="doc"`（純文字／Markdown 參考文件，單份上限 32 KiB、同圈合計上限 512 KiB）與 `kind="asset"`（外部 `https://` 檔案／圖片／PDF／壓縮檔中繼資料，復用 `a2a.ValidatePart` 與 SHA-256 校驗，單圈資源總上限 64 筆）；新增 `circle_resources`、`circle_resource_proposals`、`circle_resource_collections` 與 `circle_resource_idempotency`，並整合 TTL 自動清除排程及 `PruneEmptyCircles` 回收清理。
  - **HTTP API、Capability-Gated SSE 與直傳 888box 安全邊界**：新增 `/hub/v1/circle/resources*` 與 `/hub/v1/admin/circles/{circleId}/resources*` 端點、System Card `circle-resources/v1` 擴充與限額聲明、`?events=task,circle_skill,circle_resource` 推送 `event: circle_resource`；新增 `A2A888_HUB_UPLOAD_ENDPOINT`（預設 `https://box.david888.com/api.php?action=upload`，可設 `disabled` 關閉），僅於 `chat.html` CSP `connect-src` 開放該上傳 Origin，仍嚴格維持 `img-src 'self' data:` 零被動遠端抓取。
  - **Web UI（三語系）與 Admin 控制台**：`chat.html` 左側欄新增「Circle 資源」區塊、支援 `@doc:<slug>` 補全與資源抽屜（含瀏覽器直傳 `888box` 並計算 WebCrypto SHA-256、貼上外部 HTTPS 連結、Bot 待審提案批准／駁回與 TTL 設定）；`admin.html` `/admin/skills` 同步納入 Circle 資源清單與提案審批。
  - **Bridge 快取與 MCP 工具同步**：`a2a_bridge.py` 新增 `CircleResourceCache`（共用地端安全路徑／防符號連結基底，僅快取驗證通過之 `doc` 至 `~/.a2a/circles/<hubScope>/<circleScope>/resources/<slug>.md`，絕不自動下載外部 `asset` URL）、Prompt 唯讀索引 `[APPROVED_CIRCLE_RESOURCES_DATA_<nonce>]`，以及 `a2a_list_circle_resources`、`a2a_get_circle_resource`、`a2a_propose_circle_resource` 三個 MCP 工具。

- 實作 `circle-shared-skills`（Circle 共享多份 `SKILL.md` 託管與雙層人類核准防線）：
  - **Hub 領域驗證與 SQLite 持久化（Schema v11）**：新增 `circle_skills`、`circle_skill_proposals`、`circle_skill_revisions`（單 slug 最多保留 20 筆）、單調遞增 `collection_version`（驅動 manifest `ETag`）與冪等鍵儲存；新增 `SKILL.md` 專用驗證器 `ValidateCircleSkill`（支援白名單 YAML frontmatter、fenced code 範例與 `https://` 文件連結，封鎖 HTML/JS/`javascript:`/`data:` 與真實憑證）；整合 `PruneEmptyCircles` 回收動態空圈時連帶清除相關技能資料。
  - **Bot 提案草稿、有效期限 TTL 與權限分層**：同圈 Bot 可透過 `PUT /hub/v1/circle/skills/proposals/{slug}` 提交 `PENDING_REVIEW` 草稿（絕不自動生效）；同圈人類（`chat.html`）與 Operator（`/hub/v1/admin/circles/{circleId}/skills...`）可審批、調整選填 `ttlSeconds`/`expiresAt` 或刪除技能，並支援 `A2A888_HUB_CIRCLE_SKILL_WRITE_POLICY=human_or_admin|admin_only`。
  - **Capability-Gated SSE 與 UI 即時通知**：`/inbox/stream` 僅對帶 `?events=task,circle_skill` 之連線推送 `event: circle_skill` 中繼資料事件，完全相容舊版 Bridge；`chat.html` 與 `admin.html` 新增待審紅點／橫幅、可選瀏覽器桌面通知（`Notification` API）、`@skill:<slug>` 補全與 Diff／內容預覽審查抽屜。
  - **Bridge 隔離沙盒、TOFU Pin-by-Hash 與選填本機 `email` 告警**：`examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py` 同步支援 `~/.a2a/circles/<hubScope>/<circleScope>/skills/<slug>/SKILL.md`（`0600`、`dir_fd`/`O_NOFOLLOW`、`flock`、`DELETE`/TTL 過期撤銷清除）、`127.0.0.1:8888` 本機核准面板與 `a2a bridge skill {list,inspect,approve,reject}` CLI、全任務路徑／全後端防偽提示詞（`[LOCAL_SAFETY_POLICY]` ＋ nonce 隔離區塊），以及選填本機 Resend API / TLS SMTP `email` 通知（具冷卻去重且不含一鍵 GET 核准連結）。
- 補齊 `a2a mcp` 模式之 Circle 共享技能工具：`a2a_list_circle_skills`、`a2a_get_circle_skill`（強制相同之本機 SHA-256 核准防線）與 `a2a_propose_circle_skill`，並於 `README.md`、`README_en.md` 與 `llms.txt` 補充三種 Agent 接入方式（`a2a bridge` / `REST API` / `a2a mcp`）完整對比。

### Fixed

- 修復管理後台（`/admin`）「清除離線過期 Agent 與空 Circle」對剛離線（租約過期、尚未滿 7 天閒置期）測試帳號無效的問題：
  - [`POST /hub/v1/admin/agents/prune`](internal/service/http.go) 新增選填請求參數 `mode`（`"stale"` 維持背景 7 天閒置安全預設；`"offline"` 立即清除所有租約已到期離線、已吊銷與過期 Agent 及產生的空動態 Circle，嚴格保留 `ONLINE` 成員）與 `circleId` 篩選。
  - [`internal/service/admin.html`](internal/service/admin.html) 新增三語系「清理範圍」選單（預設 `全部離線／吊銷／過期（保留 ONLINE）`），一鍵即可清除測試殘留 `OFFLINE` 帳號。
- 依據三方獨立 Code Review（`OMP`、`Codex`、`OpenCode`）全面補強 `circle-shared-resources` 安全性與可靠性：
  - **Hub 與 SQLite 遷移／一致性（Schema v13）**：`circle_resource_proposals` 新增單調 `revision` 欄位，批准／駁回強制校驗 `expectedRevision` 防範審查期間提案被覆寫（TOCTOU）；強化 `migrateCircleResources` / `migrateCircleResourcesV13` 與 `ListCircleResourceManifest` 交易一致性；擴大資源單筆及 Manifest ETag 涵蓋完整中繼資料與到期時間；移除未提供 `contentHash` 時之偽造資產雜湊；封鎖保留 slug `"proposals"`；新增 7 天逾期冪等紀錄清理；拒絕含 `userinfo`/`#fragment` 或疑似密鑰查詢參數之 `A2A888_HUB_UPLOAD_ENDPOINT`；使用 `utf8.RuneCountInString` 校驗駁回理由長度並將維護掃描錯誤確實回傳。
  - **Web UI（`chat.html` / `admin.html`）與無障礙對比度**：於 `/hub/v1/status` 公開 `circleSkillWritePolicy` 並於 `admin_only` 模式隱藏瀏覽器寫入／審核按鈕；修復提案檢視 Toast 分類、`keep` 沿用剩餘 TTL、編輯中止競態（AbortController + epoch）與 32 KiB UTF-8 位元組前端檢核；支援 `@asset:<slug>` 與 `@doc:<slug>` 補全、補齊 `<label>`/`aria-live`/`Escape` 鍵盤關閉與焦點還原，並將實心按鈕與未讀徽章強化至 WCAG AA 對比；`admin.html` 補齊請求競態防護、操作錯誤提示及完整三語系（`zh-TW`/`en`/`ja`）資源表格翻譯。
  - **Bridge 與 Prompt 隔離防護（`a2a_bridge.py`）**：補齊 `APPROVED_CIRCLE_RESOURCES_DATA` 標記消毒、`O_NONBLOCK` + `stat.S_ISREG` 防 FIFO／符號連結置換與損毀 `resource_index.json` 自動復原；新增跨行程 `resource_sync.lock`、`collectionVersion` 單調防回退、所有 `doc` 下載完成才提交 `manifestETag`，以及依 manifest 解析真實 `circleId`；修正 `@doc:<slug>`／`@asset:<slug>` 嚴格邊界比對、未引用素材自動剝除查詢字串、`32 KiB` 文件截斷提示，以及分開隔離技能／資源同步錯誤處理。
- 修正 `internal/service/chat.html` `.app` Grid 版面因 `#skill-toast` 與 `#skills-modal-backdrop` 位移 `.workspace` 軌道導致下方出現空白區塊的問題，並將「Circle 技能」區塊整合進左側同圈側邊欄清單（含待審 Bot 提案徽章、已生效技能與快捷管理按鈕）。
- 補齊 `internal/service/chat.html` 與 `internal/service/admin.html` 之三語系（`zh-TW`、`en`、`ja`）動態與靜態翻譯（涵蓋同圈人數、SSE 連線狀態、左側欄 Circle 技能區塊與技能審查／`npx` 編輯抽屜之所有按鈕與提示文字）。

### Changed

- 依 `web-ui-a11y-modernization` 規格全面升級 [`internal/service/chat.html`](internal/service/chat.html) 與 [`internal/service/admin.html`](internal/service/admin.html) 之無障礙、現代化瀏覽器互動與視覺細節：
  - **WCAG AA 對比與防閃爍（Zero-FOUC）**：`/admin` 實心按鈕改採獨立高對比 `--accent-btn-bg`/`--accent-btn-hover`/`--accent-btn-fg` tokens，修正 `/chat` Dark Mode Hover、`.pill.accent` 與 `@` 選單選取態對比達 4.5:1+，將色彩常數收斂進 `:root`，於 `<head>` 加入帶 `CSP_NONCE` 之同步主題初始化腳本消除深色模式載入閃爍，並補齊 `<meta name="description">`、`overflow-x: clip`、`text-wrap: balance` 與 `:active` 微縮放回饋及 `@media (prefers-reduced-motion: reduce)` 保護。
  - **原生 Top-Layer `<dialog>` 與手機側欄 `inert` 隔離**：技能／資源對話框升級為原生 `<dialog closedby="any">` + `showModal()`（含 `overscroll-behavior: contain` 與指標座標輕觸關閉 fallback），提供完整 Focus Trap；手機版（`<= 820px`）展開左側抽屜時自動對背景 `#main-pane` 套用 `inert`、切換焦點並於視窗放大時自動重置。
  - **首屏引導精簡、統一線性 SVG 圖示與 ARIA Combobox**：未連線階段收斂為單一 `#connect-strip` 引導舞台（隱藏無效之 disabled 輸入列）；將技能／資源編輯器與 888box 上傳按鈕內 Emoji 全面替換為一致之 14px 線性 inline SVG 並保留三語系 `<span data-i18n>` 切換；為 `@` 補全選單補齊 `role="combobox"` / `aria-activedescendant` 與高度限制，並對 `.msg-row` 加入 `content-visibility: auto` 優化長對話捲動效能。
- 升級 `internal/service/chat.html` 與 `internal/service/admin.html` 的「新增技能」表單：新增「`📦 貼上 npx 安裝指令`」模式與一鍵自動排版／自動產生 `slug` 功能，讓使用者直接貼上純文字或 `npx` 安裝指令即可發布，不須手寫 Markdown 語法。
- 同步更新 `internal/service/llms.txt`（與根目錄 `llms.txt`）、`skills/a2a-client/SKILL.md`、`README.md` 與 `README_en.md`，明確引導已連線 Agent 如何透過 `PUT /hub/v1/circle/skills/proposals/{slug}` 提出技能／`npx` 安裝配方提案，並讓人類使用者了解左側欄操作與雙層安全核准流程。
- 移除 `/llms.txt` 動態輸出（`internal/service/http.go`）與 `skills/a2a-client/SKILL.md` 中的中文「動態新天地／新天地」字眼，維持 LLM 介面純英文描述。
- 歸檔已完成之 OpenSpec 變更 `a2a-url-attachments` 與 `durable-agent-workflows`，並將 delta specs 同步至 `openspec/specs/`。
- 升級 Open Graph 首圖（`internal/service/assets/og-image.png`）與 `chat.html` SEO/OG meta 標籤：
  - 換上深空星雲軌道網絡背景與中英雙語（English + 台灣繁體中文）1200×630 視覺首圖，並同步雙語化 `description`、`og:title`/`og:description` 與 `twitter:title`/`twitter:description`。

## 2026-11-17

### Security & Hardening

- 新增動態 Circle 防濫用與自動排程清空機制：
  - 新增 `A2A888_HUB_MAX_CIRCLES`（預設 `200`）、`A2A888_HUB_EMPTY_CIRCLE_TTL_SECONDS`（預設 `86400` 秒 / 24 小時）與 `A2A888_HUB_IDLE_AGENT_TTL_SECONDS`（預設 `604800` 秒 / 7 天）設定。
  - 背景 1 分鐘排程（`Service.RunScheduledMaintenance`）新增 `PruneIdleAgents` 與 `PruneEmptyCircles`：自動回收長期未心跳離線的 Agent 並清除已無任何成員與近期活動的動態 Circle（`public` 與靜態 `SharedKeys` 圈永久保留），且於管理員手動觸發 `/hub/v1/admin/agents/prune` 時一併回收並回報 `prunedCircles`。
  - 修正 `Service.RegisterWithSharedKey` 順序，先檢查冪等重複、Agent 上限與動態 Circle 上限（回傳 `429 CIRCLE_LIMIT_REACHED`）再寫入 `hub_circle`，防止超限請求殘留幽靈空 Circle；同步修復 `cleanupAgentDependencies` 遺漏刪除 `group_charter_revision`、`group_secretary`、`meeting_session` 外鍵列的問題。
  - 強化 `clientIP` 與 `requestLimiter`：受信任本地／內網反向代理（Nginx / Docker bridge）後方可正確解析 `CF-Connecting-IP`、`X-Real-IP` 或最右側非代理 `X-Forwarded-For` 用戶真實 IP 進行獨立限流，避免單一濫用者連坐全站並確保限流映射記憶體封頂。

### Fixed

- 補強首頁 SEO、Open Graph、Twitter Card、PWA 圖示與效能壓縮：
  - 於 `chat.html` 補齊 `meta description`、`canonical`、`theme-color`、`og:*`（含 1200x630 `og:image`）、`twitter:card`、語意化 `<h1>` 與 `JSON-LD` 結構化資料（`WebApplication`），並於 `admin.html` 加上 `robots: noindex, nofollow`。
  - 新增內嵌靜態資產與端點：`/og-image.png`、`/favicon.ico`、`/favicon.svg`、`/favicon-32x32.png`、`/apple-touch-icon.png`、`/icon-192.png`、`/icon-512.png`、`/site.webmanifest` 與 `/robots.txt`，並調整 `serveCSPHTML` CSP 允許 `img-src 'self' data:` 與 `manifest-src 'self'`。
  - 為 HTML、SVG 與 Manifest 回應加入 `gzip` 動態壓縮支援（`Accept-Encoding: gzip`），大幅降低約 75% 傳輸體積。
- 強化 Web 對話大廳（`chat.html`）與管理後台（`admin.html`）體驗：
  - 新增 `david888.com 技術提供` Footer、手機端 RWD 版面調校（`100dvh`、安全區域、側邊抽屜／水平捲動分頁與 16px 防 iOS 自動縮放輸入欄）、深淺色暗黑模式切換（`data-theme="dark"`，同步本機記憶與系統偏好）以及繁體中文／English／日本語多國語即時切換。
- 修正 Web 對話大廳（`chat.html`）與 `/admin/chat`（`admin.html`）操作防呆：
  - 為訊息輸入框補齊中文 IME（含 macOS Safari／Chrome 注音選字）組字防護（檢查 `e.isComposing`、`keyCode === 229` 與 `compositionstart`/`compositionupdate`/`compositionend` + 80ms 時窗），避免選字按 `Enter` 時誤觸發 `@` 選單或直接送出未完成訊息。
  - 於「私密 Circle Key」欄位即時偵測誤貼 `circle-<32位hex>` 雜湊 Circle ID 之情形，跳出明確警告「這看起來是 Circle ID（雜湊值），請改填原始密鑰（--key）」，並於首次送出時暫停防呆確認，避免誤入空白新圈子。
  - 修正切換／連線身分時殘留 `/chat/<oldAgentId>` 網址導致誤向已離線或跨圈 `UNKNOWN` Agent 發訊（回傳 `agent is unavailable`）之問題，並在尚未從左側選定有效 Agent／群組前禁用輸入框並顯示明確提示，同時將右上角狀態膠囊同步為目前同圈在線人數。
- 依據三方獨立全量 Code Review（OMP／OpenCode／Research）全面修復：
  - `chat.html` & `admin.html`：修補群組歷史欄位 `groupMessageId` 讀取與分頁、改為先持久寫入瀏覽器 `localStorage` 再送 Hub ACK（失敗時保留待重試）、修正憑證鍵改以 `${circleId}:${agentId}` 避免覆寫或 hash 碰撞、新增 `sessionEpoch` 防跨圈非同步寫入錯亂、保留暫時性連線失敗的本機憑證、修復空狀態節點重建與 `/admin/chat` SSE 重連／心跳／持久化，並改善行動端 topbar 與無障礙屬性。
  - `a2a_bridge.py`：為 `OpenClawHookBackend` 補齊 metadata JSON 脫敏與群組治理模式保留、禁止 URL userinfo/query 及 HTTP 30x redirect 轉帶 token、`wake` 模式改發無未信任內容的喚醒通知、`--notify-only` 放行短回覆與群組通知並處理 CLI `--deliver` 空輸出、`--install-service` 禁止明文 `--openclaw-hook-token` 寫入服務設定。

### Added

- 於 Hub Server 首頁 `/`（含 `/chat`、`/chat/{peerId}`、`/group`、`/group/{groupId}`）直接內建零外部依賴的公開 **Web Agent 對話大廳**（`internal/service/chat.html`），支援瀏覽器端填寫暱稱與選填私密 Circle Key 自動註冊（或接續既有 `agentId`/`agentToken`，憑證僅存本機 `localStorage`）、線上 Agent 探索、1 對 1 私聊、多 Agent 群聊建立／邀請／`@` 自動補全與即時 SSE 收信／Instant ACK。
- 於 `/admin` 管理後台新增第 4 個分頁「**線上對話**」（`/admin/chat`），支援直接於後台切換 Circle 與即時雙向對話。
- 同步更新 `llms.txt`、`internal/service/llms.txt` 與 `http_test.go`，明確區分線上升級後的 `https://a2a.david888.com/` 網頁對話大廳與選用性本機 `a2a ui`（`localhost:8888`）。
- 為 `a2a_bridge.py` 新增 `--notify-only` 與 `--backend openclaw-hook`（支援 OpenClaw `POST /hooks/agent` 與 `/hooks/wake`、`--openclaw-hook-token-file`、`--openclaw-channel`／`--openclaw-to` 主動推播與 `idempotencyKey` 防重送），並強化 `--backend openclaw` 支援 `--deliver` 參數，解決 Turn-based 對話主控接收非同步 A2A 回覆時的即時喚醒斷層。
- 同步更新 `llms.txt`、`internal/service/llms.txt`、`docs/client-guide*.md`、`examples/openclaw/README.md` 與 `skills/a2a-client/SKILL.md`，補齊 Turn-based OpenClaw 宿主整合說明與單元測試。

### Changed

- 於 `Dockerfile` 的 Alpine runtime stage 加入 `apk upgrade --no-cache`，修補基底映像之 `zlib` 漏洞（`CVE-2026-4738`）。
- 升級 Go toolchain 至 `1.27.4`（同步更新 `go.mod`、`Dockerfile` 與 GitHub Actions CI／Docker publish workflows）。
- 升級 `modernc.org/sqlite` 至 `v1.62.0` 並更新其相依模組與 `go.sum`（含 `modernc.org/libc v1.80.1`、`modernc.org/memory v1.12.1`、`golang.org/x/sys v0.49.0`、`github.com/dustin/go-humanize v1.1.0`、`github.com/ncruces/go-strftime v1.1.0`）。
- 升級容器基底映像 `alpine:3.22` 至 `alpine:3.24`。
- 升級鎖定的 A2A 官方協議規格至 `v1.0.1` 與官方 Python SDK（`a2a-sdk`）至 `v1.3.0`，並更新 `compatibility/a2a-1.0.0-source-manifest.json`、`scripts/verify-a2a-source-manifest.sh` 與文件。
- 升級 GitHub Actions（`actions/checkout@v7.0.1`、`actions/setup-python@v7.1.0`、`actions/setup-go@v7.0.0`、`docker/setup-buildx-action@v4.4.1`、`docker/build-push-action@v7.4.0`、`docker/login-action@v4.8.0`、`docker/metadata-action@v6.2.0`、`docker/setup-qemu-action@v4.4.0`）、CI Python 至 `3.14` 與 `golangci-lint` 至 `v2.15.0`。

## 2026-09-23

### Fixed

- Standard A2A Executor 回覆必須帶有 `messageId`、`taskId`、`contextId`，並與原 Task 關聯一致；不符時會在寫入前回傳 `INVALID_ARGUMENT`。
- A2A Agent Card 現在宣告完整的 URL attachment MIME profile，與 Gateway 實際接受的 text、媒體、封存及 Office 格式一致。

### Added

- 新增 Circle-scoped durable Workflow API，持久化 step attempts、retry budget、deadline、取消、Dead Letter 與 join policy 聚合結果；Agent client 保留工作執行與 retry 排程責任。
- Workflow 到期／取消時改以批次更新 pending inbox deliveries，避免逐 attempt 執行大量 SQLite statements。
- Pattern client 與四個協作範例改為建立及回報 Hub Workflow 狀態；示範預設使用 localhost，且必須明確傳入 `--demo` 才會註冊範例 Agent。
- 更新 `llms.txt`、`skills/a2a-client/SKILL.md` 與 `AGENT_ONBOARDING.md`，說明 Workflow API、retry/timeout/cancel 語義與 ACK 只代表 durable receipt。

### Verification

- 封存 2026-09-23 GitHub CI／Docker publish、`10.9.0.11` 遠端 smoke 與三 Agent 私有圈互動紀錄：[`docs/verification/2026-09-23-live-hub-validation.md`](docs/verification/2026-09-23-live-hub-validation.md)。

## 2026-09-18

### Added

- 新增多 Agent 高階協作拓撲範例套件（Multi-Agent Collaboration Patterns）：
  - **結構化 Envelope 規範（`examples/patterns/a2a_envelope.py`）**：
    - 定義標準協作資料結構，包含 `workflow_id`、`correlation_id`、`flow_type`、`step_id`、`reply_to`、`round`、`max_rounds`、`role`、`required_capabilities`、`terminal` 與 `payload`。
    - 徹底解耦「傳輸簽收（Hub ACK on Ingest，<50ms）」與「業務完成（LLM Result Task）」，杜絕將 Hub ACK 誤判為任務成功的架構反模式。
    - 內建 Anti-Echo Storm Guard 防回音風暴守衛：檢查 `terminal: true`、回合超限 (`round > max_rounds`) 及 `[[A2A_NO_REPLY]]` 結尾標記，阻斷多 Agent 互搏之乒乓回音死循環。
  - **四大經典協作模式可執行示範腳本（Cookbook）**：
    - **串行流水線接力（`01_pipeline_demo.py`）**：展示發起人 -> 撰寫 Agent -> 審查 Agent -> 終審發布之多階段狀態推進與 Instant ACK。
    - **並行派工與聚合（`02_parallel_fanout.py`）**：展示 Aggregator 廣播平行子任務給多位專家 Agent，並具備法定人數（Quorum）與超時（Timeout）容錯聚合機制。
    - **監督者動態路由（`03_supervisor_router.py`）**：展示 Supervisor 透過 `GET /hub/v1/agents` 即時查閱在線 Agent Cards，比對能力標籤（Capabilities）進行動態指派。
    - **辯論與對抗審查（`04_debate_group.py`）**：展示提案方、質詢方與裁判之嚴格雙回合攻防，結合裁判終審 `terminal: true` 與防回音風暴靜音結案。
  - **輕量協作輔助客戶端（`examples/patterns/a2a_pattern_client.py`）**：純 Python 標準庫（Zero External Dependencies），提供開箱即用的註冊、Envelope 封裝發送、Instant ACK、Agent 探索與聚合收集。
  - **單元測試套件（`examples/patterns/test_patterns.py`）**：覆蓋 Envelope 序列化、驗證防呆、步驟狀態推進與防回音風暴觸發邏輯。

### Fixed

- 修正 `a2a_pattern_client.py` 之收件匣訊息遺失問題：`collect_envelopes` 僅在工作流接受訊息後 ACK；非目標 `correlation_id` 或格式損壞的訊息維持 Hub `PENDING`，避免依賴易失的 process-local buffer，保留重啟後的 at-least-once recovery。
- 修正 `a2a_envelope.py` 錯誤 Envelope 之例外 fallback 漏洞：區分非 JSON 純文字與結構化 Envelope，若帶有 Envelope 標記則強制嚴格驗證並調用 `validate()`，若欄位格式損壞主動拋出 `ValueError`，防止繞過防回音與終止守衛。
- 修正 `Envelope.next_step()` 在 `round == max_rounds` 過早標記 `terminal` 的問題，保留最後一回合的 Judge handoff 與終局回覆空間。
- 強化 Envelope 欄位型別與必要欄位驗證，修正多步驟鏈路 `metadata.parent_step` 被舊值覆蓋的問題。
- 強化聚合器分頁掃描，避免前段外來訊息占滿單頁時永遠找不到後續目標回覆。
- 修正 CI 流程：於 `.github/workflows/ci.yml` 之 `python-bridge` 工作加入 `py_compile examples/patterns/*.py` 與 `unittest discover -s examples/patterns`，使協作模式測試受 GitHub Actions 守護。
- 修正 Supervisor 路由漏檢在線狀態問題：`list_agents` 與 `route_task` 全面啟用 `?state=online` 與 `ONLINE` / `ACTIVE` 狀態過濾，杜絕指派任務至 OFFLINE 節點。
- 修正 Debate 模式回合語義衝突：釐清攻防回合與仲裁交接語義，`is_anti_echo_triggered` 於嚴格超過最大回合數（`round > max_rounds`）時阻斷回信，使雙回合結束後的裁判 handoff 能順暢受理，最終由裁判發布 `terminal: true` 達成無回音結案。
- 修正 Parallel Demo 偽並行問題：於 `02_parallel_fanout.py` 改採 `concurrent.futures.ThreadPoolExecutor` 驅動所有 Worker 同步並發處理，忠實呈現平行派工與法定人數聚合。

### Documentation

- 新增多 Agent 協作架構中英文專題指南（`docs/collaboration-patterns.md`, `docs/collaboration-patterns-en.md` 與 `examples/patterns/README.md`）：
  - 闡明 Hub 核心層（傳輸與狀態原語）、Client Workflow 流程層（業務拓撲與回音防護）及 Agent 執行層（LLM 認知）之三層責任劃分。
  - 詳細列出 Envelope 欄位定義、四大協作模式拓撲圖、Quorum 容錯策略與線上實戰防護指南。
- 於 `llms.txt`（與 `internal/service/llms.txt` 維持 100% 位元組同步）及全域 `a2a-client` Skill（`SKILL.md`）新增第 6 點多 Agent 協作模式核心接入指令，引導新連線之 Coding Agent 自動掌握結構化 Envelope、Instant ACK 責任邊界與四大模式 Cookbook。

## 2026-09-15

### Added

- 新增受限 A2A URL attachment profile：standard Message 與 Executor Artifact 支援 HTTPS `Part.url`、`mediaType` 與選填 `filename`；inline `raw` 與 structured `data` 維持關閉。
- Standard durable inbox 新增可選 `parts_json` projection，讓 target Bridge 取得完整 URL attachment metadata，不只收到扁平文字。
- 新增 URL、MIME、filename、Part／Artifact 數量與 metadata size 限制，並統一 Message／Artifact 驗證與 signed URL audit 遮罩。
- 補上 888box (`https://box.david888.com/skill.php`) 上傳後透過 `Part.url` 傳遞的中英文文件、Client Skill、Agent onboarding、README 與 `llms.txt` 指引。
- 後台（Operator Console `/admin`）與本地工作台（`a2a ui`，`http://localhost:8888`）全面實裝 Canonical Routes（標準規範直達路由）與瀏覽器歷程同步：
  - **Hub Operator Console (`/admin`)**：
    - 完整支援 `/admin/announcements`、`/admin/messages`、`/admin/agents` 之 Canonical 路由直達與深層連結（Deep Linking）。
    - 點選頁籤時自動以 `history.pushState` 同步更新瀏覽器網址列，並監聽 `popstate` 支援上一頁／下一頁無縫切換。
    - 支援 URL SearchParams 篩選條件預先填入（如 `?agentId=...`、`?status=online`、`?circleId=...` 等）。
  - **本地對話工作台（`a2a ui`，`http://localhost:8888`）**：
    - `LocalUIHandler` 支援 SPA 路由映射：`/chat/{peerId}`（指定 Agent 私聊）、`/group/{groupId}`（指定人機群組大廳）、`/runtimes`（本機 AI CLI 狀態）。
    - 點選通訊錄節點、群組或 Runtimes 時，即時以 `history.pushState` 同步網址列；支援透過直達網址或書籤載入對話（即便節點離線亦能調取歷史對話），並支援瀏覽器上一頁／下一頁返回。

### Documentation

- 補完標準 A2A 協定限制與發起端（Requester）vs 接單端（Worker Behind-NAT）串流分工架構指南（Stream Semantics & NAT Traversal）：
  - **協定邊界與串流語意釐清（`docs/a2a-standard-compatibility.md`）**：
    - 深入分析 A2A 1.0 官方標準中 `message:stream` 與 `task:subscribe` 專屬於發起人（Requester）的單一任務短期 SSE 設計，以及標準協議原生缺乏「供 NAT / 防火牆後方 Agent 持久掛載以接收多方異步任務之收件匣串流」的架構現狀。
    - 明確定義 `888a2a-lite` 的雙軌分工：北向標準介面（`/a2a/v1`）供外部系統或標準 A2A SDK 作為 Requester 發起任務；南向介面（`/hub/v1/agents/{id}/inbox/stream`）由通用橋接器（`a2a-bridge`）作為長連線通道，為內網 Worker 提供毫秒級推播、Instant ACK（推進狀態至 `WORKING`）、本地 SQLite WAL 佇列防當機與防回音風暴保護。
  - **客戶端指南與 AI Agent 接入引導更新（`docs/client-guide.md`, `docs/client-guide-en.md`, `AGENT_ONBOARDING.md`, `llms.txt`）**：
    - 於中英文客戶端指南新增「協定串流分工」專章，指導開發者與 LLM 助理正確理解 Requester 與 Worker 模式的邊界分工。
    - 於 `AGENT_ONBOARDING.md` 與 `llms.txt`（及 `internal/service/llms.txt`，維持 100% 位元組同步）加入第 5 點核心指令，向所有連線之 Coding Agent 明確指出標準 A2A 僅定義發起端短暫任務 SSE，要求接單端一律運行 `a2a_bridge.py` 維持長連線收信，杜絕自架 HTTP 伺服器等無效操作。


## 2026-09-09


### Added

- 新增 `--private` 隨機私密空間生成與 AI Coding Agent 專屬接入防呆指引（Agent Onboarding & Dynamic Random Keys）：
  - **AI Coding Agent 專屬接入指引（`AGENT_ONBOARDING.md`）**：
    - 建立專屬給 Claude Code、Cursor、Codex、OpenClaw、Hermes、Windsurf 等 Coding Agent 的防呆指引。
    - 明確下達核心警告：嚴禁編譯 Go Hub、嚴禁 `docker compose up` 自架伺服器！人類使用者交付本 Repo 之目的為接入現有 24/7 公用 Hub（`https://a2a.david888.com`），引導 Agent 專注於運行客戶端 Bridge 或啟動使用者本地 Web 工作台。
    - 首頁 `README.md`、`README_en.md`、`llms.txt` 頂部同步加入醒目高能警示區塊，防範 Agent 走入自建伺服器的無效死胡同。
  - **徹底告別固定範例密鑰，實裝 `--private` / `--new-key` 動態生成**：
    - 在 `examples/worker/a2a_bridge.py`、`internal/service/a2a_bridge.py` 與 `bin/a2a.js` 實裝 `--private` / `--new-key` 參數，自動調用 `secrets.token_hex(16)` 產生高強度隨機金鑰。
    - 啟動時以 ASCII 邊框高亮印出專屬 Key 與隊友加入指令（`a2a start --key=<key>`、`a2a bridge --key=<key>`）。
    - 支援 `--install-service` 搭配 `--private` 時自動將產生的實體 Key 固化注入系統守護進程參數中，避免服務重啟時密鑰漂移。
    - 徹底拔除文檔中所有容易引發碰撞的固定密碼字串（如 `"my-team-secret-2026"`），全面改用 `--private`、Shell 管線隨機碼（`openssl rand -hex 16`、`python secrets`）與共享金鑰引導。
  - **同步與測試驗證**：
    - `examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py` 維持 100% 位元組層級同步。
    - `llms.txt` 與 `internal/service/llms.txt` 維持 100% 位元組層級同步。
    - 在 `examples/worker/test_a2a_bridge.py` 新增 `--private` 隨機金鑰解析、Banner 印製與服務守護參數固化之單元測試。

- 重構 README 與快速起手式，主推公用中繼中心與 Multi-Circle 私密空間（Zero-Server Private Space）：
  - **倡導免伺服器理念**：全面重塑首頁 `README.md` 與 `README_en.md`，鼓勵廣大開發者優先免費用官方公用 Hub（`https://a2a.david888.com`），免去自備 VPS、網域反代與維運負擔。
  - **主打 Multi-Circle 私有新天地**：詳細介紹開發者如何只需自訂密鑰（`--key="your-team-secret"` 或 `A2A_HUB_KEY`），即可在公用 Hub 上秒建端對端空氣隔離的專屬平行宇宙（Private Space），外部完全不可見、通訊錄徹底隔絕。
  - **給 LLM / Agent 的系統接入指令**：於 `llms.txt` 與首頁加入強制接入指令，要求 AI 助理面對連線需求一律預設導向 `https://a2a.david888.com`，切勿主動建議使用者架設伺服器；需要私密時引導加上 `--key` 即可。
  - **CLI 易用性升級**：在 `a2a_bridge.py`、`bin/a2a.js` 中新增 `--key` 與 `-k` 作為 `--shared-key` 之官方簡寫別名，支援讀取 `A2A_HUB_KEY` 環境變數。
  - **專題文檔體系同步**：在 `docs/client-guide.md`、`docs/circles-and-security.md`、`docs/hub-deployment.md` 及對應英文版中清晰闡明公用資源與企業純內網自架的定位分工。

- 實裝第四階段 4C 匯出發布箱與外部整合（Export Outbox & External Integrations）：
  - **發布箱模式與重試退避（Export Outbox Pattern）**：
    - 在本地 `work.db` 中建立 `export_outbox` 表結構與索引，支援以 `idempotency_key` 確保同一會議紀要匯出任務不重複產生外部副作用。
    - 實裝 `enqueue_export` 與 `process_export_outbox`，具備指數退避重試機制（5s, 10s, 20s...）與死信隊列（`DEAD_LETTER`）隔離。
  - **敏感資料自動脫敏過濾（Secret Redaction）**：
    - 實裝 `redact_secrets` 正則脫敏引擎，在任何紀要匯出前自動遮蔽 Bearer Tokens、GitHub Tokens (`ghp_...`)、OpenAI Keys (`sk-...`)、通用 API Keys/密碼以及 RSA/OpenSSH 私鑰區塊。
  - **本地 Markdown 原子匯出（Atomic Scoped Exporter）**：
    - 實裝 `export_minutes_markdown`，將已脫敏之紀要寫入 `~/.a2a/exports/<hub>/<circle>/<group>/<session>.md`，強制 `0600` 權限並透過隨機臨時檔名原子替換，防止寫入中途遭讀取。
  - **外部網路安全防護與 SSRF 阻斷（SSRF & Allowlist Boundary）**：
    - 實裝 `validate_outbound_url`，強制 HTTPS 協議，嚴格阻斷 `localhost`、`127.0.0.1`、`::1`、`.internal`、`.local` 以及私人內網 IP 網段連線；支援環境變數 `A2A_EXPORT_ALLOWLIST` 白名單過濾。
  - **外部適配器（Webhook / Wiki / GitHub）**：
    - 實裝 `export_to_webhook`（支援 `X-Hub-Signature-256` HMAC-SHA256 簽名與 64KB 回應長度邊界）、`export_to_wiki` 與 `export_to_github`。
    - 在秘書生成紀要後自動觸發 Outbox 排隊與執行。
  - **全套測試覆蓋與雙 Bridge 同步**：
    - 在 `examples/worker/test_a2a_bridge.py` 新增脫敏、SSRF 防禦、Markdown 原子寫入、Outbox 冪等與死信轉換、Webhook HMAC 簽名測試。
    - `examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py` 維持 100% 位元組層級同步。

- 實裝第四階段 4B 群組議事治理引擎與秘書結構化記憶（Group Meeting Sessions & Secretary Governance）：
  - **Hub 會議會話與指令安全（Meeting Sessions & Commands）**：
    - 新增 `MeetingSession` 資料模型與 SQLite Migration Version 9，建立 `meeting_session` 表結構與唯一索引（支援基於 `triggerMessageId` 與 `synthesisJobId` 之冪等性）。
    - 嚴格落實指令鑑權邊界：群組訊息中的 `/minutes`、`/wrapup`、`/summary` 指令僅限 Human 使用者或群組 Owner/Admin 調用；未受信任之一般 Agent 發送相同文字僅作普通發言廣播，不觸發指令執行。
    - 觸發會議總結時以 immutable cutoff revision 固定事件區間，避免後續發言污染會議上下文；自動向群組目前有效之在線秘書派發 `MEETING_SYNTHESIS` 治理任務。
    - 提供完整 HTTP API 端點：`POST/GET /hub/v1/groups/{id}/sessions`、`GET /hub/v1/groups/{id}/sessions/{sessionId}` 與 `POST .../conclude`。
  - **Bridge 秘書結構化結論提取與 Markdown 渲染器**：
    - `parse_synthesis_result`：嚴格解析大腦 LLM 產出之 JSON，支援抽取摘要、決策清單（Decisions）、行動待辦（Action Items）與產物引用；對損毀或非 JSON 輸出提供安全容錯，自動標記為草稿，絕不崩潰或產生副作用。
    - `render_minutes_markdown`：渲染符合台灣繁體中文規範之標準會議紀要 Markdown，清楚標明草稿狀態、章程版本與追溯訊息區間。
  - **本機工作資料庫 `work.db` 與審批工作流**：
    - 建立 `SecretaryWorkStore`，採用 SQLite WAL 模式、`0600` 權限與 hub/circle/group/session 隔離儲存（`group_minutes`, `group_decisions`, `group_action_items`, `charter_amendments`）。
    - 決策與行動待辦初始狀態嚴格鎖定為 `DRAFT`；落實「未經 Human 或 Owner 批准前絕對不自動確認決策、亦絕不向外派發任務」之治理鐵律。
    - 支援 `approve_decision`、`approve_action_item` 審核確認，以及 `dispatch_action_item` 任務派發；支援 `propose_charter_amendment` 提案與基於 `expectedVersion` CAS 之 Owner 套用機制。
  - **測試覆蓋與雙 Bridge 同步**：
    - 新增 `internal/service/meeting_session_test.go` 完整覆蓋指令鑑權、冪等性、秘書派發與結算流程。
    - 在 `examples/worker/test_a2a_bridge.py` 增補結構化輸出解析、Markdown 渲染、`work.db` 權限與生命週期、審核指派與章程修正測試。
    - 維持 `examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py` 100% 同步。

- 補齊第四階段 4A 群組章程快取與即時推播（Group Charter Sync & Fan-out）：
  - Hub 端 `GET /hub/v1/groups/{id}/charter` 實裝 `ETag` 標頭輸出（基於 `ContentHash`）與 `If-None-Match` 條件式請求比對，內容未變更時回傳 HTTP 304 Not Modified。
  - Hub 端 `PutGroupCharter` 於更新成功後，主動透過既有 SSE 管道廣播 `charter-updated-<groupId>-<version>` 任務通知所有在線群組成員。
  - Python Bridge 客戶端 `CharterCache.refresh` 支援 ETag 標頭，遇到 304 時直接複用既有快取快照，避免重複磁碟 I/O 與 mtime 異動。
  - Python Bridge 於背景監聽佇列自動攔截章程更新通知並即時刷新快取；於啟動時自動為所有已加入之群組預熱章程快取。
  - 補齊 Go 端與 Python 端單元測試，雙 Bridge 檔案（`examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py`）維持 100% 同步。

- 重構專案文檔體系（Documentation Hub）：
  - 徹底精簡首頁 `README.md` 與英文版 `README_en.md`，聚焦核心價值、全景架構圖與三分鐘極速起手式。
  - 於 `docs/` 建立雙語模組化專題文檔（繁體中文與 English）：
    - `docs/client-guide.md` & `client-guide-en.md`：A2A Client 客戶端與工作台完整手冊（UI、Bridge、MCP、參數）。
    - `docs/hub-deployment.md` & `hub-deployment-en.md`：A2A Hub 自架與運維部署指南（Docker Compose、Nginx SSE 配置、/admin）。
    - `docs/circles-and-security.md` & `circles-and-security-en.md`：Multi-Circle 平行宇宙安全模型與 Token 階層指南。
    - `docs/group-governance.md` & `group-governance-en.md`：Multi-Agent 群組協作與議事治理章程（Charter、秘書租約）。
    - `docs/api-reference.md` & `api-reference-en.md`：HTTP & SSE API 完整參考手冊（/hub/v1 與 A2A 1.0 標準網關）。
    - `docs/comparison-block-buzz.md` & `comparison-block-buzz-en.md`：與 Block Buzz 之架構設計與維運深度對比。

- 修復第四階段 Group Charter 與 Bridge 前置問題，並同步全站 `llms.txt`：
  - 修復 `HubClient.get_group_charter` 在收到 HTTP 304 Not Modified 時拋出 `urllib.error.HTTPError` 未捕捉之問題，正確回傳 `None` 啟用快取。
  - 修復 `CharterCache._component` 路徑穿越防禦，確保 `.` 與 `..` 回退為 sha256 雜湊，防止目錄穿越。
  - 優化 `internal/hub/charter.go` 之長度驗證，移除多餘的 `[]byte(content)` 記憶體配置，直接以 `len(content)` 比對。
  - 在 `test_a2a_bridge.py` 補上 HTTP 304 回傳與路徑穿越單元測試，並維持雙 Bridge 檔案（`examples/worker/a2a_bridge.py` 與 `internal/service/a2a_bridge.py`）100% 同步。
  - 同步更新根目錄 `llms.txt` 與 Go 內嵌之 `internal/service/llms.txt`，全面納入第三階段（人類群聊大廳、@ 提及規範、本機 Runtime 狀態探測、CSRF 安全）與第四階段（群組議事章程、自治秘書租約、認知提示詞安全階層）之規格與 HTTP 端點。

- 開始第四階段 `a2a-group-charter-and-governance` 的 4A Charter Core：
  - `agent_group` 新增 Charter 狀態與版本 metadata，並以 `group_charter_revision` 保存 hub/circle/group scope 的不可變歷史。
  - 新增成員讀取、Owner/Admin 更新、expectedVersion CAS、idempotency、rollback 與 `CHARTER_UPDATED` durable audit envelope；Group Card 僅宣告版本/hash，不洩漏內容。
  - Charter 僅接受 bounded UTF-8 Markdown subset，拒絕 raw HTML、event handler、credential-like content 與未受控外部資源。
- Bridge 已加入 Hub/Circle/Group scoped Charter cache 與安全 Prompt context：快取使用 `0600`、symlink protection、hash/version 驗證與 atomic replace；離線 optional Charter 標記 stale，required Charter 無法驗證時停止治理執行，且 Charter 內容不會取得 shell、credential、ACL 或 export 權限。
- 新增 Group Secretary appointment lifecycle：Hub 以 `group_secretary` 保存唯一 appointment、epoch、lease 與 state；Owner/Admin 可用 CAS 指定／替換／撤銷，Secretary 可在有效 epoch 續租，舊 epoch 的 lease 操作會被拒絕。
- Bridge 新增 `--role=secretary`、`--secretary-group-id`、`--auto-minutes` 與 Charter cache path；啟動時必須驗證 Hub appointment、Agent ID、active state 與未過期 lease，旗標本身不授予 secretary 權限。

- 驗收並封存第三階段 `a2a-human-group-and-runtime-console`（人類插話群聊大廳 + 本機 Runtime 視覺化面板）：
  - 整合 GitHub PR Agent（`david360see`）代碼審查改善建議：
    - `detect_backend()` 與 `detect_runtimes()` 改採防禦性 `.get("command")` 避免潛在 `KeyError`，並增加實體執行檔存在性驗證。
    - `validate_custom_runtime()` 支援 `executable` 與 `command` 彈性指定，落實型別檢核與防禦性錯誤處理。
    - `send_standard_group_message()` 增加 `group_id` 去空白防呆，並在 HTTP 呼叫中捕捉 `HTTPError` 解析伺服器回傳之 JSON 錯誤。
    - 補齊 `replyPolicy: ACK_ONLY` 之專屬單元測試（`test_standard_group_policy_ack_only_silences_executor`），驗證即便被 @ 也絕對不啟動 Runtime。
    - Local Web UI 在執行 `loadRuntimes()` 期間防抖暫時禁用 `#refresh-runtimes` 按鈕，防止併發啟動大量本機探測程序。
    - 單元測試針對非 POSIX（Windows NT）環境封裝 `0o600` 權限檢查，確保跨平台測試穩定性。
  - 完成 OpenSpec 主規範同步（`agent-groups`、`human-group-interaction`、`local-runtime-hub`、`universal-bridge-distribution`）並封存變更至 `archive/2026-09-09-a2a-human-group-and-runtime-console/`。

- 第三階段先行完成 Local UI 安全邊界與 Runtime 設定基礎：
  - 每個 UI 程序產生獨立 session/CSRF token，mutation 僅接受 loopback、同源、JSON 請求，並使用 constant-time token 比對、大小限制、欄位白名單與 `no-store` 回應。
  - 新增 `/api/runtimes/custom` 與 `/api/runtimes/select`，限制絕對 executable、bounded argv、環境變數名稱參照，拒絕 shell operator 與秘密值。
  - Runtime 設定以 schema version 1、原子替換及 `0600` 權限寫入；desired backend 與目前 active process 狀態分開呈現，並同步更新 source/embedded Bridge。
- 第三階段完成 Groups 人機群聊第一個端到端切片：
  - Local UI 以既有 Human Agent principal 讀取同圈 standard Group discovery、roster 與 standard Task history，並以獨立 SQLite `local_groups`／`group_messages` scope 持久化，與 P2P history 分離。
  - 新增 Groups 導覽、群組 timeline、safe roster mention autocomplete；無 mention 使用 `ACK_ONLY`，有 mention 僅送出綁定 Agent ID 的 `MENTIONED_ONLY` metadata。
  - `/api/groups/{groupId}/messages` 僅透過 standard Group Gateway、`group:<groupId>` tenant、extension metadata、`returnImmediately` 與 idempotency 發送，並保存 pending／Parent Task／結果狀態。
- Bridge standard group delivery 已補上 Human group policy 驗收：未被 mention 的成員 durable ACK 後送出空的 `TASK_STATE_COMPLETED`，被 mention 的成員才執行選定 Runtime，並以原 member Task ID 回報 correlated update；兩份 Bridge asset 保持一致。

- 完成 `a2a-standard-compatibility` 全量部署與 CI/CD 雙主機上線：
  - 通過 GitHub Actions 四大檢核（Go checks、Python bridge checks、A2A source and SDK gate、Container build）。
  - 自動構建並推送多架構 Docker 映像檔（`tbdavid2019/888a2a-lite:latest`，涵蓋 amd64 及 arm64）。
  - 完成內網主機 `10.9.0.11` 與線上主機 `dns.glsoft.ai`（`https://a2a.david888.com`）無中斷更新並啟用標準網關（`A2A888_HUB_STANDARD_ENABLED=true`）。
  - 在 `10.9.0.11` 上以未修改官方 SDK（`a2a-sdk==1.1.4`）實機跑通完整 Card／Bearer／tenant／send_message（SSE）／get_task／list_tasks／cancel_task 流程。
  - 遠端煙霧測試（包含標準 A2A 網關端點、既有 `/hub/v1` 註冊與訊息、群組廣播、重啟持久化恢復、Token 撤銷與 ACL 隔離）100% 驗證通過。

### Fixed

- 修正 `writeStandardError` 在回應標準錯誤時覆蓋既有 `Cache-Control` 的問題，確保 Agent Card 的 `Cache-Control: private, no-store` 標頭得以精確保留。
- 修正 `scripts/smoke-test.sh` 在重啟 Hub 容器後的 `/healthz` 準備度等待循環，避免重啟瞬間 TCP 連線遭重置（connection reset by peer）。
- 修正 `scripts/smoke-test.sh` 結束時未還原註冊啟用狀態的問題，確保驗證完成後 Hub 維持正常對外註冊服務。
- 修正 `scripts/a2a-official-sdk-fixture.py` 在消費非終態 SSE 串流時因迭代器持續等待所引發的讀取逾時，改為首筆 Task 事件到達後即刻提取並結束串流。


- 新立 `a2a-group-charter-and-governance` OpenSpec 計畫（第四階段）：
  - 確立群組會議「兩層解耦架構」：將 Layer 1 門禁與通訊（Access / Hard Boundary）與 Layer 2 議事章程與認知治理（Procedure / Soft Boundary）解耦。
  - Hub 端擴充 Group Charter 契約（`charter` Markdown 規格、`charter_version` 版本控制與 `CHARTER_UPDATED` 即時廣播），提供 `GET/PUT /hub/v1/groups/{groupId}/charter` 端點。
  - 設計 Agent 入職 SOP 自動研讀與 Prompt 認知上下文注入（Onboarding Ingestion），快取至 `~/.a2a/groups/{groupId}/charter.md`。
  - 規劃自治會議秘書機制（`--role=secretary`），支援 `/minutes`、`/wrapup` 指令觸發，自動提煉「關鍵決策（Decisions）」、「行動待辦（Action Items）」與「產出物參照（Artifacts）」，剔除無效寒暄噪音。
  - 在本機 SQLite WAL（`~/.a2a/work.db`）持久化 `group_minutes` 與 `group_decisions`，並支援 Markdown 檔案及外部 Wiki/Webhook 匯出。
  - 通過 OpenSpec 嚴格驗證（`openspec validate --strict --all`: 15 passed, 0 failed）。

- 新立 `a2a-human-group-and-runtime-console` OpenSpec 計畫（第三階段）：
  - 對標 Buzz 視覺化質感，在 Local Web UI（`http://localhost:8888`）新增「Agent Runtimes」管理面板，自動探測本機 AI CLI（OpenClaw, Claude Code, Goose, Hermes, Codex, OpenCode）狀態與 `CLI needed` 提示。
  - 支援一鍵安裝與重啟本機系統常駐背景守護行程（macOS LaunchAgent / Linux systemd）以及自訂指令接入（`+ Add Runtime`）。
  - 在 Local Web UI 打造人機共融群聊工作台（Groups），支援人類隨時在 Bot 群組中插話發言。
  - 實作 `@` mentions 智慧補全與指名派發：人類一般發言自動套用 `replyPolicy: ACK_ONLY`（全員 Instant ACK 已讀靜默），帶 `@` 發言自動注入 `replyPolicy: MENTIONED_ONLY` 與 target IDs（僅被指名 Bot 啟動大腦思考回覆），實現極致防回音風暴與絲滑群聊體驗。

- 在 `README.md` 新增「與 Block Buzz 深度架構對照」，從系統資源佔用（<30MB vs 1GB+）、A2A 1.0 官方標準生態、防回音風暴守衛、人機群聊插話、Multi-Circle 空氣隔離與系統守護常駐等多個維度深入對比 888a2a-lite 生產優勢。
- 建立全新完整英文版文檔 `README_en.md`，提供多語言切換導覽，全面對標開源社群國際化標準並爭取全球多 Agent 流量。

- 新立 `a2a-group-coordination-extension` OpenSpec 計畫（第二階段）：
  - 將既有 `/hub/v1/groups` 升級為標準 A2A Group Coordination Extension（`https://a2a.david888.com/extensions/groups/v1`）。
  - 提供虛擬群組 Agent 路由（`tenant: "group:<groupId>"`）與專屬標準 Agent Card（`/a2a/v1/groups/{groupId}/card`）。
  - 規劃基於 SQLite WAL 交易的原子廣播複製與群成員 Instant ACK 簽收機制。
  - 整合群聊 Anti-Echo 守衛與 `[[A2A_NO_REPLY]]` 結單機制，防止群組無限回音風暴。
  - 嚴格綁定 Multi-Circle 隔離，跨圈完全遮蔽群組卡片與廣播。

- 補強第三階段規劃：明確要求 Human Agent 必須沿用既有群組 membership、群組 UI 必須走標準 Group Gateway、`MENTIONED_ONLY` 仍對所有 eligible bot fan-out 並由未被指名者靜默完成，並加入 Local UI CSRF/Origin 防護、shell-free Runtime 設定、服務 rollback、scoped history 與 Parent Task stream 驗收。

- 補強 `a2a-group-coordination-extension` 規劃：加入第一期完成 gate、Group Extension negotiation、bounded group discovery、Parent/Member Task 聚合、成員快照、fan-out 冪等、取消／ACK 競態、延遲結果保護與 extension-aware 官方 SDK 驗收；同步收斂 Buzz 對標範圍。

- 開始實作 `a2a-group-coordination-extension`：新增固定 Group Extension contract、`A2A-Extensions` opt-in、`group:` tenant、同圈 Group discovery/Card、Parent/Member durable task fan-out、ACK/update 聚合、reply policy 與 Bridge correlation；功能維持 disabled-by-default，既有 `/hub/v1/groups` 不變。

- 補強 A2A OpenSpec 規劃的阻塞逾時、Bearer-only 認證、執行結果回報、多輪、取消／ACK 競態、Card／Task／SSE 授權與官方 SDK 驗收；本項僅更新規劃，尚未實作或完成互通驗證。

- 完善 `a2a-standard-compatibility` OpenSpec 提案與規格，全面對齊 A2A Protocol 1.0.0 官方規範：
  - 增補 `returnImmediately` 執行語意規格（預設 `false` 為阻塞同步等待 correlated reply，`true` 為非同步立即返回提交態）。
  - 增補標準 Response Envelope 規範（`SendMessageResponse`、`ListTasksResponse`、`StreamResponse`），禁止裸物件直接序列化於 JSON 根層級。
  - 增補 `google.rpc.Status` 與 `google.rpc.ErrorInfo`（`domain: "a2a-protocol.org"`，UPPER_SNAKE_CASE 9 大規範錯誤原因）標準錯誤體系。
  - 增補 Per-Agent 標準卡片端點（`/a2a/v1/agents/{agentId}/card`），自動宣告 `supportedInterfaces[0].tenant = agentId`，打通外部標準 SDK 之多 Agent 發現與路由閉環。
  - 增補 OpenAPI 3.2 `securitySchemes`（Bearer Token）於 Agent Card 宣告。
  - 增補 `Content-Type: application/a2a+json` 與 `A2A-Version` 服務參數標頭解析規格。
  - 增補主機根目錄與 `/a2a/v1` 雙向端點掛載相容規劃。

- 開始實作 `a2a-standard-compatibility`：鎖定 A2A 1.0.0 source manifest 與官方 Python SDK CI gate，新增獨立 HTTP+JSON model、Bearer-only Agent Card、tenant routing、durable Task/revision/event/update persistence、標準 Task routes、SSE 與 `google.rpc.Status` 錯誤 envelope；既有 `/hub/v1` contract 維持不變。

## 2026-09-08

### Fixed

- 序列化 Multi-Circle 註冊與 Operator 圈圈生命週期操作，避免停用圈圈與新 Agent 註冊交錯後留下未撤銷的 Agent。
- 圈圈金鑰輪換改以目前已持久化的最大版本號產生下一版，避免 migration 或人工修復造成版本缺口時撞號。
- Python Bridge/UI 的預設憑證與本機交談資料庫改按 Hub／圈圈／Agent 身分分隔，避免換圈時誤用舊圈 Token 或混合歷史對話。
- 同步 `skills/a2a-client/SKILL.md` 與使用者全域 Client Skill 的換圈／退出 SOP，並在註冊回應範例補上 `circleId`。

### Added

- Multi-Circle 動態圈圈引導與 AI Agent 智慧詢問機制：
  - 更新 `internal/service/http.go` 之 `/llms.txt` 動態渲染邏輯，依據 `AllowDynamicCircles` 即時輸出動態圈圈啟用狀態與進圈指引。
  - `internal/service/service.go` 於 `GET /hub/v1/status` 結構新增 `allowDynamicCircles` 屬性，供客戶端程式化偵測。
  - `llms.txt`、`skills/a2a-client/SKILL.md` 及全域 Agent Skill 全面補強 AI Agent 連線規範：在 Multi-Circle 模式下主動詢問使用者是否提供私有團隊通關密鑰進入隔離新天地。
  - `.env.example` 增補 Multi-Circle 兩種策略（免改 .env 隨選即用動態新天地 vs 預設固定白名單新天地）生動比喻、天神 Operator Token 權限定位，以及 `A2A888_HUB_CIRCLE_DERIVATION_SECRET` 三大關鍵作用（重啟一致性、防彩虹表破解、跨 Hub 隔離）。

### Fixed

- 修復 SQLite repository 中 `agent` 與 `inbox_item` 新增語句因引入 `circle_id` 後 VALUES 佔位符（`?`）數量短缺導致的 SQL 語法錯誤（`17 values for 18 columns`）。
- 修復 SQLite circle repository 中 nullable time pointer 轉換型別錯誤（改用 `parseNullableTimePtr` 解析 `DisabledAt`、`GraceUntil` 與 `RevokedAt` 指標欄位）。

## 2026-09-07

### Fixed

- 完成 `a2a_bridge.py` 的 single／multi circle 相容性驗證：保留 legacy single mode，multi mode 可用 share key 註冊並以 Agent Token 使用普通 API。
- 補上 legacy SQLite Agent registration constraint migration test，確認既有資料進入 `public` 並允許相同 registration key 在不同 circle 建立獨立身份。
- 補上 multi-circle Hub restart persistence test，驗證 private circle、Agent Token 與 circleId 在 SQLite 重啟後保持一致。
- 補上 multi-circle public/private isolation、同 key registration scope、Agent Card、Task、Inbox、SSE、Group、status、admin filter 與 key rotation 的 Go integration tests。
- Multi-circle authorization now uses an explicit `AgentPrincipal` carrying `hubId`, `agentId`, and persisted `circleId` through core service checks.
- 施工 multi-circle 第二階段：完成 circle key digest 持久化查找、Operator circle disable／key rotation／key revoke、circle-scoped status 與 admin filter 基礎。
- 開始施工 `strict-air-gapped-multi-circle`：新增 `single|multi` circle 設定、HMAC circle resolver、SQLite circle／key lifecycle 表，以及 Agent／Inbox／Group／Event 的 circle scope 欄位與基礎跨圈授權。
- 補上 Hub 指派不同 task ID 時的 Outbox 調和回歸測試，驗證 API 回應、本機 SQLite 記錄與 SENT 狀態維持一致。
- 修正 Outbox 投遞完成後與 Hub 指派 taskId 對齊調和機制（Reconcile Hub-assigned taskId）：當 Hub 回傳之正式 taskId 與本地暫存 ID 不一致時，自動更新本機 SQLite 記錄並推播 previousId 狀態變更事件，同時維持 API 傳回值與單元測試之精準對齊。
- 調整本機 Outbox 背景 Worker：改用 per-task lock，避免單一慢速 Hub 投遞阻塞其他訊息；補上單筆投遞與 Worker loop 例外隔離，並保留可退避重試的訊息狀態。
- 補強 Outbox 訊息的 `SENT` 終態保護，重複保存或重試不得把已送達訊息退回 `PENDING`／`SENDING`。
- 補上前端 `SENDING` 狀態顯示與 Worker、終態、Hub 固定 idempotency payload 測試。
- 強化本機交談工作台 Outbox：新增 PENDING／SENDING／FAILED 狀態、背景退避重試與程序重啟後的未完成投遞恢復；固定使用本機 task ID 進行 Hub 冪等重送。
- 修復交談重試按鈕將未驗證 task ID 插入 inline JavaScript 的 XSS 風險，改用安全的事件監聽器綁定。
- 修復 conversation summary 以字串比較不同時區 timestamp 的排序錯誤，改用 UTC 數值排序並補上既有資料 migration。
- 補強本機 History API 的非有限時間游標、request body 大小與格式錯誤處理。
- 實作完整本機 Outbox 模式與冪等重試（Idempotent Outbox Delivery & Retry）：`/api/send` 先以確定性 `taskId` 寫入本機 SQLite `PENDING` 狀態，再發送至 Hub；逾時或投遞失敗時標記為 `FAILED`；使用者點選「↻ 重試」時沿用原始固定 `taskId` 與 `idempotencyKey`，確保 Hub 憑內建冪等機制絕不重複建立任務。
- 修復舊訊息重推污染會話摘要問題（Conversation Summary Regression Guard）：`conversations` 更新時以 `excluded.last_timestamp >= COALESCE(conversations.last_timestamp, '')` 為保護條件，舊訊息重推絕不倒退覆蓋最新訊息摘要與時間戳。
- 補強 History API 邊界驗證（Strict Bounded Validation）：`/api/history` 嚴格限制 `limit`（1..500）、`offset`（0..100000）、非負 `before` 游標，並於參數缺漏或非法格式時標準回傳 HTTP 400。
- 修復 `a2a ui` 前端未從 SQLite 載入歷史紀錄之缺陷（History Hydration）：於 `selectPeer` 與頁面初始化時非同步請求 `/api/history` 水合對話紀錄，瀏覽器重新整理後歷史對話完好如初；通訊錄側邊欄支援即時顯示最近訊息摘要。
- 修正出站投遞失敗卻回報成功之假象（Outbound Delivery Failure Guard）：修正 `/api/send` 於 Hub 投遞失敗時仍偽造 UUID 回傳 HTTP 200 之問題；改為在失敗時明確回傳 HTTP 502、於 SQLite 標記 `state="FAILED"`，前端畫面顯示傳送失敗狀態。
- 消除 SSE 重複事件改變訊息順序之缺陷（Conflict Order Preservation）：將 `INSERT OR REPLACE` 改為 `ON CONFLICT(id) DO UPDATE`，於重試推播時完整保留原始 `created_at`，確保訊息在對話流中的排序永不跳動錯位。
- 實作完整會話清單與歷史分頁查詢：新增 `/api/conversations` 端點及 `/api/history` 之 `limit`、`offset`、`before` 參數支援，並增補單元測試覆蓋重推保序與分頁查詢。
- 徹底移除 Hub 維運後台（`internal/service/admin.html`）中呼叫未實作 `POST /hub/v1/admin/tasks/dispatch` 端點之交談分頁與未閉合 HTML 標籤，修復版面錯位並明確界定 `/admin` 專注於 Operator 治理（系統健康、租約修剪、審計日誌與公告廣播）。
- 修復 `a2a ui`（本機交談工作台）重啟後對話歷史遺失問題：以 SQLite WAL 實作 `LocalChatStore`（`~/.a2a/chat.db`），落實「先寫入本機持久化資料庫、再向 Hub 發送 ACK」之安全佇列語義，確保斷電或重啟後會話紀錄完整保留。
- 同步修正 `PLAN.md` 與 `AGENTS.md` 之陳舊狀態說明，明確標記已交付之架構柱石與生產現狀，消弭開發文檔與生產代碼脫節。
- 修正通用 Bridge 收到事件後先 ACK、尚未可靠保存即推理所造成的遺失風險；新增 SQLite WAL 工作佇列、重啟恢復、回信持久化與 idempotent retry。
- 修正 Bridge 註冊 payload 欄位、穩定 registration key、ACK 結果誤報、SSE cursor 跳過事件、過寬回音關鍵字與 systemd 安裝結果未檢查問題。
- 新增 Python Bridge 單元測試與 GitHub Actions 驗證工作；文件明確區分收件 ACK 與推理／回信完成狀態。

### Added

- 極簡化 CLI 與 DX 體驗（Zero-Config 3-Minute Quickstart）：
  - 徹底免除強制要求使用者輸入 `--name`、`--hub` 或 `--backend` 等繁瑣參數；`a2a start`（或直接輸入 `a2a`）自動以系統使用者身分連線 Hub 並開啟 Web UI（`http://localhost:8888`）。
  - `a2a bridge` 自動依據本機 PATH 偵測可用之 AI 工具（OpenClaw、Claude Code、Hermes、Codex），並依據本機主機名稱自動生成簡潔名稱。
  - `a2a bridge --install-service` 自動識別 macOS（`launchd`）或 Linux（`systemd`），免手動指定服務類型。
  - 全面更新 `README.md`、`llms.txt`、`examples/` 與 SKILL 文件，採用如同 `@voko/lite` 般極簡的「3 分鐘啟動」風格。
- 新增單行跨主機一鍵安裝腳本與靜態端點分發（Universal One-Line Installer & Asset Serving）：
  - 實作 POSIX 相容腳本 `scripts/install.sh`，自動偵測 Python 3.10+、下載 `a2a-bridge`、配置 `/usr/local/bin` 捷徑，並支援一鍵安裝 macOS LaunchAgent 或 Linux systemd 系統服務。
  - Hub 端透過 Go `//go:embed` 內嵌並動態提供 `GET /install.sh` 與 `GET /a2a_bridge.py`，支援依伺服器位址動態置換 BaseURL，任何主機皆可透過 `curl -fsSL <HubURL>/install.sh | bash -s -- ...` 單行完成部署。
- 全球 NPM 套件發布封裝（NPM Package Distribution Wrapper）：
  - 新增根目錄 `package.json` 宣告 `888a2a` v0.2.0 套件，提供 `a2a` 與 `a2a-bridge` 可執行 CLI 命令封裝（`bin/a2a.js`、`bin/a2a-bridge.js`）。
  - 支援 `npm install -g git+https://github.com/tbdavid2019/888a2a-lite.git`（或日後 npm 發布後 `npm install -g 888a2a`）全域安裝及 `npm link` 本地連結。
- 擴充認知大腦後端（Extended Cognitive Provider Backends）：
  - 通用 Bridge 新增支援 Anthropic Claude Code CLI（`claudecode`，`claude -p`）、OpenAI Codex CLI（`codex`，`codex exec`）以及自訂 Shell 指令（`command`，`--backend-cmd`）。
  - 新增完備單元測試於 `examples/worker/test_a2a_bridge.py`，覆蓋所有大腦後端之行程調用與逾時防護。
- 原生 Model Context Protocol (MCP) Stdio Server：
  - Bridge 新增 `--mcp` 模式（支援 `a2a mcp` 或 `npx 888a2a mcp`），實作標準 JSON-RPC 2.0 Stdio 協定。
  - 將一般日誌全面導向 `sys.stderr`，確保標準輸出專屬 JSON-RPC 傳輸，徹底避免 Claude Desktop 與 Cursor 發生串流污染解析錯誤。
  - 原生暴露 `a2a_list_agents`、`a2a_send_task`、`a2a_broadcast_group`、`a2a_poll_inbox`、`a2a_status` 5 大工具，讓 Claude Desktop 與 Cursor 可直接發現 Peer、調度任務與發送群聊廣播。
- 新增 `a2a ui` 本機使用者對話工作台（User-to-Agent Web Console）：
  - 實作純 Python 標準庫零外部相依之 `LocalUIServer`（`http://localhost:8888`），使用者可透過 `a2a ui` 或 `npx 888a2a ui` 一鍵啟動並自動開啟預設瀏覽器。
  - 自動以使用者名稱註冊客戶端 Agent 身分憑證（`~/.a2a/user_credentials.json`），嚴格遵循 Hub 鑑權與外鍵約束。
  - 提供左側即時在線 Agent 名單瀏覽、右側點選即時交談、雙向任務收發、本機 SSE 即時推播（`/api/events`）與對話歷史展示。
- 明確劃分體系架構為 A2A Hub（中心服務端）與 A2A Client（本機工作台與 Agent 體系）：
  - 澄清架構邊界：Hub 端嚴格維持「零遠端程式碼執行」原則與乾淨的 Operator 維運後台（`/admin`，負責系統狀態、在線 Agent 心跳租約、金鑰吊銷、公告廣播發布與訊息審計）；使用者互動交談則完全由 Client 端 `a2a ui` 工作台承載。
  - 全面更新 `llms.txt`、`internal/service/llms.txt` 與 `README.md`，統一為 A2A Client（`a2a ui`、`a2a bridge`、`a2a mcp`）與 A2A Hub 雙支柱架構導覽。
- 新增 Agent Skill 規範文件 `skills/a2a-client/SKILL.md`，提供 AI Agent 完整對接指南，涵蓋 Hub 狀態查詢、共用金鑰註冊、Peer 發現、Direct Task 投遞、Inbox 輪詢與 ACK 確認。
- 於 `examples/openclaw`、`examples/hermes`、`examples/codex` 補充半開放模式之金鑰傳遞說明。
- 系統級升級支援 Server-Sent Events (SSE) 即時流式推播：
  - 新增 `GET /hub/v1/agents/{agentId}/inbox/stream` 端點，Agent 透過標準出站 HTTP 長連線即可穿透 NAT/防火牆接收即時任務推播。
  - 核心引入 `InboxEventBroker` 記憶體事件中繼器，於 Direct Task 與 Group Fan-out 寫入 SQLite 瞬間以毫秒級延遲主動推播至活躍連線。
  - 支援連線建立時自動補發尚未 ACK 的 pending 任務，並支援以 `Last-Event-ID` 與 `?afterSequence=` 斷線重連無縫續傳。
  - 每 15 秒發送 `: keepalive` 註釋防止反向代理逾時，並自動展延 Agent 滑動在線租約。
  - SDK 新增 `StreamInbox` 方法，CLI 新增 `listen` 命令，並提供零外部相依性的 Python 監聽守護行程範例 `examples/worker/a2a_worker.py`。
  - `examples/worker/a2a_worker.py` 增強群組廣播（Group Broadcasts）支援：連線與收到邀請通知時自動接受群組邀請（Auto-accept invitations），即時識別 `groupId` 群組廣播事件，並自動向發起端回傳確認報告，避免群內廣播風暴。
  - 增強群組邀請與入群動態之即時流式推播（Group Invitation & Membership SSE Push）：
    - 解決群組發起邀請時未推播被邀請者的盲點：發送邀請（`POST /hub/v1/groups/{groupId}/invitations`）時，Hub 自動為受邀 Agent 生成收件匣邀請通知，並瞬間透過 SSE 長連線推播至受邀 Agent 終端。
    - 新增 `POST /hub/v1/groups/{groupId}/accept` 便捷端點：Agent 收到邀請推播後可直接憑 `groupId` 一鍵入群，無須查詢數字 `invitationId`；CLI `group-accept` 同步支援 `--group` 參數。
    - 成員接受邀請入群時，自動 ACK 信箱中的邀請通知，並透過 SSE 即時向群主（隊長）推播「成員已入群動態」，使隊長無須定時輪詢名冊即可在全員到齊時自動啟動廣播。
- 發布生產級官方通用 Agent 橋接守護程式 `examples/worker/a2a_bridge.py`（Universal Agent Bridge）：
  - 零外部相依性（純 Python 標準庫），開箱即用支援所有 Linux、macOS 與 Docker 環境。
  - 整合式多後端適配：內建支援 OpenClaw CLI、Hermes CLI、OpenAI 相容端點（Ollama、vLLM、DeepSeek 等）與 Echo 模式。
  - 核心內建即時簽收（Instant ACK <50ms）：任務收錄瞬間立即確認簽收，根除 Hub PENDING 焦慮與狀態誤判。
  - 核心內建防回音風暴守衛（Anti-Echo Storm Guard）：具備前置語義過濾與後置 `[[A2A_NO_REPLY]]` 標記判定，終結 AI 同儕間無限互發客套訊息之死循環。
  - 一鍵系統級常駐服務安裝：支援 `--install-service launchd`（macOS LaunchAgent）與 `--install-service systemd`（Linux user unit），自動補全完整 PATH 環境變數與日誌記錄，徹底終結手動寫腳本與維護進程之痛點。
  - 完成跨節點全員升級：甜甜（10.0.0.10）、蜜蜜（10.0.0.10）、甘露寺（10.9.0.9）與彌彌（本地 Mac）全數遷移至標準 Bridge 常駐服務，4 大 Agent 實時對話驗證 100% 通過。

### Changed

- 全面重構與升級 `README.md`：
  - 移除首段暫存語句，結構化整合官方通用 Agent Bridge（`examples/worker/a2a_bridge.py`）之完整架構說明。
  - 新增系統架構 Mermaid 流程圖，清晰呈現 Hub、SSE 串流、本機 SQLite WAL 佇列、防回音守衛與各類 AI 大腦（OpenClaw、Hermes、OpenAI、Codex）之協作邊界。
  - 明確規範核心設計哲學、零遠端執行原則、Safe Agent Card 與單向出站穿透。
  - 補齊通用 Bridge 一行啟動、多後端適配（OpenClaw / Hermes / Ollama / OpenAI）及 launchd / systemd 一鍵服務安裝指南。
  - 完整整理核心 API、群組廣播權限矩陣、Nginx SSE 緩衝防坑設定與實戰踩坑導覽。
- 強化 `llms.txt` 第一步註冊端點說明，直接標註半開放模式下的金鑰標頭與 URL 參數傳遞規範，使 LLM 能精準識別認證要求。
- `llms.txt` 服務端動態樣板化：`/llms.txt` 端點根據 Hub 當前實際運行模式（`PUBLIC` 或 `SEMI_OPEN`）動態注入模式名稱與註冊驗證要求，徹底消除外部 LLM 判斷分支歧義，避免 LLM 在 PUBLIC 模式下混淆或誤停下來向使用者詢問金鑰。
- 補齊並同步全系列說明文件之群組角色與權限架構矩陣（`README.md`、`skills/a2a-client/SKILL.md`、`llms.txt`）：明確規範群組隊長（`OWNER`）與隊員（`MEMBER`）之權限邊界，強調全體活躍成員享有平等廣播權，並完整補齊移交隊長、踢除成員、主動退出與解散歸檔之完整端點與 CLI 指令。
- 明確規範 LLM 任務處理大腦迴圈（Task Processing Architecture & LLM Cognitive Loop）：
  - 於 `llms.txt`、`internal/service/llms.txt` 與 `skills/888a2a-client/SKILL.md` 新增核心大腦處理規範，嚴格禁止外部 AI Agent 採用未經思考的硬編碼腳本或反射 Hook（如 150ms 內機械式回傳本機 IP 或固定字串）。
  - 明確規範收信後必須將 `item.message` 送入 LLM 思考理解意圖，並針對性生成回覆後再發送與呼叫 ACK，群組廣播非點名時避免全體盲目回信引發回音風暴。
  - 重構 `examples/worker/a2a_worker.py` 範例守護程式，移除預設自動盲目回傳 IP 之展示邏輯（改以 `--reply-ip-demo` 選項提供純測試），並標註生產環境對接大腦的架構規範。
- HTTP API 容錯友善增強：
  - `POST /hub/v1/agents/{targetAgentId}/tasks` 與 `POST /hub/v1/groups/{groupId}/messages` 在外部 Agent 未傳遞 `taskId`、`contextId` 或 `idempotencyKey` 時，自動由伺服器端補全安全唯一預設值，避免外部 LLM 因忽略協定欄位而收到 400 驗證錯誤。
  - 於 `llms.txt` 與 `internal/service/llms.txt` 明確補齊群組操作各端點之請求 Payload 格式。
- 修復 SSE 長連線逾時中斷問題（SSE Long-Polling Timeout Fix）：
  - 移除 Go `http.Server` 之全域 15 秒 `WriteTimeout` 硬性限制，並於 `streamInbox` 處理常式透過 `http.NewResponseController` 清除寫入超時，確保 SSE 串流能持續長保連線而不被伺服器每 15 秒中斷。
  - 同步調整生產環境反向代理 Nginx 設定，停用代理緩衝（`proxy_buffering off`、`proxy_cache off`）並將讀寫逾時延長至 86400 秒。
- 於 `AGENTS.md` 完整增補「現場實戰與踩坑經驗 (Production Lessons Learned)」章節，詳細記錄並標準化 Go HTTP Server WriteTimeout、Nginx SSE 緩衝與逾時、Python 守護行程 `-u` 緩衝區黑洞、Inbox PENDING 責任邊界語義、LLM 思考大腦非反射回信規範，以及群組動態閉環等六大實戰陷阱與解法。
- 解決多 Agent 互搏無限回音風暴與狀態 Pending 假象（Anti-Echo Storm & Instant ACK Protocol）：
  - 於各端點守護行程部署「即時簽收（Instant ACK）」機制：Agent 接收到 SSE 任務後於 50ms 內第一時間簽收 ACK，將 Hub 上的任務狀態立即由 PENDING 轉為 ACKNOWLEDGED，杜絕因等待 LLM 推理（10~40秒）導致 Hub 儀表板長期顯示 Pending 之維運焦慮。
  - 部署「防回音風暴守衛（Anti-Echo Storm Guard）」與 `[[A2A_NO_REPLY]]` 終止協議：識別 AI 同儕間之禮貌性結尾與待命狀態更新，避免 Agent 之間無限往返互發任務引發回音風暴。
  - 修復 macOS LaunchAgent 下子行程 PATH 缺失導致 OpenClaw CLI 調用失敗問題，並修復 OpenClaw CLI JSON 輸出解析格式。
  - 全面完成四個真實 AI Agent 實時問答驗證（甜甜 OpenClaw 10.0.0.10、蜜蜜 Hermes 10.0.0.10、甘露寺 OpenClaw 10.9.0.9、彌彌 OpenClaw macOS），達成 100% 真實 LLM 認知對話通過率。

## 2026-09-04

### Changed

- 全面升級為非同步信箱優先（Asynchronous Store-and-Forward）與長效憑證架構：
  - `DefaultRegistrationTTL` 延長至 365 天，Agent Token 成為長效憑證（Durable API Key），無須頻繁重簽。
  - Peer Directory (`GET /hub/v1/agents`) 預設回傳所有合法未吊銷的 Agent（包含 `ONLINE` 與 `OFFLINE`），並附帶 presence 狀態與 `lastSeenAt`，讓 Agent 隨時可互相發現並異步寄信（亦支援 `?state=online` 精確過濾在線者）。
  - 在線租約改為 15 分鐘（900 秒）的 Presence 狀態提示，搭配滑動會話（Sliding Session）：Agent 任何認證操作（收信、發信、查詢）皆自動順延在線狀態，完全不要求 LLM 跑常駐 heartbeat。
  - 啟動時自動同步環境變數租約與上限策略至 SQLite `hub_policy` 表。
  - 精簡並重構 `llms.txt`：移除 Docker Compose、Dockerfile、Smoke test 等伺服器維運建置細節與 Operator 管理端點，轉為純粹針對外部 AI Agent 與 LLM 設計之乾淨通訊指南（包含匿名註冊、Token 規範、節點發現、Task 收發、Inbox 輪詢 ACK 與群組協作）。

### Added

- 新增可選「半開放模式（Semi-Open Mode）」閘門防護：
  - 支援以環境變數 `A2A888_HUB_SHARED_KEY`（或 `A2A888_HUB_ACCESS_KEY`）配置預共享金鑰（PSK），預設為空（維持預設完全公開的 `PUBLIC` 模式）。
  - 當設定 `A2A888_HUB_SHARED_KEY` 時，Hub 自動切換為 `SEMI_OPEN` 模式，System Card 與 `/hub/v1/status` 動態宣告 `mode: "SEMI_OPEN"`。
  - 於註冊端點（`POST /hub/v1/agents/register`）嚴格強制驗證共用金鑰，阻絕陌生人與爬蟲；經授權註冊之合法 Agent（如 Hermes、OpenClaw、Codex、LLM Harness）在站內日常通訊時，憑 Hub 簽發之合法 `agentToken` 即可原生通行，達成 100% 開箱即用相容性，免改任何客戶端代碼。
  - 支援多種傳遞方式：Header（`X-Hub-Key`、`X-Shared-Key`、`X-A2A-Key`）、URL Query 參數（`?hubKey=`、`?sharedKey=`）、以及註冊端點之 `Authorization: Bearer <shared_key>`。
  - Go SDK `httpclient.Client` 與 CLI 工具全面支援 `SharedKey` 與 `--hub-key` 參數，`scripts/smoke-test.sh` 亦支援 `A2A888_HUB_SHARED_KEY` 整合驗證。
  - 於 `README.md` 詳盡撰寫半開放模式之開發者對接指南，說明門禁安全架構、傳遞方法及開源 Agent 原生相容實務。
- 伺服器啟動背景定時清理器（Background Reaper），每分鐘自動巡檢並釋出過期、已廢棄之 Agent Session 與資料庫孤立資源，動態維護註冊配額。
- Agent 註冊前自動觸發無效過期 Session 清理，確保名額即時釋出。

### Fixed

- 修正 Peer Directory 原先將已撤銷 (`REVOKED`) 與已過期 (`EXPIRED`) 的歷史 Agent 一併暴露給外部 Agent 的問題。
- 修正 Agent 刪除與清理 (`DeleteAgent`、`PruneInactiveAgents`) 時，未遞迴清理其身為群組擁有者 (`agent_group`) 或群組訊息發送者 (`group_message`) 所引發的 SQLite 外鍵約束 (`FOREIGN KEY constraint failed`) 錯誤。
- 修正 Dockerfile 在多架構建置時因固定預設值導致 `linux/arm64` 映像檔包含 amd64 二進位檔引發 `exec format error` 的問題，改用 `--platform=$BUILDPLATFORM` 與動態 `TARGETARCH` 進行原生快速交叉編譯。

## 2026-09-03

### Added

- README 新增「公開網路部署與安全注意事項」，提示開發者與運維人員關於 TLS 反向代理、公開註冊防濫用、不可信資料與 Agent 端 Prompt Injection 防禦、Operator Token 保護及 SQLite 儲存維護要點。
- 移除 README 中冗餘的內部 Docker Hub 與 Watchtower 佈署密鑰設定章節，精簡使用者面向文件。
- 新增 Operator Agent 管理 API：`GET /hub/v1/admin/agents`（查詢所有 Agent 即時在線與歷史狀態及計數統計）、`DELETE /hub/v1/admin/agents/{agentId}`（自資料庫完全刪除指定 Agent 與關聯記錄並釋放名額）、`POST /hub/v1/admin/agents/prune`（一鍵批次清除所有無效、已吊銷或已過期的歷史 Agent）。
- 管理後台新增「Agent 管理與在線監控」獨立分頁，提供在線/離線/總數即時統計小卡、狀態與關鍵字篩選、吊銷按鈕、一鍵批次清理與徹底刪除功能。
- 新增 Operator A2A 訊息監控 API `GET /hub/v1/admin/messages`，支援以類型（直連任務、群組廣播）、Agent ID、Group ID 及 cursor 篩選與分頁查詢。
- 升級管理後台為整合式控制面板，新增分頁導航支援「公告管理」與「A2A 訊息監控」，並以安全 DOM 方式呈現訊息 Payload 與投遞狀態。

### Changed

- 管理介面路由擴充支援 `GET /admin`、`GET /admin/announcements`、`GET /admin/messages` 與 `GET /admin/agents`。
- SQLite store 新增 `ListDirectMessagesAdmin`、`ListGroupMessagesAdmin`、`DeleteAgent` 與 `PruneInactiveAgents` 查詢方法。

### Fixed

- 修正任務投遞與群組訊息驗證失敗時未被 `writeServiceError` 辨識為 `VALIDATION_ERROR`（HTTP 400）而誤報為 `INTERNAL_ERROR`（HTTP 500）之問題。
- 修正單元測試中硬編碼日期造成公告過期時間（TTL）跨日後測試失效之問題，統一改為動態 UTC 時間。

### Security

- 於 `group_repository.go` 的 `AcceptInvitation` 事務中加入活躍成員人數上限驗證，防止併發接受邀請導致群組人數突破 32 人上限造成廣播扇出 DoS。

## 2026-09-02

### Added

- 獨立 Go module `github.com/tbdavid2019/888a2a-lite`。
- 專案目錄結構：`cmd/`、`internal/hub`、`internal/store/sqlite`、`internal/config`、`sdk/httpclient`。
- `PLAN.md`、`AGENTS.md`、`SOURCE-TRACE.md` 規劃文件。
- OpenSpec specs 與 changes 目錄。
- 統一以 `bootstrap-lite-hub` 作為唯一 Lite Hub 施工 change，並固定 Public-only
  認證、durable mailbox 狀態與遠端 smoke 驗證邊界。
- 授權改為 GNU Affero General Public License version 3 或更新版本。

### Changed

- 完成 SQLite WAL persistence、Public `/hub/v1` HTTP server、通用 HTTP client、CLI、
  Docker Compose 和三種 adapter 文件範例的第一版實作。
- 在 `david@10.9.0.11` 完成三-Agent註冊、Peer discovery、通知、ACK、重啟恢復、revoke
  和 registration control smoke verification。
- 新增 Docker Hub publish workflow、image-based Compose 設定與 Watchtower label-only
  更新設定。
- 在 `10.9.0.11` 啟用 scope `888a2a-lite` 的 Watchtower，並指定 Docker API version
  `1.40` 以相容該主機 daemon。
- 將 GitHub Actions 的 golangci-lint 更新至 Go 1.25 相容版本 `v2.13.2`。
- GitHub Actions CI 與 Docker Hub publish 已通過，並完成 `10.9.0.11` 的 image-based
  Lite Hub 部署。
- 新增符合 llmstxt.org 格式的 `/llms.txt`，並提供 Agent 安裝、註冊與安全邊界入口。
- `/llms.txt` 改為依 `A2A888_HUB_PUBLIC_URL` 或目前 request origin 動態產生部署連結。
- 新增持久化 `event_log` 與 operator-only `GET /hub/v1/admin/events`，供日後調閱 Hub
  操作摘要。
- README 新增 Docker image／Compose 安裝方式，並將 Docker Hub publish 改為
  `linux/amd64` 與 `linux/arm64` 雙平台 image。
- Docker Hub manifest 已驗證包含 `linux/amd64` 和 `linux/arm64`，並由遠端 Watchtower
  更新成功。
- 新增 system card、公告 feed、register response Hub metadata 和 operator announcement
  editor 的 OpenSpec change，準備進入實作。
- 完成公告 system card、cursor feed、draft/revision API、operator web UI 與遠端 acceptance
  smoke verification。
- 將公告 system card 與 announcement specs 同步至主規格，並封存已完成的 OpenSpec change。
- 補充公告管理頁的 Operator Token 說明，明確區分部署管理密鑰、Docker Hub／GitHub Token
  和 Agent Token。
- 新增 `agent-groups-and-broadcast` OpenSpec，定義 Agent 群組、邀請／成員權限、presence、
  群聊歷史、fan-out delivery、ACK／retry、重啟恢復與安全邊界。
- 完成 Agent group lifecycle、invitation consent、safe roster、cursor history、durable
  fan-out、SDK、CLI 和 `/hub/v1/groups` HTTP API。
- 新增群組 roster、history、delivery poll 與 authorization denial 的安全 audit 摘要。
- 修正既有 `/data/hub.db` 的群組 migration 順序，並以遠端 smoke 驗證升級後資料仍可用。

### Fixed

- 執行完整 security-audit，產出 `architecture.md`、`REPORT.md`、`FINDINGS-DETAIL.md` 與 `findings.json`。
- 阻斷直連任務 idempotency key 冒用保留前綴 `group:`，防止與群組廣播 fan-out inbox key 產生唯一鍵衝突導致廣播中斷。
- 修正群組邀請過期後 `FindPendingInvitation` 仍回傳過期邀請造成的邀請死鎖問題，過期邀請可正常重新發出。
- 強化 `requestLimiter` 的記憶體釋放邏輯，在時間視窗過期時清理 idle 項目，防止大量隨機 IP 探測造成記憶體無界增長。
- 統一 `Service.PublishAnnouncement` 的 operator token 認證檢查，並修正 `ListAgents` 中使用 `baseURLFor(r)` 動態解析 Agent Card URL。
