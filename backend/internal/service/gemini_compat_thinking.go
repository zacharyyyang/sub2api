package service

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// geminiThinkingParam 是上游模型接受的思考参数形态。
type geminiThinkingParam int

const (
	geminiThinkingParamNone geminiThinkingParam = iota
	geminiThinkingParamBudget
	geminiThinkingParamLevel
)

const (
	gemini25ProMaxThinkingBudget       = 32768
	gemini25ProMinThinkingBudget       = 128
	gemini25FlashMaxThinkingBudget     = 24576
	gemini25FlashLiteMinThinkingBudget = 512
)

// geminiThinkingParamForModel 按上游模型名判断思考参数形态：2.5 系列用 thinkingBudget，
// 3 及以上用 thinkingLevel。2.5 之前的版本、无法解析版本号的名字、图像/语音/向量类模型
// 不写思考参数。
func geminiThinkingParamForModel(model string) geminiThinkingParam {
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	rest, ok := strings.CutPrefix(name, "gemini-")
	if !ok {
		return geminiThinkingParamNone
	}
	for _, kind := range []string{"image", "tts", "embedding", "live", "audio"} {
		if strings.Contains(rest, kind) {
			return geminiThinkingParamNone
		}
	}
	version, _, _ := strings.Cut(rest, "-")
	majorText, minorText, _ := strings.Cut(version, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil {
		return geminiThinkingParamNone
	}
	minor := 0
	if minorText != "" {
		if minor, err = strconv.Atoi(minorText); err != nil {
			return geminiThinkingParamNone
		}
	}
	switch {
	case major >= 3:
		return geminiThinkingParamLevel
	case major == 2 && minor >= 5:
		return geminiThinkingParamBudget
	default:
		return geminiThinkingParamNone
	}
}

// geminiModelNameCarriesThinkingTier 判断模型名是否以档位后缀结尾（如 -low/-high），
// 这类名字由上游按名字选档，不再叠加思考档位参数。
func geminiModelNameCarriesThinkingTier(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	for _, suffix := range []string{"-minimal", "-low", "-medium", "-high", "-xhigh", "-max", "-tiered"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// claudeThinkingIntent 是 Anthropic 请求体里与思考相关的意图。
type claudeThinkingIntent struct {
	thinkingType string // enabled / adaptive / disabled / 空
	tier         string // minimal / low / medium / high / 空
	budgetTokens int    // thinking.type=enabled 时的 budget_tokens
}

// parseClaudeThinkingIntent 读取 Anthropic 请求的思考参数。thinking.type=disabled 优先于
// output_config.effort；effort 归一到 minimal/low/medium/high，未识别的取值视为未指定。
func parseClaudeThinkingIntent(claudeBody []byte) claudeThinkingIntent {
	intent := claudeThinkingIntent{
		thinkingType: strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "thinking.type").String())),
	}
	if intent.thinkingType == "disabled" {
		intent.tier = "minimal"
		return intent
	}
	switch strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "output_config.effort").String())) {
	case "none", "minimal":
		intent.tier = "minimal"
	case "low":
		intent.tier = "low"
	case "medium":
		intent.tier = "medium"
	case "high", "xhigh", "max":
		intent.tier = "high"
	}
	if intent.thinkingType == "enabled" {
		intent.budgetTokens = int(gjson.GetBytes(claudeBody, "thinking.budget_tokens").Int())
	}
	return intent
}

// claudeRequestEnablesThinking 判断 Anthropic 请求是否显式开启了思考输出。
// 优先级：thinking.type == "disabled" 或 output_config.effort == "none" 优先关闭（返回 false）；
// 其余情况下 thinking.type 为 enabled/adaptive 或 output_config.effort 为有效档位时返回 true。
func claudeRequestEnablesThinking(claudeBody []byte) bool {
	thinkingType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "thinking.type").String()))
	effort := strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "output_config.effort").String()))
	if thinkingType == "disabled" || effort == "none" {
		return false
	}
	switch thinkingType {
	case "enabled", "adaptive":
		return true
	}
	switch effort {
	case "minimal", "low", "medium", "high", "xhigh", "max":
		return true
	default:
		return false
	}
}

// claudeStreamIncludesThoughts 判断流式兼容请求是否应向上游请求返回思考摘要（includeThoughts=true）。
// 除显式开启外，当未传任何 thinking / output_config.effort 参数且目标模型为 Gemini 推理模型时默认开启。
func claudeStreamIncludesThoughts(claudeBody []byte, upstreamModel string) bool {
	thinkingType := strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "thinking.type").String()))
	effort := strings.ToLower(strings.TrimSpace(gjson.GetBytes(claudeBody, "output_config.effort").String()))
	if thinkingType == "disabled" || effort == "none" {
		return false
	}
	if claudeRequestEnablesThinking(claudeBody) {
		return true
	}
	if thinkingType == "" && effort == "" {
		return antigravity.IsGeminiReasoningModel(upstreamModel)
	}
	return false
}

// geminiThinkingLevelFor 把思考意图映射为 thinkingLevel；返回空串表示交给模型默认档位。
// minimal 只发给 flash 系列，其余模型用 low；medium 只发给 flash 系列、Gemini 3.1 Pro
// 与 Gemini 4 Carbon，其余模型用 high。未指定档位时保留上游默认值。
func geminiThinkingLevelFor(model string, intent claudeThinkingIntent) string {
	tier := intent.tier
	if tier == "" && intent.budgetTokens > 0 {
		switch {
		case intent.budgetTokens <= 1024:
			tier = "low"
		case intent.budgetTokens <= 8192:
			tier = "medium"
		default:
			tier = "high"
		}
	}
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	isFlash := strings.Contains(name, "flash")
	if tier == "minimal" && !isFlash {
		tier = "low"
	}
	// gemini-3.8-flash-tiered 拒绝 thinkingLevel=minimal（上游 400 Thinking level
	// MINIMAL is not supported for this model），最低只能用 low。其余模型（含真正的
	// Gemini API 上的 gemini-3.8-flash）保持原有 minimal 语义不变。
	if isAntigravityGemini38FlashTieredModel(name) && tier == "minimal" {
		tier = "low"
	}
	if tier == "medium" && !isFlash && !strings.HasPrefix(name, "gemini-3.1-pro") && name != "gemini-4-carbon" {
		tier = "high"
	}
	return tier
}

// gemini38FlashCompatThinkingLevel 推导写入 gemini-3.8-flash-tiered 的 thinkingLevel。
// 优先级：显式 effort / thinking 配置 > 正 budget_tokens 阈值 > 旧后缀隐含档位。
// 返回空串表示客户端没有任何档位意图，保留上游默认档（不写 thinkingLevel）。
// 该模型不接受 minimal，none/minimal/low 一律落 low。
func gemini38FlashCompatThinkingLevel(requestedModel string, intent claudeThinkingIntent) string {
	tier := intent.tier
	if tier == "" && intent.budgetTokens > 0 {
		switch {
		case intent.budgetTokens <= geminiThinkingBudgetLowMax:
			tier = "low"
		case intent.budgetTokens <= geminiThinkingBudgetMediumMax:
			tier = "medium"
		default:
			tier = "high"
		}
	}
	if tier == "" {
		if implied, ok := gemini38FlashLegacySuffixLevel(requestedModel); ok {
			tier = implied
		}
	}
	switch tier {
	case "none", "minimal", "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh", "max":
		return "high"
	default:
		return ""
	}
}

// geminiThinkingBudgetFor 把思考意图映射为 Gemini 2.5 的 thinkingBudget；ok=false 表示交给
// 模型动态预算。Pro 不能关闭思考（最小 128，最大 32768），Flash 为 0–24576，
// Flash-Lite 的正预算最小 512。
func geminiThinkingBudgetFor(model string, intent claudeThinkingIntent) (budget int, ok bool) {
	name := strings.ToLower(model)
	isPro := strings.Contains(name, "pro")
	maxBudget, minPositive := gemini25FlashMaxThinkingBudget, 1
	switch {
	case isPro:
		maxBudget, minPositive = gemini25ProMaxThinkingBudget, gemini25ProMinThinkingBudget
	case strings.Contains(name, "flash-lite"):
		minPositive = gemini25FlashLiteMinThinkingBudget
	}
	switch intent.tier {
	case "minimal":
		if isPro {
			return gemini25ProMinThinkingBudget, true
		}
		return 0, true
	case "low":
		budget = 1024
	case "medium":
		budget = 8192
	case "high":
		budget = maxBudget
	default:
		if intent.budgetTokens <= 0 {
			return 0, false
		}
		budget = intent.budgetTokens
	}
	budget = min(max(budget, minPositive), maxBudget)
	return budget, true
}

// geminiModelSupportsIncludeThoughts 判断上游 Gemini 模型是否支持写入 includeThoughts。
// 除可解析出 budget/level 参数的模型外，Antigravity 支持的无数字版本号推理模型别名（如 gemini-pro-agent）
// 同样允许写入 includeThoughts；图像/语音/向量等非文本推理模型仍排除。
func geminiModelSupportsIncludeThoughts(model string, param geminiThinkingParam) bool {
	if param != geminiThinkingParamNone {
		return true
	}
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "models/")
	rest, ok := strings.CutPrefix(name, "gemini-")
	if !ok {
		return false
	}
	for _, kind := range []string{"image", "tts", "embedding", "live", "audio"} {
		if strings.Contains(rest, kind) {
			return false
		}
	}
	return antigravity.IsGeminiReasoningModel(name)
}

// applyGeminiCompatThinkingConfig 把兼容入口（Anthropic 形态请求体）的思考意图写进转换后的
// Gemini 请求 generationConfig.thinkingConfig。includeThoughts 为 true 时要求上游返回
// 思考摘要（thought=true 的 part）；思考被关闭（预算为 0）时不要求。
// requestedModel 是客户端原始请求名（可能是 composite 路由改写后的上游名），用于继承
// gemini-3.8-flash 旧后缀（-low/-medium/-high）隐含的档位意图。
func applyGeminiCompatThinkingConfig(geminiReq, claudeBody []byte, upstreamModel, requestedModel string, includeThoughts bool) []byte {
	param := geminiThinkingParamForModel(upstreamModel)
	if !geminiModelSupportsIncludeThoughts(upstreamModel, param) {
		return geminiReq
	}
	intent := parseClaudeThinkingIntent(claudeBody)
	out := geminiReq
	thinkingOff := false
	if isAntigravityGemini38FlashTieredModel(upstreamModel) {
		// 唯一存活的 tiered 模型没有名内档位，必须用 thinkingLevel 承载；
		// 永不发送 minimal（上游 400）。
		if level := gemini38FlashCompatThinkingLevel(requestedModel, intent); level != "" {
			out = setGeminiThinkingField(out, "thinkingLevel", level)
		}
	} else if param != geminiThinkingParamNone && !geminiModelNameCarriesThinkingTier(upstreamModel) {
		switch param {
		case geminiThinkingParamLevel:
			if level := geminiThinkingLevelFor(upstreamModel, intent); level != "" {
				out = setGeminiThinkingField(out, "thinkingLevel", level)
			}
		case geminiThinkingParamBudget:
			if budget, ok := geminiThinkingBudgetFor(upstreamModel, intent); ok {
				out = setGeminiThinkingField(out, "thinkingBudget", budget)
				thinkingOff = budget == 0
			}
		}
	}
	if includeThoughts && !thinkingOff {
		out = setGeminiThinkingField(out, "includeThoughts", true)
	}
	return out
}

// applyAntigravityGemini38FlashThinkingBody 规范 Gemini 原生请求体（generationConfig）：
//   - thinkingLevel "minimal"/"none" 会被 gemini-3.8-flash-tiered 以 400 拒绝，改写为 "low"；
//   - 客户端未指定 thinkingLevel、但请求模型名带已下线的旧后缀 -low/-medium/-high 时，
//     补写该后缀隐含的档位，避免静默丢掉档位意图。
func applyAntigravityGemini38FlashThinkingBody(body []byte, requestedModel, upstreamModel string) []byte {
	if !isAntigravityGemini38FlashTieredModel(upstreamModel) {
		return body
	}
	level := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "generationConfig.thinkingConfig.thinkingLevel").String()))
	switch level {
	case "minimal", "none":
		return setGeminiThinkingField(body, "thinkingLevel", "low")
	case "":
		if implied, ok := gemini38FlashLegacySuffixLevel(requestedModel); ok {
			return setGeminiThinkingField(body, "thinkingLevel", implied)
		}
	}
	return body
}

func setGeminiThinkingField(body []byte, field string, value any) []byte {
	updated, err := sjson.SetBytes(body, "generationConfig.thinkingConfig."+field, value)
	if err != nil {
		return body
	}
	return updated
}

// isGeminiThoughtPart 判断响应 part 是否为思考摘要。
func isGeminiThoughtPart(part map[string]any) bool {
	thought, _ := part["thought"].(bool)
	return thought
}

// dropClaudeHistoryThinkingBlocks 删除 Anthropic 请求历史消息里的 thinking/redacted_thinking 块，
// 只含思考块的消息整条删除；与 convertClaudeMessagesToGeminiContents 的取舍一致，供签名降级
// 重试在把思考块改写成正文之前使用。
func dropClaudeHistoryThinkingBlocks(claudeBody []byte) []byte {
	var req map[string]any
	if err := json.Unmarshal(claudeBody, &req); err != nil {
		return claudeBody
	}
	messages, ok := req["messages"].([]any)
	if !ok {
		return claudeBody
	}
	changed := false
	kept := make([]any, 0, len(messages))
	for _, m := range messages {
		mm, ok := m.(map[string]any)
		if !ok {
			kept = append(kept, m)
			continue
		}
		blocks, ok := mm["content"].([]any)
		if !ok {
			kept = append(kept, m)
			continue
		}
		filtered := make([]any, 0, len(blocks))
		for _, block := range blocks {
			if bm, ok := block.(map[string]any); ok {
				if bt, _ := bm["type"].(string); bt == "thinking" || bt == "redacted_thinking" {
					continue
				}
			}
			filtered = append(filtered, block)
		}
		if len(filtered) == len(blocks) {
			kept = append(kept, m)
			continue
		}
		// 原消息是多块，转换器会过滤空白正文块；删掉思考块后同样过滤，避免剩下的单块空白正文被原样发出。
		nonBlank := filtered[:0]
		for _, block := range filtered {
			if bm, ok := block.(map[string]any); ok {
				if bt, _ := bm["type"].(string); bt == "text" {
					if text, _ := bm["text"].(string); strings.TrimSpace(text) == "" {
						continue
					}
				}
			}
			nonBlank = append(nonBlank, block)
		}
		filtered = nonBlank
		changed = true
		if len(filtered) == 0 {
			continue
		}
		mm["content"] = filtered
		kept = append(kept, mm)
	}
	if !changed {
		return claudeBody
	}
	req["messages"] = kept
	out, err := json.Marshal(req)
	if err != nil {
		return claudeBody
	}
	return out
}

// dropChatReasoningContentParts 删除 Chat Completions assistant 消息 content 数组里
// type 为 thinking/reasoning 的部分；字符串形态的 content 原样返回。
func dropChatReasoningContentParts(content json.RawMessage) json.RawMessage {
	if !bytes.HasPrefix(bytes.TrimSpace(content), []byte("[")) {
		return content
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(content, &parts); err != nil {
		return content
	}
	kept := make([]json.RawMessage, 0, len(parts))
	for _, part := range parts {
		switch gjson.GetBytes(part, "type").String() {
		case "thinking", "reasoning":
			continue
		}
		kept = append(kept, part)
	}
	if len(kept) == len(parts) {
		return content
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return content
	}
	return out
}
