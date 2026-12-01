package antigravity

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// Claude /v1/messages 路径发给 gemini-3.8-flash-tiered 时只能用 thinkingLevel
// （参考 Carbon 语义）：low/medium/high，永不 minimal；未指定档位保留上游默认。
func TestGemini38FlashTieredThinkingConfig(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		implied      string
		wantLevel    string
		wantThoughts bool
	}{
		{"effort none -> low", `{"output_config":{"effort":"none"}}`, "", "low", false},
		{"effort minimal -> low", `{"output_config":{"effort":"minimal"}}`, "", "low", true},
		{"effort low -> low", `{"output_config":{"effort":"low"}}`, "", "low", true},
		{"effort medium -> medium", `{"output_config":{"effort":"medium"}}`, "", "medium", true},
		{"effort high -> high", `{"output_config":{"effort":"high"}}`, "", "high", true},
		{"effort xhigh -> high", `{"output_config":{"effort":"xhigh"}}`, "", "high", true},
		{"effort max -> high", `{"output_config":{"effort":"max"}}`, "", "high", true},
		{"thinking disabled -> low", `{"thinking":{"type":"disabled"}}`, "", "low", false},
		{"budget 1024 -> low", `{"thinking":{"type":"enabled","budget_tokens":1024}}`, "", "low", true},
		{"budget 4096 -> medium", `{"thinking":{"type":"enabled","budget_tokens":4096}}`, "", "medium", true},
		{"budget 20000 -> high", `{"thinking":{"type":"enabled","budget_tokens":20000}}`, "", "high", true},
		{"no intent keeps upstream default level but asks for thoughts", `{}`, "", "", true},
		{"implied legacy suffix used when no explicit intent", `{}`, "medium", "medium", true},
		{"explicit effort wins over implied suffix", `{"output_config":{"effort":"high"}}`, "low", "high", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req ClaudeRequest
			require.NoError(t, json.Unmarshal([]byte(tt.body), &req))
			req.Model = "gemini-3.8-flash-tiered"
			req.MaxTokens = 32000
			cfg := buildGenerationConfig(&req, tt.implied)
			require.NotNil(t, cfg.ThinkingConfig, "thinkingConfig must be present")
			require.Empty(t, cfg.ThinkingConfig.ThinkingBudget, "tiered model must not send thinkingBudget")
			require.Equal(t, tt.wantLevel, cfg.ThinkingConfig.ThinkingLevel)
			require.NotEqual(t, "minimal", cfg.ThinkingConfig.ThinkingLevel, "minimal must never reach the upstream")
			require.Equal(t, tt.wantThoughts, cfg.ThinkingConfig.IncludeThoughts)
		})
	}
}

func TestGemini38FlashNonTieredModelsUnchanged(t *testing.T) {
	// gemini-3.7-flash 等其它模型仍走原有预算路径。
	var req ClaudeRequest
	require.NoError(t, json.Unmarshal([]byte(`{"thinking":{"type":"enabled","budget_tokens":4096}}`), &req))
	req.Model = "gemini-3.7-flash-low"
	req.MaxTokens = 32000
	cfg := buildGenerationConfig(&req, "")
	require.NotNil(t, cfg.ThinkingConfig)
	require.Equal(t, 4096, cfg.ThinkingConfig.ThinkingBudget)
	require.Empty(t, cfg.ThinkingConfig.ThinkingLevel, "tiered-name path must not touch other models")
}