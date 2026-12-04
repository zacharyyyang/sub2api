package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type apiKeyModelBreakdownRepoCapture struct {
	service.UsageLogRepository
	capturedStart   time.Time
	capturedEnd     time.Time
	capturedFilters usagestats.UsageLogFilters
	capturedSource  string
	capturedSortBy  string
	capturedLimit   int
	called          bool
	result          *usagestats.APIKeyModelBreakdownResult
	err             error
}

func (r *apiKeyModelBreakdownRepoCapture) GetAPIKeyModelBreakdown(
	_ context.Context, startTime, endTime time.Time,
	filters usagestats.UsageLogFilters, modelSource, sortBy string, limit int,
) (*usagestats.APIKeyModelBreakdownResult, error) {
	r.called = true
	r.capturedStart = startTime
	r.capturedEnd = endTime
	r.capturedFilters = filters
	r.capturedSource = modelSource
	r.capturedSortBy = sortBy
	r.capturedLimit = limit
	if r.err != nil {
		return nil, r.err
	}
	if r.result != nil {
		return r.result, nil
	}
	return &usagestats.APIKeyModelBreakdownResult{
		Keys:      []usagestats.APIKeyModelBreakdownItem{},
		TotalKeys: 0,
	}, nil
}

func newAPIKeyModelBreakdownRouter(repo *apiKeyModelBreakdownRepoCapture) *gin.Engine {
	gin.SetMode(gin.TestMode)
	svc := service.NewDashboardService(repo, nil, nil, nil)
	h := NewDashboardHandler(svc, nil)
	router := gin.New()
	router.GET("/admin/dashboard/api-key-model-breakdown", h.GetAPIKeyModelBreakdown)
	return router
}

type apiKeyModelBreakdownAPIResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Keys        []usagestats.APIKeyModelBreakdownItem `json:"keys"`
		TotalKeys   int64                                 `json:"total_keys"`
		Truncated   bool                                  `json:"truncated"`
		StartDate   string                                `json:"start_date"`
		EndDate     string                                `json:"end_date"`
		ModelSource string                                `json:"model_source"`
		SortBy      string                                `json:"sort_by"`
		Limit       int                                   `json:"limit"`
	} `json:"data"`
}

func TestGetAPIKeyModelBreakdownDefaults(t *testing.T) {
	repo := &apiKeyModelBreakdownRepoCapture{}
	router := newAPIKeyModelBreakdownRouter(repo)

	req := httptest.NewRequest(http.MethodGet,
		"/admin/dashboard/api-key-model-breakdown?start_date=2026-07-01&end_date=2026-07-02", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, repo.called)
	require.Equal(t, usagestats.ModelSourceRequested, repo.capturedSource)
	require.Equal(t, "actual_cost", repo.capturedSortBy)
	require.Equal(t, 50, repo.capturedLimit)
	require.Equal(t, "2026-07-01", repo.capturedStart.Format("2006-01-02"))
	require.Equal(t, "2026-07-03", repo.capturedEnd.Format("2006-01-02"))

	var payload apiKeyModelBreakdownAPIResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.Equal(t, 0, payload.Code)
	require.Equal(t, "requested", payload.Data.ModelSource)
	require.Equal(t, "actual_cost", payload.Data.SortBy)
	require.Equal(t, 50, payload.Data.Limit)
	require.Equal(t, "2026-07-01", payload.Data.StartDate)
	require.Equal(t, "2026-07-02", payload.Data.EndDate)
	require.False(t, payload.Data.Truncated)
	require.NotNil(t, payload.Data.Keys)
	require.Empty(t, payload.Data.Keys)
}

func TestGetAPIKeyModelBreakdownCapturesAllFilters(t *testing.T) {
	repo := &apiKeyModelBreakdownRepoCapture{}
	router := newAPIKeyModelBreakdownRouter(repo)

	req := httptest.NewRequest(http.MethodGet,
		"/admin/dashboard/api-key-model-breakdown"+
			"?start_date=2026-07-01&end_date=2026-07-02&timezone=Asia%2FShanghai"+
			"&model_source=upstream&user_id=7&api_key_id=8&account_id=9&group_id=10"+
			"&model=claude-opus-4-6&request_type=stream&native_compaction_v2=true"+
			"&billing_type=1&billing_mode=token&upstream_model_mismatch=false"+
			"&sort_by=account_cost&limit=200", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "upstream", repo.capturedSource)
	require.Equal(t, "account_cost", repo.capturedSortBy)
	require.Equal(t, 200, repo.capturedLimit)
	require.Equal(t, int64(7), repo.capturedFilters.UserID)
	require.Equal(t, int64(8), repo.capturedFilters.APIKeyID)
	require.Equal(t, int64(9), repo.capturedFilters.AccountID)
	require.Equal(t, int64(10), repo.capturedFilters.GroupID)
	require.Equal(t, "claude-opus-4-6", repo.capturedFilters.Model)
	// model 过滤固定 requested（与 /api/v1/admin/usage 共享语义），聚合维度仍是 upstream
	require.Equal(t, usagestats.ModelSourceRequested, repo.capturedFilters.ModelFilterSource)
	require.NotNil(t, repo.capturedFilters.RequestType)
	require.Equal(t, int16(service.RequestTypeStream), *repo.capturedFilters.RequestType)
	require.Nil(t, repo.capturedFilters.Stream)
	require.NotNil(t, repo.capturedFilters.NativeCompactionV2)
	require.True(t, *repo.capturedFilters.NativeCompactionV2)
	require.NotNil(t, repo.capturedFilters.BillingType)
	require.Equal(t, int8(1), *repo.capturedFilters.BillingType)
	require.Equal(t, "token", repo.capturedFilters.BillingMode)
	require.NotNil(t, repo.capturedFilters.UpstreamModelMismatch)
	require.False(t, *repo.capturedFilters.UpstreamModelMismatch)
}

func TestGetAPIKeyModelBreakdownEndBoundaryIsDSTSafe(t *testing.T) {
	repo := &apiKeyModelBreakdownRepoCapture{}
	router := newAPIKeyModelBreakdownRouter(repo)

	// 2026-03-08 美国进入夏令时；AddDate 得到的次日 00:00 必须保持本地零点。
	req := httptest.NewRequest(http.MethodGet,
		"/admin/dashboard/api-key-model-breakdown?start_date=2026-03-07&end_date=2026-03-08&timezone=America%2FNew_York", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, 0, repo.capturedEnd.Hour())
	require.Equal(t, 0, repo.capturedEnd.Minute())
	require.Equal(t, "2026-03-09", repo.capturedEnd.Format("2006-01-02"))

	var payload apiKeyModelBreakdownAPIResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.Equal(t, "2026-03-08", payload.Data.EndDate)
}

func TestGetAPIKeyModelBreakdownReturnsTruncationMetadata(t *testing.T) {
	repo := &apiKeyModelBreakdownRepoCapture{
		result: &usagestats.APIKeyModelBreakdownResult{
			Keys: []usagestats.APIKeyModelBreakdownItem{
				{
					APIKeyID:   11,
					APIKeyName: "key-eleven",
					ModelCount: 1,
					Models: []usagestats.APIKeyModelBreakdownModel{
						{Model: "model-a", Requests: 2},
					},
				},
			},
			TotalKeys: 9,
			Truncated: true,
		},
	}
	router := newAPIKeyModelBreakdownRouter(repo)

	req := httptest.NewRequest(http.MethodGet,
		"/admin/dashboard/api-key-model-breakdown?start_date=2026-07-01&end_date=2026-07-02&limit=1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var payload apiKeyModelBreakdownAPIResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.True(t, payload.Data.Truncated)
	require.Equal(t, int64(9), payload.Data.TotalKeys)
	require.Len(t, payload.Data.Keys, 1)
	require.Len(t, payload.Data.Keys[0].Models, 1)
}

func TestGetAPIKeyModelBreakdownRejectsInvalidParams(t *testing.T) {
	cases := []struct {
		name  string
		query string
	}{
		{"bad start_date", "start_date=2026-13-01&end_date=2026-07-02"},
		{"bad end_date", "start_date=2026-07-01&end_date=not-a-date"},
		{"inverted range", "start_date=2026-07-03&end_date=2026-07-02"},
		{"bad timezone", "start_date=2026-07-01&end_date=2026-07-02&timezone=Mars%2FBase"},
		{"bad model_source", "model_source=foobar"},
		{"bad sort_by", "sort_by=input_tokens"},
		{"limit zero", "limit=0"},
		{"limit negative", "limit=-3"},
		{"limit too large", "limit=501"},
		{"limit not number", "limit=abc"},
		{"bad user_id", "user_id=abc"},
		{"negative user_id", "user_id=-1"},
		{"bad api_key_id", "api_key_id=abc"},
		{"bad account_id", "account_id=abc"},
		{"bad group_id", "group_id=abc"},
		{"bad request_type", "request_type=foobar"},
		{"bad stream", "stream=maybe"},
		{"bad native_compaction_v2", "native_compaction_v2=maybe"},
		{"bad billing_type", "billing_type=999"},
		{"bad billing_mode", "billing_mode=foobar"},
		{"bad upstream_model_mismatch", "upstream_model_mismatch=maybe"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &apiKeyModelBreakdownRepoCapture{}
			router := newAPIKeyModelBreakdownRouter(repo)

			req := httptest.NewRequest(http.MethodGet, "/admin/dashboard/api-key-model-breakdown?"+tc.query, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			require.Equal(t, http.StatusBadRequest, w.Code, "query: %s body: %s", tc.query, w.Body.String())
			require.False(t, repo.called, "invalid params must not reach the repository")
		})
	}
}

func TestGetAPIKeyModelBreakdownRepositoryErrorReturns500(t *testing.T) {
	repo := &apiKeyModelBreakdownRepoCapture{err: context.DeadlineExceeded}
	router := newAPIKeyModelBreakdownRouter(repo)

	req := httptest.NewRequest(http.MethodGet,
		"/admin/dashboard/api-key-model-breakdown?start_date=2026-07-01&end_date=2026-07-02", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.Contains(t, w.Body.String(), "Failed to get API key model breakdown")
}
