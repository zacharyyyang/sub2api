package admin

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

const (
	defaultAPIKeyModelBreakdownLimit = 50
	maxAPIKeyModelBreakdownLimit     = 500
)

var apiKeyModelBreakdownSortByAllowlist = map[string]struct{}{
	"actual_cost":  {},
	"account_cost": {},
	"cost":         {},
	"total_tokens": {},
	"requests":     {},
}

// parseTimeRangeStrict 与 parseTimeRange 使用相同的半开区间 [start, end) 口径，
// 但非法日期/时区直接返回错误（400），不静默回退默认范围。
func parseTimeRangeStrict(c *gin.Context) (time.Time, time.Time, error) {
	userTZ := strings.TrimSpace(c.Query("timezone"))
	if userTZ != "" {
		if _, err := time.LoadLocation(userTZ); err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("Invalid timezone %q", userTZ)
		}
	}

	now := timezone.NowInUserLocation(userTZ)
	var startTime, endTime time.Time

	if raw := strings.TrimSpace(c.Query("start_date")); raw != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", raw, userTZ)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("Invalid start_date, use YYYY-MM-DD")
		}
		startTime = t
	} else {
		startTime = timezone.StartOfDayInUserLocation(now.AddDate(0, 0, -7), userTZ)
	}

	if raw := strings.TrimSpace(c.Query("end_date")); raw != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", raw, userTZ)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("Invalid end_date, use YYYY-MM-DD")
		}
		// AddDate 保持本地日历时序，避免夏令时切换日 24h 边界偏移。
		endTime = t.AddDate(0, 0, 1)
	} else {
		endTime = timezone.StartOfDayInUserLocation(now.AddDate(0, 0, 1), userTZ)
	}

	if !endTime.After(startTime) {
		return time.Time{}, time.Time{}, fmt.Errorf("start_date must not be after end_date")
	}

	return startTime, endTime, nil
}

// parsePositiveInt64Query 严格要求：缺省=0（不过滤），出现但非法或非正数=错误。
func parsePositiveInt64Query(c *gin.Context, name string) (int64, error) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("Invalid %s", name)
	}
	return value, nil
}

// GetAPIKeyModelBreakdown handles per-API-key × model usage aggregation.
// GET /api/v1/admin/dashboard/api-key-model-breakdown
// Query params: start_date, end_date, timezone, model_source,
// user_id, api_key_id, account_id, group_id, model, request_type, stream,
// native_compaction_v2, billing_type, billing_mode, upstream_model_mismatch,
// sort_by, limit.
func (h *DashboardHandler) GetAPIKeyModelBreakdown(c *gin.Context) {
	startTime, endTime, err := parseTimeRangeStrict(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	userID, err := parsePositiveInt64Query(c, "user_id")
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	apiKeyID, err := parsePositiveInt64Query(c, "api_key_id")
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	accountID, err := parsePositiveInt64Query(c, "account_id")
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	groupID, err := parsePositiveInt64Query(c, "group_id")
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	modelSource := strings.TrimSpace(c.Query("model_source"))
	if modelSource == "" {
		modelSource = usagestats.ModelSourceRequested
	}
	if !usagestats.IsValidModelSource(modelSource) {
		response.BadRequest(c, "Invalid model_source, use requested/upstream/mapping")
		return
	}

	var requestType *int16
	var stream *bool
	if raw := strings.TrimSpace(c.Query("request_type")); raw != "" {
		parsed, parseErr := service.ParseUsageRequestType(raw)
		if parseErr != nil {
			response.BadRequest(c, parseErr.Error())
			return
		}
		value := int16(parsed)
		requestType = &value
	} else if raw := strings.TrimSpace(c.Query("stream")); raw != "" {
		value, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			response.BadRequest(c, "Invalid stream value, use true or false")
			return
		}
		stream = &value
	}

	nativeCompactionV2, err := parseOptionalBoolDashboardFilter(c, "native_compaction_v2")
	if err != nil {
		response.BadRequest(c, "Invalid native_compaction_v2 value, use true or false")
		return
	}
	upstreamModelMismatch, err := parseOptionalBoolDashboardFilter(c, "upstream_model_mismatch")
	if err != nil {
		response.BadRequest(c, "Invalid upstream_model_mismatch value, use true or false")
		return
	}

	var billingType *int8
	if raw := strings.TrimSpace(c.Query("billing_type")); raw != "" {
		value, parseErr := strconv.ParseInt(raw, 10, 8)
		if parseErr != nil {
			response.BadRequest(c, "Invalid billing_type")
			return
		}
		bt := int8(value)
		billingType = &bt
	}

	billingMode := strings.TrimSpace(c.Query("billing_mode"))
	if billingMode != "" && !service.BillingMode(billingMode).IsValidUsageFilter() {
		response.BadRequest(c, "Invalid billing_mode, use token/per_request/image/video")
		return
	}

	sortBy := strings.TrimSpace(c.Query("sort_by"))
	if sortBy == "" {
		sortBy = "actual_cost"
	}
	if _, ok := apiKeyModelBreakdownSortByAllowlist[sortBy]; !ok {
		response.BadRequest(c, "Invalid sort_by, use actual_cost/account_cost/cost/total_tokens/requests")
		return
	}

	limit := defaultAPIKeyModelBreakdownLimit
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		value, parseErr := strconv.Atoi(raw)
		if parseErr != nil || value <= 0 || value > maxAPIKeyModelBreakdownLimit {
			response.BadRequest(c, "Invalid limit, use an integer between 1 and 500")
			return
		}
		limit = value
	}

	// /admin/usage 共享筛选栏的 model 值来自 requested 口径的模型列表，
	// /api/v1/admin/usage 也固定按 requested 过滤；因此 model 过滤必须固定
	// requested，聚合维度仍由 model_source 决定。
	filters := usagestats.UsageLogFilters{
		UserID:                userID,
		APIKeyID:              apiKeyID,
		AccountID:             accountID,
		GroupID:               groupID,
		Model:                 strings.TrimSpace(c.Query("model")),
		ModelFilterSource:     usagestats.ModelSourceRequested,
		RequestType:           requestType,
		Stream:                stream,
		NativeCompactionV2:    nativeCompactionV2,
		BillingType:           billingType,
		BillingMode:           billingMode,
		UpstreamModelMismatch: upstreamModelMismatch,
	}

	result, err := h.dashboardService.GetAPIKeyModelBreakdown(
		c.Request.Context(), startTime, endTime, filters, modelSource, sortBy, limit,
	)
	if err != nil {
		response.Error(c, 500, "Failed to get API key model breakdown")
		return
	}
	if result == nil {
		response.Error(c, 500, "Failed to get API key model breakdown: empty result")
		return
	}

	response.Success(c, gin.H{
		"keys":         result.Keys,
		"total_keys":   result.TotalKeys,
		"truncated":    result.Truncated,
		"start_date":   startTime.Format("2006-01-02"),
		"end_date":     endTime.AddDate(0, 0, -1).Format("2006-01-02"),
		"model_source": modelSource,
		"sort_by":      sortBy,
		"limit":        limit,
	})
}
