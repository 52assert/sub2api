package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

var intelligenceTestMockColumns = []string{
	"id", "account_id", "account_name", "platform", "model", "reasoning_effort", "prompt",
	"status", "created_at", "started_at", "completed_at", "duration_ms", "output", "error",
	"runner", "runner_version", "effective_model", "artifact_name", "final_message",
	"probe_type", "trigger_source", "verdict", "auto_verdict", "verdict_reason",
	"manual_override", "scheduled_at", "output_preview", "svg_node_count",
}

func expectIntelligenceTestLock(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock\(244, 1\)`).WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestIntelligenceTestRepositoryRejectsFullQueueBeforeInsertion(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectIntelligenceTestLock(mock)
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\).*status IN \('queued', 'running'\)`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(intelligenceTestQueueLimit))
	mock.ExpectRollback()
	err = NewIntelligenceTestRepository(db).Create(context.Background(), &service.IntelligenceTest{})
	require.ErrorIs(t, err, service.ErrIntelligenceTestQueueFull)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryClaimsWithGlobalCapacityAndSkipLocked(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectIntelligenceTestLock(mock)
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)UPDATE intelligence_tests.*status = 'running'.*COUNT\(\*\).*status = 'running'\) < \$1.*FOR UPDATE SKIP LOCKED.*RETURNING`).
		WithArgs(2).
		WillReturnRows(sqlmock.NewRows(intelligenceTestMockColumns).
			AddRow(4, 12, "Test account", "openai", "model", "high", "prompt", "running", now, now, nil, 0, "", "", "codex_cli", "", "", "", "", "pelican", "manual", "unknown", "unknown", "", false, nil, "", 0))
	mock.ExpectCommit()
	item, err := NewIntelligenceTestRepository(db).ClaimNext(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(4), item.ID)
	require.Equal(t, int64(12), item.AccountID)
	require.Equal(t, "Test account", item.AccountName)
	require.NotNil(t, item.StartedAt)
	require.Nil(t, item.CompletedAt)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryEmptyClaimReturnsNil(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectIntelligenceTestLock(mock)
	mock.ExpectQuery("UPDATE intelligence_tests").WithArgs(2).
		WillReturnRows(sqlmock.NewRows(intelligenceTestMockColumns))
	mock.ExpectCommit()
	item, err := NewIntelligenceTestRepository(db).ClaimNext(context.Background())
	require.NoError(t, err)
	require.Nil(t, item)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryFinishCannotOverwriteRecoveredTask(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectIntelligenceTestLock(mock)
	now := time.Now().UTC()
	mock.ExpectExec(`(?s)UPDATE intelligence_tests.*WHERE id = \$1 AND status = 'running'`).
		WithArgs(int64(4), "succeeded", now, int64(123), "<svg/>", "", "", "", "", "", "unknown", "unknown", "", "", 0).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	err = NewIntelligenceTestRepository(db).Finish(context.Background(), &service.IntelligenceTest{
		ID: 4, Status: "succeeded", CompletedAt: &now, DurationMS: 123, Output: "<svg/>",
	})
	require.ErrorIs(t, err, service.ErrIntelligenceTestNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryFinishRollsBackIfRetentionFails(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectIntelligenceTestLock(mock)
	now := time.Now().UTC()
	mock.ExpectExec("UPDATE intelligence_tests").
		WithArgs(int64(4), "succeeded", now, int64(123), "<svg/>", "", "", "", "", "", "pass", "pass", "ok", "SVG", 48).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)DELETE FROM intelligence_tests.*created_at < \$1.*ROW_NUMBER\(\) OVER.*PARTITION BY COALESCE\(account_id, 0\).*rn > \$2`).
		WithArgs(sqlmock.AnyArg(), service.IntelligenceTestMaxRetainedPerAccount).WillReturnError(sql.ErrConnDone)
	mock.ExpectRollback()
	err = NewIntelligenceTestRepository(db).Finish(context.Background(), &service.IntelligenceTest{
		ID: 4, Status: "succeeded", CompletedAt: &now, DurationMS: 123, Output: "<svg/>",
		Verdict: "pass", AutoVerdict: "pass", VerdictReason: "ok", OutputPreview: "SVG", SVGNodeCount: 48,
	})
	require.ErrorIs(t, err, sql.ErrConnDone)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryListOmitsOutputAndFilters72Hours(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)SELECT id, COALESCE\(account_id, 0\).*'' AS output.*WHERE status IN \('queued', 'running'\) OR created_at >= \$1.*ORDER BY created_at DESC, id DESC`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows(intelligenceTestMockColumns).
			AddRow(4, 12, "Test account", "openai", "model", "high", "prompt", "succeeded", now, now, now, 123, "", "", "codex_cli", "", "", "", "", "dingdong", "auto", "pass", "pass", "命中关键词「大狗叫」", false, now, "大狗叫！", 0))
	items, err := NewIntelligenceTestRepository(db).List(context.Background())
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, int64(12), items[0].AccountID)
	require.Equal(t, "Test account", items[0].AccountName)
	require.Empty(t, items[0].Output)
	require.Equal(t, "dingdong", items[0].ProbeType)
	require.Equal(t, "pass", items[0].Verdict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryPersistsAccountNameSnapshot(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectIntelligenceTestLock(mock)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM intelligence_tests`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)INSERT INTO intelligence_tests.*account_id, account_name.*probe_type, trigger_source.*RETURNING`).
		WithArgs(int64(12), "Test account", "openai", "model", "high", "叮咚鸡", "codex_cli", "dingdong", "auto", "unknown", "unknown", now).
		WillReturnRows(sqlmock.NewRows(intelligenceTestMockColumns).
			AddRow(4, 12, "Test account", "openai", "model", "high", "叮咚鸡", "queued", now, nil, nil, 0, "", "", "codex_cli", "", "", "", "", "dingdong", "auto", "unknown", "unknown", "", false, now, "", 0))
	mock.ExpectCommit()
	item := &service.IntelligenceTest{
		AccountID: 12, AccountName: "Test account", Platform: "openai", Model: "model", ReasoningEffort: "high",
		Prompt: "叮咚鸡", ProbeType: "dingdong", TriggerSource: "auto", ScheduledAt: &now,
	}
	require.NoError(t, NewIntelligenceTestRepository(db).Create(context.Background(), item))
	require.Equal(t, "Test account", item.AccountName)
	require.Equal(t, int64(4), item.ID)
	require.Equal(t, service.IntelligenceTestRunnerCodex, item.Runner)
	require.Equal(t, "dingdong", item.ProbeType)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryDetailIncludesAccountNameAndOutput(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)SELECT id, COALESCE\(account_id, 0\), account_name.*FROM intelligence_tests WHERE id = \$1`).
		WithArgs(int64(4)).
		WillReturnRows(sqlmock.NewRows(intelligenceTestMockColumns).
			AddRow(4, 0, "Deleted account snapshot", "openai", "model", "high", "prompt", "succeeded", now, now, now, 123, "<svg/>", "", "codex_cli", "", "", "", "", "pelican", "manual", "fail", "fail", "low detail", true, nil, "SVG", 8))
	item, err := NewIntelligenceTestRepository(db).GetByID(context.Background(), 4)
	require.NoError(t, err)
	require.Equal(t, "Deleted account snapshot", item.AccountName)
	require.Equal(t, "<svg/>", item.Output)
	require.Zero(t, item.AccountID)
	require.True(t, item.ManualOverride)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestIntelligenceTestRepositoryRecoveryKeepsOnly72HourRetention(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectIntelligenceTestLock(mock)
	cutoff := time.Now().UTC().Add(-time.Hour)
	mock.ExpectExec(`(?s)UPDATE intelligence_tests.*status = 'failed'.*verdict = 'fail'.*WHERE status = 'running' AND started_at < \$1`).
		WithArgs(cutoff).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)DELETE FROM intelligence_tests.*created_at < \$1.*ROW_NUMBER\(\) OVER.*rn > \$2`).
		WithArgs(sqlmock.AnyArg(), service.IntelligenceTestMaxRetainedPerAccount).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, NewIntelligenceTestRepository(db).RecoverInterrupted(context.Background(), cutoff))
	require.NoError(t, mock.ExpectationsWereMet())
}
