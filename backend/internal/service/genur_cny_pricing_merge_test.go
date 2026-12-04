package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

// 上游 v0.2.27 把 Gemini 4 Argon/Carbon 恢复为正式价（$4/$20/$0.20 per MTok），
// 用户批准的 Neon 官方价为 $3/$15/$0.15。回归：fork 的 CNY 路径必须在目录价
// （美元标度）之上按生效汇率换算，任何一条都不能停留在旧促销价或 Carbon 档。
func TestGenurCNYPricingGemini4RegularRates(t *testing.T) {
	withRate(t, 7.2, false)
	svc := NewBillingService(&config.Config{}, nil)
	tokens := UsageTokens{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000}

	cases := []struct {
		models []string
		in     float64
		out    float64
		cache  float64
	}{
		{
			models: []string{"gemini-4-argon", "gemini-4-argon-high", "gemini-4-carbon", "gemini-4-carbon-high"},
			in:     4.0 * 7.2,
			out:    20.0 * 7.2,
			cache:  0.2 * 7.2,
		},
		{
			models: []string{"gemini-4-neon", "gemini-4-neon-high"},
			in:     3.0 * 7.2,
			out:    15.0 * 7.2,
			cache:  0.15 * 7.2,
		},
	}
	for _, tc := range cases {
		for _, model := range tc.models {
			t.Run(model, func(t *testing.T) {
				cost, err := svc.CalculateCost(model, tokens, 1)
				require.NoError(t, err)
				require.InDelta(t, tc.in, cost.InputCost, 1e-9)
				require.InDelta(t, tc.out, cost.OutputCost, 1e-9)
				require.InDelta(t, tc.cache, cost.CacheReadCost, 1e-9)
				require.InDelta(t, tc.in+tc.out+tc.cache, cost.TotalCost, 1e-9)
			})
		}
	}
}

// 价表 JSON 必须识别 gemini-4-neon，且 Antigravity 平台的渠道定价同步
// （ListModelNamesForPlatform）能看到它。
func TestGenurPricingCatalogueIncludesGemini4Neon(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "model-pricing", "model_prices_and_context_window.json"))
	require.NoError(t, err)
	svc := &PricingService{}
	svc.pricingData, err = svc.parsePricingData(data)
	require.NoError(t, err)

	pricing := svc.GetIdentifiedModelPricing("gemini-4-neon")
	require.NotNil(t, pricing)
	require.Equal(t, "gemini", pricing.LiteLLMProvider)
	require.InDelta(t, 3e-6, pricing.InputCostPerToken, 1e-15)
	require.InDelta(t, 15e-6, pricing.OutputCostPerToken, 1e-15)
	require.InDelta(t, 0.15e-6, pricing.CacheReadInputTokenCost, 1e-15)
	require.InDelta(t, 5.4e-6, pricing.InputCostPerTokenPriority, 1e-15)
	require.InDelta(t, 27e-6, pricing.OutputCostPerTokenPriority, 1e-15)
	require.InDelta(t, 0.27e-6, pricing.CacheReadInputTokenCostPriority, 1e-15)

	require.Contains(t, svc.ListModelNamesForPlatform(domain.PlatformSpec{ID: domain.PlatformAntigravity}), "gemini-4-neon")
}