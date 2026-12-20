package admin

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newForecastResetTestRouter(t *testing.T) (*gin.Engine, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	svc := service.NewCustomCodexForecastResetService(db, nil, nil)
	h := &SettingHandler{}
	h.SetCustomCodexForecastResetService(svc)
	r := gin.New()
	r.GET("/api/v1/admin/settings/codex-auto-reset", h.GetCodexAutoResetSettings)
	r.PUT("/api/v1/admin/settings/codex-auto-reset", h.UpdateCodexAutoResetSettings)
	r.POST("/api/v1/admin/settings/codex-auto-reset/run", h.RunCodexAutoResetNow)
	return r, mock
}

func TestAdminCodexAutoResetHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r, mock := newForecastResetTestRouter(t)
	now := time.Now().UTC()
	columns := []string{"enabled", "last_reset_at", "last_checked_at", "next_check_at", "last_error", "last_summary"}

	// GET state
	mock.ExpectQuery(`SELECT\s+enabled,last_reset_at,last_checked_at,next_check_at,last_error,last_summary\s+FROM custom_codex_forecast_reset_state WHERE id=1`).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(false, now.Add(-time.Hour), nil, nil, "", []byte(`{}`)))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings/codex-auto-reset", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"enabled":false`)

	// PUT requires enabled
	badW := httptest.NewRecorder()
	r.ServeHTTP(badW, httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings/codex-auto-reset", bytes.NewBufferString(`{}`)))
	require.Equal(t, http.StatusBadRequest, badW.Code)

	// PUT enables and reloads state
	mock.ExpectExec(`UPDATE custom_codex_forecast_reset_state\s+SET enabled=\$1`).
		WithArgs(true).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT\s+enabled,last_reset_at,last_checked_at,next_check_at,last_error,last_summary\s+FROM custom_codex_forecast_reset_state WHERE id=1`).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(true, now.Add(-time.Hour), now, now.Add(time.Hour), "", []byte(`{"accounts_total":1}`)))
	okW := httptest.NewRecorder()
	r.ServeHTTP(okW, httptest.NewRequest(http.MethodPut, "/api/v1/admin/settings/codex-auto-reset", bytes.NewBufferString(`{"enabled":true}`)))
	require.Equal(t, http.StatusOK, okW.Code)
	require.Contains(t, okW.Body.String(), `"enabled":true`)

	// POST run while disabled returns bad request
	mock.ExpectExec(`UPDATE custom_codex_forecast_reset_state\s+SET next_check_at=NOW\(\)`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	runW := httptest.NewRecorder()
	r.ServeHTTP(runW, httptest.NewRequest(http.MethodPost, "/api/v1/admin/settings/codex-auto-reset/run", nil))
	require.Equal(t, http.StatusBadRequest, runW.Code)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAdminCodexAutoResetHandlersUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &SettingHandler{}
	r := gin.New()
	r.GET("/api/v1/admin/settings/codex-auto-reset", h.GetCodexAutoResetSettings)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/settings/codex-auto-reset", nil))
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
}
