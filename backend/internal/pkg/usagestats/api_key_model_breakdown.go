package usagestats

// APIKeyModelBreakdownModel is one model row under an API key in the
// Key × model usage breakdown.
type APIKeyModelBreakdownModel struct {
	Model               string  `json:"model"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	Cost                float64 `json:"cost"`         // 标准计费
	ActualCost          float64 `json:"actual_cost"`  // 实扣
	AccountCost         float64 `json:"account_cost"` // 账号成本
}

// APIKeyModelBreakdownItem aggregates usage for one API key plus its
// per-model rows.
// APIKeyDeleted / UserDeleted 表示对应记录已软删除；名称按主键回填，
// 主键不存在（硬删除或历史脏数据）时名称留空，由前端展示「已删除密钥 #id」。
type APIKeyModelBreakdownItem struct {
	APIKeyID            int64                       `json:"api_key_id"`
	APIKeyName          string                      `json:"api_key_name"`
	APIKeyDeleted       bool                        `json:"api_key_deleted"`
	UserID              int64                       `json:"user_id"`
	UserEmail           string                      `json:"user_email"`
	UserDeleted         bool                        `json:"user_deleted"`
	ModelCount          int64                       `json:"model_count"`
	Requests            int64                       `json:"requests"`
	InputTokens         int64                       `json:"input_tokens"`
	OutputTokens        int64                       `json:"output_tokens"`
	CacheCreationTokens int64                       `json:"cache_creation_tokens"`
	CacheReadTokens     int64                       `json:"cache_read_tokens"`
	TotalTokens         int64                       `json:"total_tokens"`
	Cost                float64                     `json:"cost"`
	ActualCost          float64                     `json:"actual_cost"`
	AccountCost         float64                     `json:"account_cost"`
	Models              []APIKeyModelBreakdownModel `json:"models"`
}

// APIKeyModelBreakdownResult is the repository result for the Key × model
// breakdown. Truncated=true 表示命中的 Key 总数超过 limit，Keys 只包含
// 按当前排序截断后的前 limit 个 Key；TotalKeys 始终是完整命中数。
type APIKeyModelBreakdownResult struct {
	Keys      []APIKeyModelBreakdownItem `json:"keys"`
	TotalKeys int64                      `json:"total_keys"`
	Truncated bool                       `json:"truncated"`
}
