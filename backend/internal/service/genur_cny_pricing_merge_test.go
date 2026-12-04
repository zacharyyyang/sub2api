package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

// 上游 v0.2.27 把 Gemini 4 Argon/Carbon 恢复为正式价（$4/$20/$0.20 per MTok）。
// 回归：fork 的 CNY 路径必须在目录价（美元标度）之上按生效汇率换算，Neon 的
// Carbon-tier fallback 也同步到新价，三者金额都不能停留在旧促销价。
func TestGenurCNYPricingGemini4RegularRates(t *testing.T) {
	withRate(t, 7.2, false)
	svc := NewBillingService(&config.Config{}, nil)
	tokens := UsageTokens{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000}

	for _, model := range []string{"gemini-4-argon", "gemini-4-argon-high", "gemini-4-carbon", "gemini-4-carbon-high", "gemini-4-neon"} {
		t.Run(model, func(t *testing.T) {
			cost, err := svc.CalculateCost(model, tokens, 1)
			require.NoError(t, err)
			require.InDelta(t, 4.0*7.2, cost.InputCost, 1e-9)
			require.InDelta(t, 20.0*7.2, cost.OutputCost, 1e-9)
			require.InDelta(t, 0.2*7.2, cost.CacheReadCost, 1e-9)
			require.InDelta(t, 24.2*7.2, cost.TotalCost, 1e-9)
		})
	}
}