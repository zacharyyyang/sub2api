package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/lib/pq"
)

// apiKeyModelBreakdownSortColumns 是 Key × 模型汇总排序的固定 allowlist。
// 与 Handler 的校验保持一致；Repository 再校验一次，非法值直接报错，
// 不做静默回退（空值按接口默认 actual_cost 处理）。
var apiKeyModelBreakdownSortColumns = map[string]string{
	"actual_cost":  "actual_cost",
	"account_cost": "account_cost",
	"cost":         "cost",
	"total_tokens": "total_tokens",
	"requests":     "requests",
}

func apiKeyModelBreakdownOrderColumn(sortBy string) (string, error) {
	key := strings.TrimSpace(sortBy)
	if key == "" {
		return "actual_cost", nil
	}
	column, ok := apiKeyModelBreakdownSortColumns[key]
	if !ok {
		return "", fmt.Errorf("invalid sort_by %q, allowed: actual_cost/account_cost/cost/total_tokens/requests", sortBy)
	}
	return column, nil
}

// appendAPIKeyModelBreakdownFilters 追加与 /admin/usage 筛选区一致的过滤条件。
// 全部使用 ul 别名，列名不会被 groups/users 等回填查询污染。
func appendAPIKeyModelBreakdownFilters(conditions []string, args []any, filters usagestats.UsageLogFilters) ([]string, []any) {
	if filters.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.user_id = $%d", len(args)+1))
		args = append(args, filters.UserID)
	}
	if filters.APIKeyID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.api_key_id = $%d", len(args)+1))
		args = append(args, filters.APIKeyID)
	}
	if filters.AccountID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.account_id = $%d", len(args)+1))
		args = append(args, filters.AccountID)
	}
	if filters.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("ul.group_id = $%d", len(args)+1))
		args = append(args, filters.GroupID)
	}
	if model := strings.TrimSpace(filters.Model); model != "" {
		modelExpr := "ul.model"
		if strings.TrimSpace(filters.ModelFilterSource) != "" {
			modelExpr = resolveModelDimensionExpressionWithAlias(filters.ModelFilterSource, "ul")
		}
		conditions = append(conditions, fmt.Sprintf("%s = $%d", modelExpr, len(args)+1))
		args = append(args, model)
	}
	if filters.RequestType != nil {
		condition, conditionArgs := buildRequestTypeFilterConditionWithAlias(len(args)+1, *filters.RequestType, "ul")
		conditions = append(conditions, condition)
		args = append(args, conditionArgs...)
	} else if filters.Stream != nil {
		conditions = append(conditions, fmt.Sprintf("ul.stream = $%d", len(args)+1))
		args = append(args, *filters.Stream)
	}
	conditions, args = appendNativeCompactionV2WhereCondition(conditions, args, filters.NativeCompactionV2, "ul")
	if filters.BillingType != nil {
		conditions = append(conditions, fmt.Sprintf("ul.billing_type = $%d", len(args)+1))
		args = append(args, int16(*filters.BillingType))
	}
	conditions, args = appendUsageLogBillingModeWhereConditionWithAlias(conditions, args, filters.BillingMode, "ul")
	if filters.UpstreamModelMismatch != nil {
		conditions = append(conditions, upstreamModelMismatchCondition("ul.upstream_model_mismatch", *filters.UpstreamModelMismatch))
	}
	return conditions, args
}

// GetAPIKeyModelBreakdown 按 (api_key_id, 模型维度) 聚合 usage_logs，
// 返回按 Key 汇总并按 sortBy 降序截断到 limit 的结果。
//
// 口径与 /admin/dashboard/models 及 user-breakdown 一致：
// cost=total_cost（标准计费）、actual_cost=实扣、account_cost=账号成本；
// 模型维度由 modelSource 决定（requested/upstream/mapping）。
// 名称/邮箱回填失败一律向上返回错误，绝不以空名称伪装成“已删除密钥”。
func (r *usageLogRepository) GetAPIKeyModelBreakdown(
	ctx context.Context,
	startTime, endTime time.Time,
	filters usagestats.UsageLogFilters,
	modelSource, sortBy string,
	limit int,
) (*usagestats.APIKeyModelBreakdownResult, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("limit must be positive")
	}
	source := strings.TrimSpace(modelSource)
	if source == "" {
		source = usagestats.ModelSourceRequested
	}
	if !usagestats.IsValidModelSource(source) {
		return nil, fmt.Errorf("invalid model_source %q", modelSource)
	}
	if filterSource := strings.TrimSpace(filters.ModelFilterSource); filterSource != "" && !usagestats.IsValidModelSource(filterSource) {
		return nil, fmt.Errorf("invalid model filter source %q", filters.ModelFilterSource)
	}
	orderColumn, err := apiKeyModelBreakdownOrderColumn(sortBy)
	if err != nil {
		return nil, err
	}

	conditions := []string{
		"ul.created_at >= $1",
		"ul.created_at < $2",
	}
	args := []any{startTime, endTime}
	conditions, args = appendAPIKeyModelBreakdownFilters(conditions, args, filters)

	modelExpr := resolveModelDimensionExpressionWithAlias(source, "ul")

	// 一次查询同时得到 Key 汇总与完整命中 Key 数：
	// COUNT(*) OVER () 在 GROUP BY 之后、LIMIT 之前求值，即截断前的 Key 总数。
	keyQuery := fmt.Sprintf(`
		SELECT
			ul.api_key_id,
			MAX(ul.user_id) AS user_id,
			COUNT(*) OVER () AS total_keys,
			COUNT(*) AS requests,
			COALESCE(SUM(ul.input_tokens), 0) AS input_tokens,
			COALESCE(SUM(ul.output_tokens), 0) AS output_tokens,
			COALESCE(SUM(ul.cache_creation_tokens), 0) AS cache_creation_tokens,
			COALESCE(SUM(ul.cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(ul.total_cost), 0) AS cost,
			COALESCE(SUM(ul.actual_cost), 0) AS actual_cost,
			COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)), 0) AS account_cost
		FROM usage_logs ul
		%s
		GROUP BY ul.api_key_id
		ORDER BY %s DESC, ul.api_key_id ASC
		LIMIT $%d
	`, buildWhere(conditions), orderColumn, len(args)+1)

	keyRows, err := r.sql.QueryContext(ctx, keyQuery, append(append([]any{}, args...), limit)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = keyRows.Close() }()

	result := &usagestats.APIKeyModelBreakdownResult{
		Keys: make([]usagestats.APIKeyModelBreakdownItem, 0),
	}
	keyIndex := make(map[int64]int)
	for keyRows.Next() {
		var item usagestats.APIKeyModelBreakdownItem
		var totalKeys int64
		if err := keyRows.Scan(
			&item.APIKeyID,
			&item.UserID,
			&totalKeys,
			&item.Requests,
			&item.InputTokens,
			&item.OutputTokens,
			&item.CacheCreationTokens,
			&item.CacheReadTokens,
			&item.TotalTokens,
			&item.Cost,
			&item.ActualCost,
			&item.AccountCost,
		); err != nil {
			return nil, err
		}
		item.Models = make([]usagestats.APIKeyModelBreakdownModel, 0)
		result.TotalKeys = totalKeys
		keyIndex[item.APIKeyID] = len(result.Keys)
		result.Keys = append(result.Keys, item)
	}
	if err := keyRows.Err(); err != nil {
		return nil, err
	}
	if err := keyRows.Close(); err != nil {
		return nil, err
	}

	if len(result.Keys) == 0 {
		return result, nil
	}
	result.Truncated = result.TotalKeys > int64(len(result.Keys))

	keyIDs := make([]int64, 0, len(result.Keys))
	for _, key := range result.Keys {
		keyIDs = append(keyIDs, key.APIKeyID)
	}

	if err := r.attachAPIKeyModelRows(ctx, result, keyIndex, modelExpr, orderColumn, keyIDs, conditions, args); err != nil {
		return nil, err
	}
	if err := r.backfillAPIKeyModelBreakdownNames(ctx, result, keyIDs); err != nil {
		return nil, err
	}
	return result, nil
}

// attachAPIKeyModelRows 拉取截断后每个 Key 下的模型明细。
// 同一排序指标降序，模型名升序做稳定次序。
func (r *usageLogRepository) attachAPIKeyModelRows(
	ctx context.Context,
	result *usagestats.APIKeyModelBreakdownResult,
	keyIndex map[int64]int,
	modelExpr, orderColumn string,
	keyIDs []int64,
	conditions []string,
	args []any,
) error {
	modelConditions := append(append([]string{}, conditions...), fmt.Sprintf("ul.api_key_id = ANY($%d)", len(args)+1))
	query := fmt.Sprintf(`
		SELECT
			ul.api_key_id,
			%s AS model,
			COUNT(*) AS requests,
			COALESCE(SUM(ul.input_tokens), 0) AS input_tokens,
			COALESCE(SUM(ul.output_tokens), 0) AS output_tokens,
			COALESCE(SUM(ul.cache_creation_tokens), 0) AS cache_creation_tokens,
			COALESCE(SUM(ul.cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(ul.input_tokens + ul.output_tokens + ul.cache_creation_tokens + ul.cache_read_tokens), 0) AS total_tokens,
			COALESCE(SUM(ul.total_cost), 0) AS cost,
			COALESCE(SUM(ul.actual_cost), 0) AS actual_cost,
			COALESCE(SUM(COALESCE(ul.account_stats_cost, ul.total_cost) * COALESCE(ul.account_rate_multiplier, 1)), 0) AS account_cost
		FROM usage_logs ul
		%s
		GROUP BY ul.api_key_id, %s
		ORDER BY ul.api_key_id ASC, %s DESC, model ASC
	`, modelExpr, buildWhere(modelConditions), modelExpr, orderColumn)

	modelArgs := append(append([]any{}, args...), pq.Array(keyIDs))
	rows, err := r.sql.QueryContext(ctx, query, modelArgs...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var apiKeyID int64
		var row usagestats.APIKeyModelBreakdownModel
		if err := rows.Scan(
			&apiKeyID,
			&row.Model,
			&row.Requests,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheCreationTokens,
			&row.CacheReadTokens,
			&row.TotalTokens,
			&row.Cost,
			&row.ActualCost,
			&row.AccountCost,
		); err != nil {
			return err
		}
		index, ok := keyIndex[apiKeyID]
		if !ok {
			continue
		}
		result.Keys[index].Models = append(result.Keys[index].Models, row)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for i := range result.Keys {
		result.Keys[i].ModelCount = int64(len(result.Keys[i].Models))
	}
	return nil
}

// backfillAPIKeyModelBreakdownNames 回填 Key 名称/归属用户与用户邮箱。
// 与 usage_log_repo_stats.go 的名称回填一致：主聚合不 JOIN api_keys/users，
// 避免列名歧义；查询失败必须报错，不能把数据库故障展示成一批“已删除”。
func (r *usageLogRepository) backfillAPIKeyModelBreakdownNames(
	ctx context.Context,
	result *usagestats.APIKeyModelBreakdownResult,
	keyIDs []int64,
) error {
	keyRows, err := r.sql.QueryContext(ctx, `SELECT id, name, user_id, deleted_at FROM api_keys WHERE id = ANY($1)`, pq.Array(keyIDs))
	if err != nil {
		return err
	}
	type keyMeta struct {
		name      string
		userID    int64
		deletedAt sql.NullTime
	}
	keyMetaByID := make(map[int64]keyMeta, len(keyIDs))
	for keyRows.Next() {
		var id int64
		var meta keyMeta
		if err := keyRows.Scan(&id, &meta.name, &meta.userID, &meta.deletedAt); err != nil {
			_ = keyRows.Close()
			return err
		}
		keyMetaByID[id] = meta
	}
	if err := keyRows.Err(); err != nil {
		_ = keyRows.Close()
		return err
	}
	if err := keyRows.Close(); err != nil {
		return err
	}

	for i := range result.Keys {
		item := &result.Keys[i]
		meta, ok := keyMetaByID[item.APIKeyID]
		if !ok {
			// 主键行不存在（硬删除或历史数据）：名称留空，前端按 id 展示删除占位。
			continue
		}
		item.APIKeyName = meta.name
		item.APIKeyDeleted = meta.deletedAt.Valid
		if meta.userID > 0 {
			item.UserID = meta.userID
		}
	}

	userIDs := make([]int64, 0, len(result.Keys))
	seenUser := make(map[int64]struct{}, len(result.Keys))
	for _, item := range result.Keys {
		if item.UserID <= 0 {
			continue
		}
		if _, ok := seenUser[item.UserID]; ok {
			continue
		}
		seenUser[item.UserID] = struct{}{}
		userIDs = append(userIDs, item.UserID)
	}
	if len(userIDs) == 0 {
		return nil
	}

	userRows, err := r.sql.QueryContext(ctx, `SELECT id, email, deleted_at FROM users WHERE id = ANY($1)`, pq.Array(userIDs))
	if err != nil {
		return err
	}
	defer func() { _ = userRows.Close() }()
	type userMeta struct {
		email     string
		deletedAt sql.NullTime
	}
	userMetaByID := make(map[int64]userMeta, len(userIDs))
	for userRows.Next() {
		var id int64
		var meta userMeta
		if err := userRows.Scan(&id, &meta.email, &meta.deletedAt); err != nil {
			return err
		}
		userMetaByID[id] = meta
	}
	if err := userRows.Err(); err != nil {
		return err
	}
	for i := range result.Keys {
		meta, ok := userMetaByID[result.Keys[i].UserID]
		if !ok {
			continue
		}
		result.Keys[i].UserEmail = meta.email
		result.Keys[i].UserDeleted = meta.deletedAt.Valid
	}
	return nil
}
