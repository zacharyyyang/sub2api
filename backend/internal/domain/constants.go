package domain

import (
	"fmt"
	"strings"
)

// Status constants
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
	StatusError    = "error"
	StatusUnused   = "unused"
	StatusUsed     = "used"
	StatusExpired  = "expired"
)

// Role constants
const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// Platform constants
const (
	PlatformAnthropic   = "anthropic"
	PlatformOpenAI      = "openai"
	PlatformGemini      = "gemini"
	PlatformAntigravity = "antigravity"
	PlatformGrok        = "grok"
	// 国产 OpenAI 兼容供应商（经 OpenAI 网关转发，按 Chat Completions 协议）。
	PlatformKimi     = "kimi"     // Kimi (月之暗面 / Moonshot)
	PlatformZhipu    = "zhipu"    // 智谱 GLM (bigmodel)
	PlatformDeepseek = "deepseek" // DeepSeek
	PlatformMiniMax  = "minimax"  // MiniMax (M 系列)
	PlatformTypeSafe = "typesafe" // TypeSafe AI System One (Jev)
	// PlatformOpenCodeGo 是 OpenCode 平台（账号类型 Zen 按量 / Go 订阅）。
	// 值保持 opencode_go 以兼容已落库的账号、分组、配额与 Composite 路由。
	PlatformOpenCodeGo = "opencode_go"
	// PlatformCommandCode 是 Command Code Provider API（多模型聚合，积分计费，
	// 订阅套餐另有 5 小时 / 每周滚动窗口）。
	PlatformCommandCode = "command_code"
	// PlatformCline 是 Cline API（多模型聚合，OpenAI 兼容 Chat Completions；按量积分计费，
	// 另有 ClinePass 订阅）。
	PlatformCline     = "cline"
	PlatformComposite = "composite"
	// PlatformWB 是 wb 企业（腾讯 CodeBuddy CLI 租户）平台。
	// 凭证 = client_id / client_secret / pt_key / enterprise_id（四件套必填）+ cli_path（CLI 发现链用）。
	PlatformWB = "wb"
	// PlatformQoder 是 Qoder 桌面端原生平台（通道 B 加密 SSE 推理协议 + WASM 签名）。
	PlatformQoder = "qoder"
	// PlatformMimo 是小米 MiMo 原生平台（两阶段小米通行证 SSO 换取 serviceToken，支持 /v1/chat/completions 与 /v1/messages 双入口）。
	PlatformMimo = "mimo"
)

// Account mode constants 区分国产供应商的「按量付费（余额）」与「Coding Plan」两种接入方式。
// 存储于 credentials["account_mode"]，决定 base_url 预设与额度监控方式。
const (
	AccountModePayG   = "payg"   // 按量付费：消耗余额，做余额检测冷却
	AccountModeCoding = "coding" // Coding Plan：滚动用量窗口冷却（5h / weekly）
	AccountModeZen    = "zen"    // OpenCode Zen：按量付费，https://opencode.ai/zen/v1
	AccountModeGo     = "go"     // OpenCode Go：订阅额度窗口，https://opencode.ai/zen/go/v1
)

// API protocol constants 国产供应商的上游 API 协议维度。存储于
// credentials["api_protocol"]，与 account_mode 正交：协议决定转发端点与格式，
// 模式决定额度监控方式。同协议请求零转换直通；跨协议组合才走转换链。
const (
	APIProtocolChatCompletions = "chat_completions" // OpenAI Chat Completions（默认）
	APIProtocolAnthropic       = "anthropic"        // 原生 Anthropic /v1/messages（适配 Claude Code）
	APIProtocolResponses       = "responses"        // OpenAI Responses（deepseek / kimi / minimax 原生端点，适配 Codex）
	APIProtocolAdaptive        = "adaptive"         // 按入站协议优先选择供应商原生端点
)

// Account type constants
const (
	AccountTypeOAuth          = "oauth"           // OAuth类型账号（full scope: profile + inference）
	AccountTypeSetupToken     = "setup-token"     // Setup Token类型账号（inference only scope）
	AccountTypeAPIKey         = "apikey"          // API Key类型账号
	AccountTypeUpstream       = "upstream"        // 上游透传类型账号（通过 Base URL + API Key 连接上游）
	AccountTypeBedrock        = "bedrock"         // AWS Bedrock 类型账号（通过 SigV4 签名或 API Key 连接 Bedrock，由 credentials.auth_mode 区分）
	AccountTypeServiceAccount = "service_account" // Google Service Account 类型账号（用于 Vertex AI）
)

// Redeem type constants
const (
	RedeemTypeBalance      = "balance"
	RedeemTypeConcurrency  = "concurrency"
	RedeemTypeSubscription = "subscription"
	RedeemTypeInvitation   = "invitation"
)

// PromoCode status constants
const (
	PromoCodeStatusActive   = "active"
	PromoCodeStatusDisabled = "disabled"
)

// Admin adjustment type constants
const (
	AdjustmentTypeAdminBalance     = "admin_balance"     // 管理员调整余额
	AdjustmentTypeAdminConcurrency = "admin_concurrency" // 管理员调整并发数
)

// Group subscription type constants
const (
	SubscriptionTypeStandard     = "standard"     // 标准计费模式（按余额扣费）
	SubscriptionTypeSubscription = "subscription" // 订阅模式（按限额控制）
)

// Subscription status constants
const (
	SubscriptionStatusActive    = "active"
	SubscriptionStatusExpired   = "expired"
	SubscriptionStatusSuspended = "suspended"
)

// AntigravityGemini31ProAgentModel is the upstream route for Gemini 3.1 Pro High.
const AntigravityGemini31ProAgentModel = "gemini-pro-agent"

// DefaultAntigravityModelMapping 是 Antigravity 平台的默认模型映射
// 当账号未配置 model_mapping 时使用此默认值
// 与前端 useModelWhitelist.ts 中的 antigravityDefaultMappings 保持一致
var DefaultAntigravityModelMapping = map[string]string{
	// Claude 白名单
	"claude-fable-5-1":           "claude-fable-5-1",         // 官方模型
	"claude-fable-5":             "claude-fable-5",           // 官方模型
	"claude-opus-5-5":            "claude-opus-5-5-high",     // 简称映射
	"claude-opus-5-5-high":       "claude-opus-5-5-high",     // 官方模型
	"claude-opus-5-5-medium":     "claude-opus-5-5-medium",   // 官方模型
	"claude-opus-5-5-low":        "claude-opus-5-5-low",      // 官方模型
	"claude-sonnet-5-5":          "claude-sonnet-5-5-high",   // 简称映射
	"claude-sonnet-5-5-high":     "claude-sonnet-5-5-high",   // 官方模型
	"claude-sonnet-5-5-medium":   "claude-sonnet-5-5-medium", // 官方模型
	"claude-sonnet-5-5-low":      "claude-sonnet-5-5-low",    // 官方模型
	"claude-opus-4-8":            "claude-opus-4-8",          // 官方模型
	"claude-opus-4-7":            "claude-opus-4-7",          // 官方模型
	"claude-opus-4-6-thinking":   "claude-opus-4-6-thinking", // 官方模型
	"claude-opus-4-6":            "claude-opus-4-6-thinking", // 简称映射
	"claude-opus-4-5-thinking":   "claude-opus-4-6-thinking", // 迁移旧模型
	"claude-sonnet-4-6":          "claude-sonnet-4-6",
	"claude-sonnet-4-5":          "claude-sonnet-4-5", // 显式 canonical 选择透传
	"claude-sonnet-4-5-thinking": "claude-sonnet-4-6", // 迁移旧兼容别名
	// Claude 详细版本 ID 映射
	"claude-opus-4-5-20251101":   "claude-opus-4-6-thinking", // 迁移旧模型
	"claude-sonnet-4-5-20250929": "claude-sonnet-4-6",        // 迁移旧模型
	// Claude Haiku → Sonnet（无 Haiku 支持）
	"claude-haiku-4-5":          "claude-sonnet-4-6",
	"claude-haiku-4-5-20251001": "claude-sonnet-4-6",
	// Gemini 2.5 白名单
	"gemini-2.5-flash":               "gemini-2.5-flash",
	"gemini-2.5-flash-image":         "gemini-2.5-flash-image",
	"gemini-2.5-flash-image-preview": "gemini-2.5-flash-image",
	"gemini-2.5-flash-lite":          "gemini-2.5-flash-lite",
	"gemini-2.5-flash-thinking":      "gemini-2.5-flash-thinking",
	"gemini-2.5-pro":                 "gemini-2.5-pro",
	// Gemini 3 白名单
	"gemini-3-flash":    "gemini-3-flash",
	"gemini-3-pro-high": "gemini-3-pro-high",
	"gemini-3-pro-low":  "gemini-3-pro-low",
	// Gemini 3 preview 映射
	"gemini-3-flash-preview": "gemini-3-flash",
	"gemini-3-pro-preview":   "gemini-3-pro-high",
	// Gemini 3.1 白名单
	AntigravityGemini31ProAgentModel: AntigravityGemini31ProAgentModel,
	"gemini-3.1-pro":                 AntigravityGemini31ProAgentModel,
	"gemini-3.1-pro-high":            AntigravityGemini31ProAgentModel,
	"gemini-3.1-pro-low":             "gemini-3.1-pro-low",
	// Gemini 3.1 preview 映射
	"gemini-3.1-pro-preview": AntigravityGemini31ProAgentModel,
	// Gemini 3.1 image 白名单
	"gemini-3.1-flash-image": "gemini-3.1-flash-image",
	// Gemini 3.1 image preview 映射
	"gemini-3.1-flash-image-preview": "gemini-3.1-flash-image",
	// Gemini 3.6 Flash tiered models
	"gemini-3.6-flash":        "gemini-3.6-flash",
	"gemini-3.6-flash-high":   "gemini-3.6-flash-high",
	"gemini-3.6-flash-low":    "gemini-3.6-flash-low",
	"gemini-3.6-flash-medium": "gemini-3.6-flash-medium",
	"gemini-3.6-flash-tiered": "gemini-3.6-flash-tiered",
	// Gemini 3.7 Flash tiered models
	"gemini-3.7-flash":        "gemini-3.7-flash",
	"gemini-3.7-flash-high":   "gemini-3.7-flash-high",
	"gemini-3.7-flash-low":    "gemini-3.7-flash-low",
	"gemini-3.7-flash-medium": "gemini-3.7-flash-medium",
	"gemini-3.7-flash-tiered": "gemini-3.7-flash-tiered",
	// Gemini 3.8 Flash: 上游已下线 -low/-medium/-high 变体（调用即 404），只保留
	// gemini-3.8-flash-tiered。所有别名统一收敛到 tiered，思考深度改由
	// generationConfig.thinkingConfig.thinkingLevel 承载（见 antigravity_gemini_thinking_variant.go）。
	"gemini-3.8-flash":        "gemini-3.8-flash-tiered",
	"gemini-3.8-flash-high":   "gemini-3.8-flash-tiered",
	"gemini-3.8-flash-low":    "gemini-3.8-flash-tiered",
	"gemini-3.8-flash-medium": "gemini-3.8-flash-tiered",
	"gemini-3.8-flash-tiered": "gemini-3.8-flash-tiered",
	// Gemini 4 models
	// Carbon uses the published model ID; do not infer Argon-style tier aliases.
	"gemini-4-carbon":        "gemini-4-carbon",
	"gemini-4-carbon-low":    "gemini-4-carbon-low",
	"gemini-4-carbon-medium": "gemini-4-carbon-medium",
	"gemini-4-carbon-high":   "gemini-4-carbon-high",
	"gemini-4-argon":         "gemini-4-argon-high",
	"gemini-4-argon-high":    "gemini-4-argon-high",
	"gemini-4-argon-low":     "gemini-4-argon-low",
	"gemini-4-argon-medium":  "gemini-4-argon-medium",
	// Gemini 4 Hydrogen (fast tier). Antigravity exposes effort-tiered variants;
	// bare ID resolves to the high tier, and xhigh/sonar/tiered are Hydrogen-only.
	"gemini-4-hydrogen":              "gemini-4-hydrogen-high",
	"gemini-4-hydrogen-low":          "gemini-4-hydrogen-low",
	"gemini-4-hydrogen-medium":       "gemini-4-hydrogen-medium",
	"gemini-4-hydrogen-high":         "gemini-4-hydrogen-high",
	"gemini-4-hydrogen-xhigh":        "gemini-4-hydrogen-xhigh",
	"gemini-4-hydrogen-sonar":        "gemini-4-hydrogen-sonar",
	"gemini-4-hydrogen-tiered-high":  "gemini-4-hydrogen-tiered-high",
	"gemini-4-hydrogen-tiered-xhigh": "gemini-4-hydrogen-tiered-xhigh",
	// Gemini 4 Neon (newest tier). Antigravity exposes low/medium/high/xhigh;
	// bare ID resolves to the high tier.
	"gemini-4-neon":        "gemini-4-neon-high",
	"gemini-4-neon-low":    "gemini-4-neon-low",
	"gemini-4-neon-medium": "gemini-4-neon-medium",
	"gemini-4-neon-high":   "gemini-4-neon-high",
	"gemini-4-neon-xhigh":  "gemini-4-neon-xhigh",
	// Gemini 3 image 兼容映射（向 3.1 image 迁移）
	"gemini-3-pro-image":         "gemini-3.1-flash-image",
	"gemini-3-pro-image-preview": "gemini-3.1-flash-image",
	// 其他官方模型
	"gpt-oss-120b-medium":    "gpt-oss-120b-medium",
	"tab_flash_lite_preview": "tab_flash_lite_preview",
}

// WbModelWhitelist 是 wb 企业平台（CodeBuddy CLI）的模型白名单（21 id），
// 录自批次档 §1 探针 `codebuddy-provider list` 清单，按原文一字不改钉死。
var WbModelWhitelist = []string{
	"default-model",
	"fast-model",
	"balanced-model",
	"primary-model",
	"deep-model",
	"hy4-preview",
	"hy3",
	"deepseek-v4.1-flash",
	"gpt-6-astra",
	"gpt-5.6-sol",
	"gpt-5.6-terra",
	"gpt-5.6-luna",
	"gpt-5.5",
	"gpt-5.4",
	"gemini-3.5-flash",
	"glm-5.3-flash",
	"glm-5.3",
	"glm-5.2",
	"kimi-k3",
	"kimi-k2.6",
	"kimi-k2.8-preview",
}

// DefaultBedrockModelMapping 是 AWS Bedrock 平台的默认模型映射
// 将 Anthropic 标准模型名映射到 Bedrock 模型 ID
// 注意：此处的 "us." 前缀仅为默认值，ResolveBedrockModelID 会根据账号配置的
// aws_region 自动调整为匹配的区域前缀（如 eu.、apac.、jp. 等）
var DefaultBedrockModelMapping = map[string]string{
	// Claude Fable
	"claude-fable-5-2":  "anthropic.claude-fable-5-2",
	"claude-mythos-5-2": "anthropic.claude-mythos-5-2",
	"claude-fable-5-1":  "anthropic.claude-fable-5-1",
	"claude-fable-5":    "anthropic.claude-fable-5",
	// Claude Opus
	"claude-opus-5":            "us.anthropic.claude-opus-5-v1",
	"claude-opus-4-8":          "us.anthropic.claude-opus-4-8-v1",
	"claude-opus-4-7":          "us.anthropic.claude-opus-4-7-v1",
	"claude-opus-4-6-thinking": "us.anthropic.claude-opus-4-6-v1",
	"claude-opus-4-6":          "us.anthropic.claude-opus-4-6-v1",
	"claude-opus-4-5-thinking": "us.anthropic.claude-opus-4-5-20251101-v1:0",
	"claude-opus-4-5-20251101": "us.anthropic.claude-opus-4-5-20251101-v1:0",
	"claude-opus-4-1":          "us.anthropic.claude-opus-4-1-20250805-v1:0",
	"claude-opus-4-20250514":   "us.anthropic.claude-opus-4-20250514-v1:0",
	// Claude Sonnet
	// Sonnet 5.5 is available on bedrock-runtime through Global inference only.
	"claude-sonnet-5-5":          "global.anthropic.claude-sonnet-5-5",
	"claude-sonnet-5":            "us.anthropic.claude-sonnet-5-v1",
	"claude-sonnet-4-6-thinking": "us.anthropic.claude-sonnet-4-6",
	"claude-sonnet-4-6":          "us.anthropic.claude-sonnet-4-6",
	"claude-sonnet-4-5":          "us.anthropic.claude-sonnet-4-5-20250929-v1:0",
	"claude-sonnet-4-5-thinking": "us.anthropic.claude-sonnet-4-5-20250929-v1:0",
	"claude-sonnet-4-5-20250929": "us.anthropic.claude-sonnet-4-5-20250929-v1:0",
	"claude-sonnet-4-20250514":   "us.anthropic.claude-sonnet-4-20250514-v1:0",
	// Claude Haiku
	"claude-haiku-4-5":          "us.anthropic.claude-haiku-4-5-20251001-v1:0",
	"claude-haiku-4-5-20251001": "us.anthropic.claude-haiku-4-5-20251001-v1:0",
}

// QoderModelWhitelist 是 Qoder 平台对外暴露的 14 个唯一可读模型白名单。
var QoderModelWhitelist = []string{
	"sonus-fable5.1",
	"cantus-opus5.5",
	"ultimate-gpt6.1sol",
	"Qwen3.8-Max",
	"Qwen3.8-Flash",
	"Qwen3.7-Max",
	"Qwen3.7-Plus",
	"Kimi-K3",
	"Kimi-K2.8-Preview",
	"GLM-5.3",
	"GLM-5.3-Flash",
	"DeepSeek-V4-Pro",
	"DeepSeek-Flash",
	"MiniMax-M3",
}

// QoderNativeModels 是 Qoder 上游支持的 18 个原生模型 ID（14 具体 + 4 泛档位）。
var QoderNativeModels = []string{
	"auto",
	"ultimate",
	"fast",
	"performance",
	"efficient",
	"smodel",
	"cmodel",
	"qmodel_38max",
	"qfmodel",
	"qmodel_latest",
	"qmodel",
	"kmodel_latest",
	"kmodel",
	"gmodel",
	"gfmodel",
	"dmodel",
	"dfmodel",
	"mmodel",
}

// QoderModelAliasToNative 是 14 个可读别名到上游原生模型 ID 的映射。
var QoderModelAliasToNative = map[string]string{
	"sonus-fable5.1":     "smodel",
	"cantus-opus5.5":     "cmodel",
	"ultimate-gpt6.1sol": "ultimate",
	"Qwen3.8-Max":        "qmodel_38max",
	"Qwen3.8-Flash":      "qfmodel",
	"Qwen3.7-Max":        "qmodel_latest",
	"Qwen3.7-Plus":       "qmodel",
	"Kimi-K3":            "kmodel_latest",
	"Kimi-K2.8-Preview":  "kmodel",
	"GLM-5.3":            "gmodel",
	"GLM-5.3-Flash":      "gfmodel",
	"DeepSeek-V4-Pro":    "dmodel",
	"DeepSeek-Flash":     "dfmodel",
	"MiniMax-M3":         "mmodel",
}

var (
	qoderNativeLowerMap    = make(map[string]string, len(QoderNativeModels))
	qoderAliasLowerToNat   = make(map[string]string, len(QoderModelAliasToNative))
	qoderResolveLowerToKey = make(map[string]string, len(QoderModelAliasToNative)+len(QoderNativeModels))
)

func init() {
	for _, n := range QoderNativeModels {
		lower := strings.ToLower(n)
		qoderNativeLowerMap[lower] = n
		qoderResolveLowerToKey[lower] = n
	}
	for alias, native := range QoderModelAliasToNative {
		lowerAlias := strings.ToLower(alias)
		qoderAliasLowerToNat[lowerAlias] = native
		qoderResolveLowerToKey[lowerAlias] = alias
		qoderResolveLowerToKey[strings.ToLower(native)] = alias
	}
}

// NormalizeQoderModel 将 32 个合法模型名（14 可读别名 + 18 原生 ID，大小写无关）归一为 18 个原生模型 ID 之一。
func NormalizeQoderModel(model string) (string, error) {
	m := strings.TrimSpace(model)
	lower := strings.ToLower(m)
	if nat, ok := qoderNativeLowerMap[lower]; ok {
		return nat, nil
	}
	if nat, ok := qoderAliasLowerToNat[lower]; ok {
		return nat, nil
	}
	if m == "" {
		m = "(empty)"
	}
	return "", fmt.Errorf("unsupported model: %s", m)
}

// ResolveQoderModel 将 32 个合法模型名解析为规范查找键（14 别名或 14 具体原生 ID 返回唯一可读别名键，4 泛档位返回小写档位名）。
func ResolveQoderModel(model string) (string, bool) {
	m := strings.TrimSpace(model)
	if m == "" {
		return "", false
	}
	key, ok := qoderResolveLowerToKey[strings.ToLower(m)]
	return key, ok
}

// MimoModelWhitelist 是小米 MiMo 平台对外暴露的 6 个官方可读模型白名单。
var MimoModelWhitelist = []string{
	"mimo-v2.6-pro",
	"mimo-v2.6-pro-ultraspeed",
	"mimo-v2.6-flash",
	"mimo-v2-pro",
	"mimo-v2-omni",
	"mimo-v2-flash",
}

var mimoWhitelistLowerMap = func() map[string]string {
	m := make(map[string]string, len(MimoModelWhitelist))
	for _, id := range MimoModelWhitelist {
		m[strings.ToLower(id)] = id
	}
	return m
}()

var mimoThinkingSuffixToEffort = map[string]string{
	"thinking": "high",
	"high":     "high",
	"xhigh":    "high",
	"max":      "high",
	"medium":   "medium",
	"low":      "low",
}

// NormalizeMimoModel 归一化 MiMo 模型名并解析思考档位后缀（:<effort> 或 -<effort>）。
func NormalizeMimoModel(model string) (upstreamModel string, reasoningEffort string, err error) {
	raw := strings.TrimSpace(model)
	m := strings.ToLower(raw)
	m = strings.TrimPrefix(m, "mimo/")
	m = strings.TrimSuffix(m, "[1m]")
	m = strings.TrimSpace(m)
	if canonical, ok := mimoWhitelistLowerMap[m]; ok {
		return canonical, "", nil
	}
	if idx := strings.LastIndex(m, ":"); idx > 0 {
		base, suffix := strings.TrimSpace(m[:idx]), strings.TrimSpace(m[idx+1:])
		if effort, ok := mimoThinkingSuffixToEffort[suffix]; ok {
			if canonical, ok := mimoWhitelistLowerMap[base]; ok {
				return canonical, effort, nil
			}
		}
	} else {
		for _, suf := range []string{"thinking", "xhigh", "medium", "high", "low", "max"} {
			dashSuf := "-" + suf
			if strings.HasSuffix(m, dashSuf) {
				base := strings.TrimSuffix(m, dashSuf)
				if canonical, ok := mimoWhitelistLowerMap[base]; ok {
					return canonical, mimoThinkingSuffixToEffort[suf], nil
				}
			}
		}
	}
	return "", "", fmt.Errorf("unsupported mimo model: %s", model)
}

// ResolveMimoModel 将合法 MiMo 模型名（含思考后缀变体）解析为标准白名单键。
func ResolveMimoModel(model string) (string, bool) {
	upstreamModel, _, err := NormalizeMimoModel(model)
	if err != nil {
		return "", false
	}
	return upstreamModel, true
}

// IsMimoVisionModel 报告模型是否具备视觉理解能力（如 mimo-v2-omni）。
func IsMimoVisionModel(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(model))
	if upstream, _, err := NormalizeMimoModel(model); err == nil {
		lower = strings.ToLower(upstream)
	}
	return strings.Contains(lower, "omni") || strings.Contains(lower, "vision") || strings.Contains(lower, "vl")
}
