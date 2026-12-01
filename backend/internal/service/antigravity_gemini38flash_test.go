package service

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// 上游 2026-12-01 实测：gemini-3.8-flash-low/-medium/-high 已下线（404），
// 只剩 gemini-3.8-flash-tiered；思考深度由 thinkingLevel=low/medium/high 控制，
// minimal 直接 400。以下用例锁定这组语义。

func TestGemini38FlashFamilyMapsToTieredForAllEntrypoints(t *testing.T) {
	svc := &AntigravityGatewayService{}

	t.Run("legacy explicit catalog", func(t *testing.T) {
		account := newAntigravityAccountWithMapping(map[string]string{
			"gemini-3.8-flash-low":    "gemini-3.8-flash-low",
			"gemini-3.8-flash-medium": "gemini-3.8-flash-medium",
			"gemini-3.8-flash-high":   "gemini-3.8-flash-high",
			"gemini-3.8-flash-tiered": "gemini-3.8-flash-tiered",
		})
		for _, model := range []string{
			"gemini-3.8-flash",
			"gemini-3.8-flash-low",
			"gemini-3.8-flash-medium",
			"gemini-3.8-flash-high",
			"gemini-3.8-flash-tiered",
			"models/gemini-3.8-flash-low",
		} {
			for _, level := range []string{"", "low", "medium", "high"} {
				require.Equal(t, "gemini-3.8-flash-tiered",
					svc.getMappedModelForThinkingLevel(account, model, level),
					"model=%s level=%s", model, level)
			}
		}
	})

	t.Run("default catalog", func(t *testing.T) {
		account := newAntigravityAccountWithMapping(map[string]string{})
		for _, model := range []string{"gemini-3.8-flash", "gemini-3.8-flash-low", "gemini-3.8-flash-medium", "gemini-3.8-flash-high", "gemini-3.8-flash-tiered"} {
			require.Equal(t, "gemini-3.8-flash-tiered", svc.getMappedModel(account, model), model)
		}
	})

	t.Run("unrelated families keep their variants", func(t *testing.T) {
		account := newAntigravityAccountWithMapping(map[string]string{
			"gemini-3.6-flash-low":  "gemini-3.6-flash-low",
			"gemini-3.7-flash-high": "gemini-3.7-flash-high",
			"gemini-4-argon-low":    "gemini-4-argon-low",
		})
		require.Equal(t, "gemini-3.6-flash-low", svc.getMappedModelForThinkingLevel(account, "gemini-3.6-flash", "low"))
		require.Equal(t, "gemini-3.7-flash-high", svc.getMappedModelForThinkingLevel(account, "gemini-3.7-flash", "high"))
		require.Equal(t, "gemini-4-argon-low", svc.getMappedModelForThinkingLevel(account, "gemini-4-argon", "low"))
	})
}

func TestGemini38FlashCompatThinkingLevelFromEffort(t *testing.T) {
	account := newAntigravityAccountWithMapping(map[string]string{})
	svc := &AntigravityGatewayService{}
	mapped := svc.getMappedModel(account, "gemini-3.8-flash")
	require.Equal(t, "gemini-3.8-flash-tiered", mapped)

	tests := []struct {
		name       string
		claudeBody string
		wantLevel  string
	}{
		{"effort none -> low", `{"output_config":{"effort":"none"}}`, "low"},
		{"effort minimal -> low", `{"output_config":{"effort":"minimal"}}`, "low"},
		{"effort low -> low", `{"output_config":{"effort":"low"}}`, "low"},
		{"effort medium -> medium", `{"output_config":{"effort":"medium"}}`, "medium"},
		{"effort high -> high", `{"output_config":{"effort":"high"}}`, "high"},
		{"effort xhigh -> high", `{"output_config":{"effort":"xhigh"}}`, "high"},
		{"effort max -> high", `{"output_config":{"effort":"max"}}`, "high"},
		{"thinking disabled -> low", `{"thinking":{"type":"disabled"}}`, "low"},
		{"budget 1024 -> low", `{"thinking":{"type":"enabled","budget_tokens":1024}}`, "low"},
		{"budget 4096 -> medium", `{"thinking":{"type":"enabled","budget_tokens":4096}}`, "medium"},
		{"budget 20000 -> high", `{"thinking":{"type":"enabled","budget_tokens":20000}}`, "high"},
		{"no thinking intent keeps upstream default", `{}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := applyGeminiCompatThinkingConfig([]byte(`{"contents":[]}`), []byte(tt.claudeBody), mapped, "gemini-3.8-flash", false)
			level := gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").String()
			require.Equal(t, tt.wantLevel, level)
			// 上游对 gemini-3.8-flash-tiered 拒绝 MINIMAL，任何路径都不得写出。
			require.NotEqual(t, "minimal", level, out)
		})
	}
}

func TestGemini38FlashLegacySuffixCarriesThinkingLevel(t *testing.T) {
	account := newAntigravityAccountWithMapping(map[string]string{})
	svc := &AntigravityGatewayService{}
	mapped := svc.getMappedModel(account, "gemini-3.8-flash-medium")
	require.Equal(t, "gemini-3.8-flash-tiered", mapped)

	// 未显式指定 effort 时，旧后缀隐含的档位不得丢失。
	out := applyGeminiCompatThinkingConfig([]byte(`{"contents":[]}`), []byte(`{}`), mapped, "gemini-3.8-flash-medium", false)
	require.Equal(t, "medium", gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").String())

	out = applyGeminiCompatThinkingConfig([]byte(`{"contents":[]}`), []byte(`{}`), mapped, "gemini-3.8-flash-low", false)
	require.Equal(t, "low", gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").String())

	out = applyGeminiCompatThinkingConfig([]byte(`{"contents":[]}`), []byte(`{}`), mapped, "gemini-3.8-flash-high", false)
	require.Equal(t, "high", gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").String())

	// 显式 effort 优先于旧后缀。
	out = applyGeminiCompatThinkingConfig([]byte(`{"contents":[]}`), []byte(`{"output_config":{"effort":"high"}}`), mapped, "gemini-3.8-flash-low", false)
	require.Equal(t, "high", gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").String())

	// 裸名 / -tiered 不带隐含档位，保持上游默认。
	out = applyGeminiCompatThinkingConfig([]byte(`{"contents":[]}`), []byte(`{}`), mapped, "gemini-3.8-flash", false)
	require.False(t, gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel").Exists(), string(out))
}

func TestGemini38FlashNativeBodyThinkingNormalization(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		requested  string
		upstream   string
		wantLevel  string
		wantExists bool
	}{
		{"minimal rewritten to low", `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"minimal"}}}`, "gemini-3.8-flash", "gemini-3.8-flash-tiered", "low", true},
		{"none rewritten to low", `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"none"}}}`, "gemini-3.8-flash", "gemini-3.8-flash-tiered", "low", true},
		{"explicit high preserved", `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"high"}}}`, "gemini-3.8-flash", "gemini-3.8-flash-tiered", "high", true},
		{"legacy suffix supplies level", `{"contents":[]}`, "gemini-3.8-flash-medium", "gemini-3.8-flash-tiered", "medium", true},
		{"bare name keeps upstream default", `{"contents":[]}`, "gemini-3.8-flash", "gemini-3.8-flash-tiered", "", false},
		{"tiered name keeps upstream default", `{"contents":[]}`, "gemini-3.8-flash-tiered", "gemini-3.8-flash-tiered", "", false},
		{"other model untouched", `{"generationConfig":{"thinkingConfig":{"thinkingLevel":"minimal"}}}`, "gemini-3.7-flash", "gemini-3.7-flash-low", "minimal", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := applyAntigravityGemini38FlashThinkingBody([]byte(tt.body), tt.requested, tt.upstream)
			level := gjson.GetBytes(out, "generationConfig.thinkingConfig.thinkingLevel")
			require.Equal(t, tt.wantExists, level.Exists(), string(out))
			if tt.wantExists {
				require.Equal(t, tt.wantLevel, level.String())
			}
		})
	}
}

func TestDetectModelPlatform_Gemini38FlashFamilyIsAntigravity(t *testing.T) {
	for _, model := range []string{
		"gemini-3.8-flash",
		"gemini-3.8-flash-low",
		"gemini-3.8-flash-medium",
		"gemini-3.8-flash-high",
		"gemini-3.8-flash-tiered",
	} {
		platform, ok := DetectModelPlatform(model)
		require.True(t, ok, model)
		require.Equal(t, PlatformAntigravity, platform, model)
	}
	// 其它 Gemini 3.x 仍由 detector 判为 Gemini API。
	platform, ok := DetectModelPlatform("gemini-3.7-flash")
	require.True(t, ok)
	require.Equal(t, PlatformGemini, platform)
}