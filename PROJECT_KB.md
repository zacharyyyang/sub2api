# PROJECT_KB.md — GenUR 项目知识库

> 维护对象：GenUR（本地仓库 `C:\AutoCoder\sub2api`，fork `zacharyyyang/sub2api`）。
> 最后更新：2026-12-04
> 用途：后续所有会话与编码智能体的单一项目知识库。进入仓库先读本文件，再读 `AGENTS.md`。
> 记录原则：只写经仓库文件、需求/批次档或实测核实的事实；不写密钥、令牌、密码、连接串等任何凭据原文；决策变更时同步更新本文件。

## 0. 本版核实基线

本版于 2026-12-04 对照以下真实文件核实（非猜测）：

- `backend/go.mod` → `go 1.27.4`
- `backend/cmd/server/VERSION` → `0.2.27-genur.1`
- `backend/internal/domain/platforms.go` / `constants.go`
- `backend/migrations/`（最大编号 `252`）
- `backend/internal/pkg/antigravity/upstream_trigger_filter.go`
- `backend/internal/service/antigravity_bare429_scope.go`
- `backend/internal/service/composite_platform.go`（`DetectModelPlatform`）
- `docs/requirements/genur-ecs-hosting.md`、`docs/requirements/genur-pricing-currency-and-fx.md`
- `docs/SUPERAGENT.md`、`test/RTM.md`、`Makefile`、`backend/Makefile`
- 本地 `docs/batches/` 批次记录（`.gitignore` 忽略，不入库）

## 1. 项目定位与当前基线

GenUR 是基于 sub2api 部署的自用模型中转平台（多上游模型统一网关 + 计费 + 账号/分组调度）。

| 项 | 当前值 |
| --- | --- |
| 上游 | [Wei-Shaw/sub2api](https://github.com/Wei-Shaw/sub2api)，已合入 `v0.2.27`（tag `4f41f253f`，merge 提交见 §3.8） |
| fork | `zacharyyyang/sub2api`（origin）；upstream 指向 `wei-shaw/sub2api` |
| 版本 | `backend/cmd/server/VERSION` = `0.2.27-genur.1` |
| 后端 | Go 1.27.4、Ent ORM、Gin、PostgreSQL、Redis |
| 前端 | Vue 3 + pnpm；构建产物进 `backend/internal/web/dist` 供 `-tags=embed` 内嵌 |
| 生产 | 阿里云香港 ECS `genoptima-ecs-hk`，域名 `ur.gen-optima.ai` |

### 1.1 Fork 相对上游的核心定制版图

1. **定价 / 汇率 / 峰谷成本**：记账与展示统一人民币；美元来源按生效汇率换算；支持按渠道与模型条目覆盖币种；账号统计成本支持分时段（峰谷）价格。需求档：`docs/requirements/genur-pricing-currency-and-fx.md`、`genur-cost-peak-pricing.md`、`genur-unified-pricing-and-gemini-sync.md`。
2. **分组模型目录 / 壳 ID / 显示名 / 白名单**：分组白名单（`backend/internal/domain/model_allowlist.go`）负责“准入哪些真实模型”；模型目录负责“客户端看到哪些壳 ID、叫什么”；壳 ID 自动生成（`claude-mythos-*` 家族，可手改），每条 = 壳 ID + 显示名 + 真实模型。需求档：`docs/requirements/model-display-name.md`、批次 `s2a-20261102-model-catalog-shell-id.md`。
3. **Antigravity / Gemini 4 / count_tokens / fake-429 过滤**：Gemini 4 系列（Argon/Carbon/Hydrogen/Neon）由 Antigravity 承载；实现 `v1internal:countTokens`；两层 fake-429 防护（见 §3.4）。代码：`backend/internal/pkg/antigravity/`、`backend/internal/service/antigravity_*`。
4. **平台扩展**：WB（WorkBuddy 企业租户）、Qoder（原生 WASM 签名）、MiMo（小米原生 SSO）在 `constants.go` 定义；MiniMax 已登记进 `platformList`；Cline / Command Code 是已规范登记的平台范例。

## 2. 生产架构与网络拓扑

- **承载**：阿里云香港 ECS，实例名 `genoptima-ecs-hk`；应用目录 `/opt/genoptima/genur-prod`；systemd 单元 `sub2api.service`；进程监听 `127.0.0.1:8180`。
- **入口**：该机 nginx 终结 TLS，`ur.gen-optima.ai` 反代到 `127.0.0.1:8180`；`proxy_read_timeout` 不低于 300 秒。
- **作战通道**：Tailscale `https://genoptima-ecs-hk.tail4710fc.ts.net:8445/v1`，用于迁移期探活与 DNS/nginx 故障自救。
- **数据**：PostgreSQL 库名 `genur_prod`（ECS 本机 Docker `sub2api-postgres`）；Redis 为本机 Docker `sub2api-redis`。
- **历史承载**：Mac Studio（`/Users/zhitui/sub2api-prod`，经 vps-la + Cloudflare 隧道）已于 2026-10 迁出；仅作历史与特殊本地 CLI 场景参考，不再是生产主入口。
- **出口三分原则**：
  - 国产模型（DeepSeek / Kimi / Zhipu / MiniMax 等）：ECS 直连；
  - OpenAI / Anthropic：经 ECS 本机 `mihomo:7897` → `vps-la` 出网（香港直连被 403 地域拒）；
  - Google Antigravity：同样走 `mihomo:7897` → `vps-la`（香港直连返回 400 `User location is not supported`）。

## 3. 核心工程决策

### 3.1 计价统一人民币（CNY，¥）

- 记账、扣费（`actual_cost`）、成本与界面展示统一为人民币数值口径。
- 内置价表与标为 USD 的定价条目，使用前乘以生效汇率；汇率默认每小时自动更新，管理员可钉死；抓取失败沿用当前值并告警。
- 定价条目可按渠道 + 模型声明 `USD`（默认）/ `CNY`；渠道可设默认币种作预填。
- 存量不回填：历史 `usage_logs` / `account_stats_cost` 不重算，生效起点为上线后的新调用。
- 倍率类字段（`fast_multiplier` / `flex_multiplier` / 推理强度倍率 / 分时倍率）不是货币，不参与汇率换算。

### 3.2 分组模型目录：壳 ID + 显示名 + 真实模型

- 壳 ID 自动生成下一个可用编号，管理员可手改；显示名与真实模型由管理员填写。
- 准入仍按**真实模型**判（白名单职责不变）；目录只决定客户端看到哪些壳 ID、叫什么。
- `/v1/models` 对 CC 客户端发布壳 ID（`supports1m` 时追加 `[1m]`），入站请求按壳 ID 反查真实模型后走既有白名单/路由/计费。
- 支撑 Brigade 等多模型外壳接入：客户端只认外壳名，后端映射到真实模型。

### 3.3 Gemini 4 一律判为 Antigravity

- `service.DetectModelPlatform` 与 `IsAntigravityGemini4Model` 将 `gemini-4-*` / `gemini-4.*` 且存在于 `DefaultAntigravityModelMapping` 的模型判为 `PlatformAntigravity`。
- 原因：按 `gemini-` 前缀判为 Gemini API 会让 composite 分组把请求送进没有账号的 Gemini 平台，fail closed 为 “no available accounts”。
- 当前默认映射包含 `gemini-4-hydrogen`、`gemini-4-neon` 及其 `-low/-medium/-high/-xhigh` 等变体。

### 3.3.1 Gemini 3.8 Flash 只剩 tiered，思考深度走 thinkingLevel

- 2026-12-01 生产实测：Antigravity 上游已下线 `gemini-3.8-flash-low` / `-medium` / `-high`（调用即 404 `Requested entity was not found.`），仅存活 `gemini-3.8-flash-tiered`。
- `gemini-3.8-flash` 家族任何别名（裸名、`-tiered`、旧 `-low`/`-medium`/`-high`）在 Antigravity 转发时一律收敛到 `gemini-3.8-flash-tiered`：`DefaultAntigravityModelMapping` 五个键全部映射到 tiered，`mapAntigravityModel` 与 `resolveGeminiThinkingVariantForLevel` 再做一层归一，账号显式旧映射也不会把死变体发上游。
- 档位由 `generationConfig.thinkingConfig.thinkingLevel` 承载：`none`/`minimal`/`low`/`thinking.type=disabled` → `low`；`medium` → `medium`；`high`/`xhigh`/`max` → `high`；未指定任何意图时保留上游默认档（实测 ≈ medium，`thoughtsTokenCount` 900）。
- 旧后缀隐含档位不丢弃：客户端请求 `gemini-3.8-flash-low`/`-medium`/`-high`（或 composite 路由把 `claude-haiku-5-5` 映射到 `gemini-3.8-flash-medium`）且未显式指定 effort 时，分别补写 `thinkingLevel` = low/medium/high。
- 入口覆盖：Gemini 原生 v1beta（`antigravity_gateway_gemini.go`）、Chat Completions / Responses 兼容层（`antigravity_gateway_compat.go` + `gemini_compat_thinking.go`）、Claude Messages（`request_transformer.go` 的 `gemini38FlashTieredThinkingConfig`，参考 Carbon 语义，不再发 `thinkingBudget`）。
- **严禁向 `gemini-3.8-flash-tiered` 发送 `thinkingLevel: minimal`**：上游返回 `HTTP 400: Thinking level MINIMAL is not supported for this model`；代码层已在三处入口做 minimal→low 改写。`gemini-3.6/3.7-flash`、`gemini-4-*` 行为不变。
- Composite 平台归属：`DetectModelPlatform` 将 `gemini-3.8-flash` 家族判为 `PlatformAntigravity`（与 `IsAntigravityGemini4Model` 同构），修复多平台 composite 分组直接调用该模型时报 `503 No available accounts`；显式 composite 路由与账号级映射仍优先于 detector。
- 版本：`0.2.26-genur.3`。

### 3.4 Antigravity fake-429 双防线

1. **内容过滤**：`backend/internal/pkg/antigravity/upstream_trigger_filter.go`
   - `NeutralizeSystemIdentity` 改写 system prompt 句首身份句；
   - `StripUpstreamTriggerSentences` 删除上游已知会触发 fake 429 的句子；
   - `SUB2API_ANTIGRAVITY_STRIP_PATTERNS` 环境变量（每行一个 Go regexp）可热追加自定义规则。
2. **请求级单号冷却上限**：`backend/internal/service/antigravity_bare429_scope.go`，限定单个请求内的 429 重试/冷却次数，避免把上游假 429 放大成持续失败。

### 3.6 Anthropic 历史签名清洗（tool_use.signature）

- 新增 `backend/internal/service/anthropic_history_sanitize.go` 的 `stripToolUseSignatures`：在 Anthropic `/v1/messages` 请求体中只删除 `type=tool_use` 块的 `signature` 字段，`thinking` 块的签名保留。Anthropic 只允许 thinking 带 signature，tool_use 上出现即 400（`Extra inputs are not permitted`）。
- 接入原生 `buildUpstreamRequest`、API-key 明文透传、`buildCountTokensRequest` 及其透传版四条路径；Bedrock / Antigravity / OpenAI 兼容路径不受影响。
- 条件触发：字节预检同时含 `"tool_use"` 与 `"signature"` 才解析；只有真正删除了字段的消息才重编码，其余字节不变。
- 背景：Gemini/Antigravity 壳把 Gemini `thoughtSignature` 写到 tool_use 块（`internal/pkg/antigravity/response_transformer.go` 的 `item.Signature = signature`），历史切回真实 Anthropic 模型时报 400。清洗在入站转发前完成，Gemini 续接签名仍在内部链路保留。
- 版本：`0.2.26-genur.2`（commit `be25ab723`）；2026-12-01 部署到 ECS，旧二进制留存 `bin/server-linux-arm64.bak-0.2.26-genur.1-20261201-150548`。实测：带 tool_use.signature 的 Opus 请求由 400 变为 200，`/v1/models` 401 正常。

### 3.7 管理端用量页 Key × 模型汇总（0.2.26-genur.4）

- 只读接口 `GET /api/v1/admin/dashboard/api-key-model-breakdown`（handler：`dashboard_handler_api_key_model_breakdown.go`，repo：`usage_log_repo_api_key_model_breakdown.go`）。
- 口径：`usage_logs` 按 `(api_key_id, model 维度)` 聚合，模型维度由 `model_source` = requested/upstream/mapping 决定；`cost`=标准计费、`actual_cost`=实扣、`account_cost`=账号成本，全部 CNY。
- 严格入参：非法日期/时区、`model_source`、`sort_by`、`limit`（默认 50，最大 500）、整型/布尔筛选、`billing_mode` 一律 400；查询/名称回填失败 500，不静默回退。
- 截断显式化：`COUNT(*) OVER ()` 返回截断前 `total_keys`，`truncated=true` 时前端显示提示条；`limit` 只截断 Key，不截断单个 Key 的模型明细。
- Key/用户名称按主键二次回填（主聚合不 JOIN，避免列名歧义）；软删除的 Key/用户带 `api_key_deleted` / `user_deleted` 标记，主键不存在的名称留空由前端显示「已删除密钥 #id」。
- scoped admin：路由已登记进 `adminaccess/catalog.go` 的 `dashboard.read`，受限密钥沿用既有报表读权限。
- 前端：`UsageView.vue` 新增「Key 模型分布」懒挂载 Tab，组件 `ApiKeyModelBreakdown.vue` 支持模型口径/上限切换、展开折叠、排序、下钻回填筛选、截断提示与带 BOM 的 CSV 导出。

### 3.8 上游 v0.2.27 合并要点（2026-12-04）

- 上游 tag `v0.2.27` = `4f41f253f4422753ce7ba16f7ad7ab5d0bdf05e5`（`chore: release v0.2.27`），已在独立分支 `merge/upstream-v0.2.27` 合入（merge 提交 `82fe75e54`），随后合并进 `main`（merge 提交 `e5a934d3c`，已推送 `origin`），并以 `0.2.27-genur.1` 部署到生产 ECS（2026-12-04 17:39 CST 重启，二进制 SHA-256 `16e3a3db…f9dd`）。
- **Gemini 4 Argon/Carbon 正式价恢复**：上游 `e141954af` 把两者从促销价 `$2/$10/$0.10` 恢复为正式价 `$4/$20/$0.20`（Priority 1.8×，即 `7.2e-6 / 36e-6 / 0.36e-6`）。`billing_service.go` 的内置 fallback 与 `backend/resources/model-pricing/model_prices_and_context_window.json` 同步为新价；fork 的 `gemini-4-neon` 按用户批准的官方价 `$3/$15/$0.15`（Priority 1.8× → `5.4e-6 / 27e-6 / 0.27e-6`），已同步至 fallback 与 JSON 价表，并被 `ListModelNamesForPlatform(Antigravity)` 识别。CNY 换算路径不变：USD 目录价 × 生效汇率（`CurrentUSDToCNYRate`），汇率未配置时按 1 计；`genur_cny_pricing_merge_test.go` 用 7.2 汇率回归了 Argon/Carbon（`¥28.8/¥144/¥1.44`）与 Neon（`¥21.6/¥108/¥1.08`）的 CNY 金额。
- **中段 system 消息原位保留**：上游 `8a1ca956f` 让首条 model 轮之后的 `{role:"system"}` 消息不再进 `systemInstruction`，而是留在会话原位（包 `<system-reminder>`）以保住 prompt 前缀缓存。fork 在 `buildContents` 新增 `neutralizeNoticeParts`，对中段 system 通知同样应用 `NeutralizeSystemIdentity`（含句首身份改写与触发句剥离），否则 fake-429 触发句会因位置变化绕过过滤；回归见 `mid_system_fake429_test.go`。首条 model 之前的 system 消息仍走 `systemInstruction`（历史行为）。
- 上游同批包含：内容审核豁免与同步前置拦截、Retry-After 上限与冷却修正、OpenAI Codex/WS 桥接修复、Gemini tool schema 仅保留 Vertex Schema 字段、渠道定价同步纳入 Antigravity 映射的 Gemini 模型（`ListModelNamesForPlatform`）、依赖 `golang.org/x/image v0.45.0`。Go `1.27.4` 与 Dockerfile/CI 断言未动。
- 合并测试适配：`apicompat` 上游新增的「low effort 不启用 thinking」断言与 fork 语义（所有非空 effort 都开 thinking）冲突，按 fork 语义改为保留 low 的 thinking；`TestBillingService_Gemini4ArgonThinkingTierFallbacksAreBillable` 的期望价更新为正式价。二者均不改 fork 行为。

### 3.5 Qoder 与 Superagent

- Qoder 原生平台用 Go 内置 WASM 运行时签名（`github.com/tetratelabs/wazero`），见 `backend/internal/service/qoder_wasm_bridge.go` / `backend/internal/service/qoder_wasm_signer.go`；不依赖外部 Node/WASM 进程。
- `dsh-superagent` 实例账号 `@zachyang-11`：只按工单干活并提 PR，不自动合并、不部署、不改数据库、不向 `main` 直推（见 `docs/SUPERAGENT.md`）。

## 4. ⚠️ 高危避坑指南（历史雷区，不得重踩）

1. **Antigravity `/hub/` UA 门控**：上游要求 User-Agent 形如 `antigravity/hub/<version> ...`（`backend/internal/pkg/antigravity/oauth.go` 的 `BuildUserAgent`，默认 `2.23.0`）；不带该前缀请求 Gemini 4 会 404。
2. **禁止在 `credentials.model_mapping` 写裸名自映射**：如 `"gemini-4-argon": "gemini-4-argon"`。必须映射到具体档位 `-high` / `-medium` / `-low`（或 `-xhigh` 等有效变体），否则上游拒绝或行为异常。历史实测雷区。
3. **fake-429 触发句在 system prompt 任意位置都生效**（不只句首）。扩展 `upstream_trigger_filter.go` 必须回归已有规则：2026-11-24 提交 `ad8f12422` 曾误删 `You are Claude Code` 全局规则；当前 `c453e5ac4` 已恢复“任意位置”过滤，改动前先跑 `go test -tags=unit ./internal/pkg/antigravity/...`。
4. **香港直连 Google Antigravity 被地域拒**：返回 400 `User location is not supported for the API use.`。验出口必须用一次**真实推理调用**；`/v1/models` 的 401/404 只能证明鉴权/路由，不能证明出口可用。
5. **`gemini-3.8-flash-tiered` 只认 thinkingLevel low/medium/high**：minimal 直接 400；旧 `-low/-medium/-high` 模型名已 404，任何代码路径都不得再把它们写给上游（映射层已统一收敛到 tiered，新增路径必须复用 `mapAntigravityModel` / `resolveGeminiThinkingVariantForLevel`）。
6. **Gemini 4 内置思考模型预算**：`gemini-4-hydrogen` / `gemini-4-neon` 在复杂任务上思考消耗约 6k–11.5k tokens；客户端须保证 `max_tokens >= 20480`、超时 `>= 240s`。DeepSeek 精确 ID 为 `deepseek-v4.1-flash-1017`（缺日期后缀会 404）。
7. **直接改 Postgres 后必须清理 Redis `sched:*` 快照并重启进程**：否则调度读旧快照。操作前核对库名 `genur_prod`，避免写进同名副本库。
8. **后端编译顺序**：必须先 `pnpm --dir frontend run build`，再 `go build -tags=embed`；缺 embed 时 `/admin` 404。Go 单测统一带 `-tags=unit`。
9. **`platform=openai` 下混有国产 OpenAI 兼容账号**：统计与绑代理时须按账号名与 `deleted_at` 区分，不可只看平台字段。
10. **协议与调度已知边界**：
   - `/v1/responses` 转 Chat 目前无多模态剥图开关；
   - 分组号池按 sticky / 优先级 / 负载 / LRU 调度，而非按剩余额度均摊；
   - WB（CodeBuddy CLI）共享端口池硬上限 4 个，超限时 CLI 以 0 字节退出且 `rc=0`、无 stderr；fork 已改为父进程预申请端口（`backend/internal/service/wb_cli_runner.go`），但外部进程仍有抢占窗口。
11. **中转“降智”排查序**：实际命中的上游 model → `reasoning.effort` 是否透传 → 协议转换损耗 → 机房 IP 风控。不要先改提示词或模型映射。
12. **中段 system 消息已不在 systemInstruction（v0.2.27 起）**：Claude Code 工具循环里后追加的 `{role:"system"}` 通知由 `buildContents` 保留在会话原位并包 `<system-reminder>`。任何新增或修改 fake-429 过滤时，必须同时覆盖这条 `neutralizeNoticeParts` 路径——只改 `buildSystemInstruction` 会漏掉中段触发句（`mid_system_fake429_test.go` 守护）。

## 5. 当前挂账与技术债索引

1. **迁移测试缺口**：fork 自有 `248_channel_account_stats_time_pricing.sql`、`249_pricing_currency.sql` 未见对应 `*_migration_test.go`；且与上游 `248` / `249` / `251` 存在同号并存，新增迁移须取最大值 +1。
2. **平台登记缺口**：`PlatformWB` / `PlatformQoder` / `PlatformMimo` 未登记进 `platforms.go` 的 `platformList`（后两者仅通过 `IsGroupPlatform` 可用）。
3. **集成测试缺口**：`test/RTM.md` 已固定行号与用例设计（4 行），但仓库尚无集成测试套件与运行入口。
4. **备份风险**：生产数据库备份与数据同盘，缺异地副本。
5. **历史红测基线**：2026-12-04 在合并分支与 `main` 基线（`bb47456c`）各跑一次 `go test -tags=unit ./...`，失败集合逐条一致：`internal/service` 6 条（Bare429 两条、FetchQuota、ParseGateway 两条、Ollama），其余包全绿；`0.2.26-genur.4` 记录的 `OpenAIStreamingPreambleKeepaliveUsesDownstreamIdle` 本次两分支均通过。`merge/upstream-v0.2.27` 的适配后重跑同样零新增失败（原本因上游正式价与 fork 语义冲突的 2 条已按本文 §5.7 口径调整）。验收只认“无新增失败”。
6. **成本倍率待核**：2026-11-30 用量对账发现 `WB Beta` / `WB Alpha` / `无限（Openai协议）` 三个分组在 `deepseek-v4.1-flash-1017` 上 `account_cost` 约为 `actual_cost` 的 6.68 倍，疑为倍率配置问题，待业务核查后修正，不由智能体擅自改生产数据。
7. **上游合并测试适配口径**：上游新增或 fork 遗留测试若与 fork 语义冲突（Gemini 4 判 Antigravity、消费级单域 429 直切账号、CNY 展示、壳 ID 视图、Gemini 裸名→档位变体），按 fork 语义改测试断言并注明理由，不改 fork 行为；`.github` 内 `go1.27.4` 断言与 `go.mod` 的 `go 1.27.4` 不得随合并变动。

## 6. 维护与使用约定

- 本文件是项目决策的单一真相源；需求/批次档（`docs/requirements/`、`docs/batches/`）只是本地过程记录，不入库。
- 新会话/新智能体进入仓库：先读本文件与 `AGENTS.md`，再读 `DEV_GUIDE.md` 和 `docs/SUPERAGENT.md`。
- 任何与本文件冲突的旧记录，以更新、证据更充分者为准，并在变更时直接修订本文件。
- 严禁把密钥、API Key、密码、JWT、Cookie、数据库连接串或账号凭据写入本文件。
