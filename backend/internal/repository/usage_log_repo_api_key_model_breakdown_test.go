//go:build unit

package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

var apiKeyModelBreakdownKeyColumns = []string{
	"api_key_id", "user_id", "total_keys", "requests", "input_tokens", "output_tokens",
	"cache_creation_tokens", "cache_read_tokens", "total_tokens", "cost", "actual_cost", "account_cost",
}

var apiKeyModelBreakdownModelColumns = []string{
	"api_key_id", "model", "requests", "input_tokens", "output_tokens",
	"cache_creation_tokens", "cache_read_tokens", "total_tokens", "cost", "actual_cost", "account_cost",
}

func TestGetAPIKeyModelBreakdownAggregatesAndBackfillsNames(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	deletedAt := start

	mock.ExpectQuery(regexp.QuoteMeta("COUNT(*) OVER () AS total_keys")).
		WithArgs(start, end, 50).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns).
			AddRow(int64(11), int64(7), int64(2), int64(3), int64(100), int64(40), int64(5), int64(6), int64(151), 0.11, 0.12, 0.13).
			AddRow(int64(12), int64(8), int64(2), int64(1), int64(10), int64(4), int64(0), int64(0), int64(14), 0.01, 0.02, 0.03))

	mock.ExpectQuery(regexp.QuoteMeta("GROUP BY ul.api_key_id,")).
		WithArgs(start, end, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownModelColumns).
			AddRow(int64(11), "model-a", int64(2), int64(80), int64(30), int64(4), int64(5), int64(119), 0.08, 0.09, 0.10).
			AddRow(int64(11), "model-b", int64(1), int64(20), int64(10), int64(1), int64(1), int64(32), 0.03, 0.03, 0.03).
			AddRow(int64(12), "model-c", int64(1), int64(10), int64(4), int64(0), int64(0), int64(14), 0.01, 0.02, 0.03))

	mock.ExpectQuery(regexp.QuoteMeta("FROM api_keys WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "user_id", "deleted_at"}).
			AddRow(int64(11), "key-eleven", int64(7), nil).
			AddRow(int64(12), "key-twelve", int64(8), deletedAt))

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, email, deleted_at FROM users WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "deleted_at"}).
			AddRow(int64(7), "seven@test.com", nil).
			AddRow(int64(8), "eight@test.com", deletedAt))

	result, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, "actual_cost", 50)
	require.NoError(t, err)
	require.Len(t, result.Keys, 2)
	require.Equal(t, int64(2), result.TotalKeys)
	require.False(t, result.Truncated)

	key := result.Keys[0]
	require.Equal(t, int64(11), key.APIKeyID)
	require.Equal(t, "key-eleven", key.APIKeyName)
	require.False(t, key.APIKeyDeleted)
	require.Equal(t, int64(7), key.UserID)
	require.Equal(t, "seven@test.com", key.UserEmail)
	require.False(t, key.UserDeleted)
	require.Equal(t, int64(3), key.Requests)
	require.Equal(t, int64(151), key.TotalTokens)
	require.Equal(t, 0.12, key.ActualCost)
	require.Equal(t, 0.13, key.AccountCost)
	require.Equal(t, int64(2), key.ModelCount)
	require.Len(t, key.Models, 2)
	require.Equal(t, "model-a", key.Models[0].Model)
	require.Equal(t, 0.09, key.Models[0].ActualCost)
	require.Equal(t, 0.10, key.Models[0].AccountCost)

	second := result.Keys[1]
	require.Equal(t, "key-twelve", second.APIKeyName)
	require.True(t, second.APIKeyDeleted)
	require.True(t, second.UserDeleted)
	require.Equal(t, "eight@test.com", second.UserEmail)
	require.Equal(t, int64(1), second.ModelCount)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownModelSources(t *testing.T) {
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	cases := []struct {
		source string
		expr   string
	}{
		{usagestats.ModelSourceRequested, "COALESCE(NULLIF(TRIM(ul.requested_model), ''), ul.model)"},
		{usagestats.ModelSourceUpstream, "COALESCE(NULLIF(TRIM(ul.upstream_model), ''), ul.model)"},
		{usagestats.ModelSourceMapping, "(COALESCE(NULLIF(TRIM(ul.requested_model), ''), ul.model) || ' -> ' || COALESCE(NULLIF(TRIM(ul.upstream_model), ''), ul.model))"},
	}

	for _, tc := range cases {
		t.Run(tc.source, func(t *testing.T) {
			db, mock := newSQLMock(t)
			repo := &usageLogRepository{sql: db}

			mock.ExpectQuery(regexp.QuoteMeta("COUNT(*) OVER () AS total_keys")).
				WithArgs(start, end, 10).
				WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns).
					AddRow(int64(11), int64(7), int64(1), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01))

			mock.ExpectQuery(regexp.QuoteMeta(tc.expr)).
				WithArgs(start, end, sqlmock.AnyArg()).
				WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownModelColumns))

			mock.ExpectQuery(regexp.QuoteMeta("FROM api_keys WHERE id = ANY($1)")).
				WithArgs(sqlmock.AnyArg()).
				WillReturnRows(sqlmock.NewRows([]string{"id", "name", "user_id", "deleted_at"}).
					AddRow(int64(11), "key-eleven", int64(7), nil))

			mock.ExpectQuery(regexp.QuoteMeta("SELECT id, email, deleted_at FROM users WHERE id = ANY($1)")).
				WithArgs(sqlmock.AnyArg()).
				WillReturnRows(sqlmock.NewRows([]string{"id", "email", "deleted_at"}).
					AddRow(int64(7), "seven@test.com", nil))

			_, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, tc.source, "actual_cost", 10)
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestGetAPIKeyModelBreakdownBuildsAllFilters(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	requestType := int16(service.RequestTypeStream)
	billingType := int8(1)
	mismatch := true
	native := true

	expected := regexp.MustCompile(`ul\.user_id = \$3.*ul\.api_key_id = \$4.*ul\.account_id = \$5.*ul\.group_id = \$6.*ul\.requested_model.*ul\.request_type = \$8.*ul\.native_compaction_v2 = \$9.*ul\.billing_type = \$10.*ul\.billing_mode = \$11.*ul\.upstream_model_mismatch IS TRUE`)
	mock.ExpectQuery(expected.String()).
		WithArgs(start, end, int64(7), int64(8), int64(9), int64(10), "claude-x", requestType, native, int16(billingType), "token", 10).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns))

	result, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{
		UserID:                7,
		APIKeyID:              8,
		AccountID:             9,
		GroupID:               10,
		Model:                 "claude-x",
		ModelFilterSource:     usagestats.ModelSourceRequested,
		RequestType:           &requestType,
		NativeCompactionV2:    &native,
		BillingType:           &billingType,
		BillingMode:           "token",
		UpstreamModelMismatch: &mismatch,
	}, usagestats.ModelSourceRequested, "actual_cost", 10)

	require.NoError(t, err)
	require.Empty(t, result.Keys)
	require.Equal(t, int64(0), result.TotalKeys)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownModelFilterStaysRequested(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	// 聚合维度是 upstream，但 model 过滤必须按 requested 匹配共享筛选栏的模型名。
	mock.ExpectQuery(regexp.QuoteMeta("COALESCE(NULLIF(TRIM(ul.requested_model), ''), ul.model) = $3")).
		WithArgs(start, end, "claude-x", 10).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns).
			AddRow(int64(11), int64(7), int64(1), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01))

	mock.ExpectQuery(regexp.QuoteMeta("COALESCE(NULLIF(TRIM(ul.upstream_model), ''), ul.model) AS model")).
		WithArgs(start, end, "claude-x", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownModelColumns))

	mock.ExpectQuery(regexp.QuoteMeta("FROM api_keys WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "user_id", "deleted_at"}).
			AddRow(int64(11), "key-eleven", int64(7), nil))

	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, email, deleted_at FROM users WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "deleted_at"}).
			AddRow(int64(7), "seven@test.com", nil))

	_, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{
		Model:             "claude-x",
		ModelFilterSource: usagestats.ModelSourceRequested,
	}, usagestats.ModelSourceUpstream, "actual_cost", 10)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownSortAllowlist(t *testing.T) {
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	for _, sortBy := range []string{"actual_cost", "account_cost", "cost", "total_tokens", "requests"} {
		t.Run(sortBy, func(t *testing.T) {
			db, mock := newSQLMock(t)
			repo := &usageLogRepository{sql: db}
			mock.ExpectQuery(regexp.QuoteMeta("ORDER BY "+sortBy+" DESC")).
				WithArgs(start, end, 10).
				WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns))
			_, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, sortBy, 10)
			require.NoError(t, err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}

	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	_, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, "input_tokens", 10)
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownRejectsInvalidInputWithoutQuery(t *testing.T) {
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	_, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, "actual_cost", 0)
	require.Error(t, err)

	_, err = repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, "bogus", "actual_cost", 10)
	require.Error(t, err)

	_, err = repo.GetAPIKeyModelBreakdown(context.Background(), start, end,
		usagestats.UsageLogFilters{Model: "x", ModelFilterSource: "bogus"}, usagestats.ModelSourceRequested, "actual_cost", 10)
	require.Error(t, err)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownTruncatesAndReportsTotalKeys(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	mock.ExpectQuery(regexp.QuoteMeta("COUNT(*) OVER () AS total_keys")).
		WithArgs(start, end, 2).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns).
			AddRow(int64(11), int64(7), int64(5), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01).
			AddRow(int64(12), int64(8), int64(5), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01))
	mock.ExpectQuery(regexp.QuoteMeta("GROUP BY ul.api_key_id,")).
		WithArgs(start, end, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownModelColumns))
	mock.ExpectQuery(regexp.QuoteMeta("FROM api_keys WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "user_id", "deleted_at"}).
			AddRow(int64(11), "key-eleven", int64(7), nil).
			AddRow(int64(12), "key-twelve", int64(8), nil))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, email, deleted_at FROM users WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "deleted_at"}).
			AddRow(int64(7), "seven@test.com", nil).
			AddRow(int64(8), "eight@test.com", nil))

	result, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, "actual_cost", 2)
	require.NoError(t, err)
	require.Equal(t, int64(5), result.TotalKeys)
	require.Len(t, result.Keys, 2)
	require.True(t, result.Truncated)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownKeepsDeletedAndMissingKeys(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	deletedAt := start

	mock.ExpectQuery(regexp.QuoteMeta("COUNT(*) OVER () AS total_keys")).
		WithArgs(start, end, 10).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns).
			AddRow(int64(11), int64(7), int64(2), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01).
			AddRow(int64(99), int64(7), int64(2), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01))
	mock.ExpectQuery(regexp.QuoteMeta("GROUP BY ul.api_key_id,")).
		WithArgs(start, end, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownModelColumns))
	// 只返回软删除的 11；99 在 api_keys 中不存在（历史数据/硬删除残留）。
	mock.ExpectQuery(regexp.QuoteMeta("FROM api_keys WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "user_id", "deleted_at"}).
			AddRow(int64(11), "key-eleven", int64(7), deletedAt))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id, email, deleted_at FROM users WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "email", "deleted_at"}).
			AddRow(int64(7), "seven@test.com", nil))

	result, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, "actual_cost", 10)
	require.NoError(t, err)
	require.Len(t, result.Keys, 2)

	require.Equal(t, "key-eleven", result.Keys[0].APIKeyName)
	require.True(t, result.Keys[0].APIKeyDeleted)
	require.Equal(t, "seven@test.com", result.Keys[0].UserEmail)

	require.Equal(t, int64(99), result.Keys[1].APIKeyID)
	require.Empty(t, result.Keys[1].APIKeyName)
	require.False(t, result.Keys[1].APIKeyDeleted)
	require.Equal(t, "seven@test.com", result.Keys[1].UserEmail)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownNameBackfillErrorPropagates(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	mock.ExpectQuery(regexp.QuoteMeta("COUNT(*) OVER () AS total_keys")).
		WithArgs(start, end, 10).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns).
			AddRow(int64(11), int64(7), int64(1), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01))
	mock.ExpectQuery(regexp.QuoteMeta("GROUP BY ul.api_key_id,")).
		WithArgs(start, end, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownModelColumns))
	mock.ExpectQuery(regexp.QuoteMeta("FROM api_keys WHERE id = ANY($1)")).
		WithArgs(sqlmock.AnyArg()).
		WillReturnError(context.DeadlineExceeded)

	_, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, "actual_cost", 10)
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetAPIKeyModelBreakdownModelQueryErrorPropagates(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)

	mock.ExpectQuery(regexp.QuoteMeta("COUNT(*) OVER () AS total_keys")).
		WithArgs(start, end, 10).
		WillReturnRows(sqlmock.NewRows(apiKeyModelBreakdownKeyColumns).
			AddRow(int64(11), int64(7), int64(1), int64(1), int64(1), int64(1), int64(0), int64(0), int64(2), 0.01, 0.01, 0.01))
	mock.ExpectQuery(regexp.QuoteMeta("GROUP BY ul.api_key_id,")).
		WithArgs(start, end, sqlmock.AnyArg()).
		WillReturnError(context.DeadlineExceeded)

	_, err := repo.GetAPIKeyModelBreakdown(context.Background(), start, end, usagestats.UsageLogFilters{}, usagestats.ModelSourceRequested, "actual_cost", 10)
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
