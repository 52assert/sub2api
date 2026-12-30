//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type intelligenceHandlerRepo struct {
	record   *service.IntelligenceTest
	settings service.IntelligenceTestScheduleSettings
	subRows  []service.IntelligenceTestSubscriberTargetRow
	admRows  []service.IntelligenceTestAdminTargetRow
}

func newIntelligenceHandlerRepo() *intelligenceHandlerRepo {
	return &intelligenceHandlerRepo{
		settings: service.DefaultIntelligenceTestScheduleSettings(),
	}
}

func (r *intelligenceHandlerRepo) Create(_ context.Context, record *service.IntelligenceTest) error {
	record.ID = 1
	record.CreatedAt = time.Now().UTC()
	cp := *record
	r.record = &cp
	return nil
}
func (*intelligenceHandlerRepo) ClaimNext(context.Context) (*service.IntelligenceTest, error) {
	return nil, nil
}
func (*intelligenceHandlerRepo) Finish(context.Context, *service.IntelligenceTest) error { return nil }
func (r *intelligenceHandlerRepo) List(context.Context) ([]*service.IntelligenceTest, error) {
	if r.record == nil {
		return []*service.IntelligenceTest{}, nil
	}
	cp := *r.record
	return []*service.IntelligenceTest{&cp}, nil
}
func (r *intelligenceHandlerRepo) GetByID(context.Context, int64) (*service.IntelligenceTest, error) {
	if r.record == nil {
		return nil, service.ErrIntelligenceTestNotFound
	}
	cp := *r.record
	return &cp, nil
}
func (*intelligenceHandlerRepo) RecoverInterrupted(context.Context, time.Time) error { return nil }

func (r *intelligenceHandlerRepo) GetSettings(context.Context) (service.IntelligenceTestScheduleSettings, error) {
	return r.settings, nil
}
func (r *intelligenceHandlerRepo) SaveSettings(_ context.Context, s service.IntelligenceTestScheduleSettings) (service.IntelligenceTestScheduleSettings, error) {
	r.settings = s
	return s, nil
}
func (r *intelligenceHandlerRepo) UpdateVerdict(_ context.Context, id int64, verdict string) (*service.IntelligenceTest, error) {
	if r.record == nil || r.record.ID != id {
		return nil, service.ErrIntelligenceTestNotFound
	}
	r.record.Verdict = verdict
	r.record.ManualOverride = true
	cp := *r.record
	return &cp, nil
}
func (*intelligenceHandlerRepo) ListScheduleStates(context.Context) ([]service.IntelligenceTestScheduleState, error) {
	return nil, nil
}
func (*intelligenceHandlerRepo) UpsertScheduleState(context.Context, service.IntelligenceTestScheduleState) error {
	return nil
}
func (*intelligenceHandlerRepo) DeleteScheduleStatesNotIn(context.Context, []int64, bool) error {
	return nil
}
func (*intelligenceHandlerRepo) HasActiveJob(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (*intelligenceHandlerRepo) WithScheduleLock(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *intelligenceHandlerRepo) ListAdminTargets(context.Context, time.Time) ([]service.IntelligenceTestAdminTargetRow, error) {
	return r.admRows, nil
}
func (r *intelligenceHandlerRepo) ListSubscriberTargets(context.Context, int64, string) ([]service.IntelligenceTestSubscriberTargetRow, error) {
	return r.subRows, nil
}

type intelligenceHandlerAccounts struct{ service.AccountRepository }

func (intelligenceHandlerAccounts) GetByID(context.Context, int64) (*service.Account, error) {
	return &service.Account{ID: 42, Name: "测试来源账号", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"api_key": "private-secret"}}, nil
}

type intelligenceHandlerGenerator struct{}

func (intelligenceHandlerGenerator) ValidateIntelligenceTestRunner(context.Context, *service.Account, string, string, string) error {
	return nil
}
func (intelligenceHandlerGenerator) RunIntelligenceTestDetailed(context.Context, int64, string, string, string, string) (service.IntelligenceTestGenerationResult, error) {
	return service.IntelligenceTestGenerationResult{}, nil
}

func withMockViewer(userID int64, role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID})
		c.Set(string(middleware.ContextKeyUserRole), role)
		c.Next()
	}
}

func TestIntelligenceTestHandlerAdminAndSubscriberIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newIntelligenceHandlerRepo()
	repo.admRows = []service.IntelligenceTestAdminTargetRow{
		{AccountID: 42, AccountName: "测试来源账号", Platform: service.PlatformOpenAI, AccountType: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, HasProxy: true},
	}
	repo.subRows = []service.IntelligenceTestSubscriberTargetRow{
		{GroupID: 9, GroupName: "GPT Pro20x Event", AccountID: 42, Platform: service.PlatformOpenAI, Status: service.StatusActive, Schedulable: true},
	}

	svc := service.NewIntelligenceTestService(repo, intelligenceHandlerAccounts{}, intelligenceHandlerGenerator{})
	t.Cleanup(svc.Stop)
	h := NewIntelligenceTestHandler(svc)

	router := gin.New()
	router.POST("/admin/accounts/:id/intelligence-tests", withMockViewer(1, service.RoleAdmin), h.Create)
	router.GET("/admin/intelligence-tests/settings", withMockViewer(1, service.RoleAdmin), h.GetSettings)
	router.PUT("/admin/intelligence-tests/settings", withMockViewer(1, service.RoleAdmin), h.UpdateSettings)
	router.PUT("/admin/intelligence-tests/:id/verdict", withMockViewer(1, service.RoleAdmin), h.UpdateVerdict)
	router.GET("/intelligence-tests", withMockViewer(1, service.RoleAdmin), h.List)
	router.GET("/intelligence-tests/:id", withMockViewer(1, service.RoleAdmin), h.GetByID)

	request := httptest.NewRequest(http.MethodPost, "/admin/accounts/42/intelligence-tests", strings.NewReader(`{"model":"gpt-5","reasoning_effort":"default","probe_type":"dingdong"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusAccepted, response.Code)
	require.Equal(t, "queued", repo.record.Status)
	require.Equal(t, service.IntelligenceTestProbeDingdong, repo.record.ProbeType)
	require.Equal(t, service.DefaultDingdongPrompt, repo.record.Prompt)
	require.Contains(t, response.Body.String(), `"account_name":"测试来源账号"`)

	// Admin reads full metadata.
	for _, path := range []string{"/intelligence-tests", "/intelligence-tests/1"} {
		response = httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, response.Code)
		require.NotContains(t, response.Body.String(), "private-secret")
		require.Contains(t, response.Body.String(), `"account_name":"测试来源账号"`)
		var envelope struct {
			Code int `json:"code"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope))
		require.Zero(t, envelope.Code)
	}

	// Admin updates settings and verdict.
	settingsReq := httptest.NewRequest(http.MethodPut, "/admin/intelligence-tests/settings", strings.NewReader(`{"enabled":true,"interval_minutes":60,"jitter_minutes":10,"model":"gpt-6.3-astra","reasoning_effort":"xhigh","dingdong_prompt":"叮咚鸡","dingdong_keywords":["大狗叫"],"pelican_cadence":"12h","pelican_prompt":"pelican","account_ids":[42]}`))
	settingsReq.Header.Set("Content-Type", "application/json")
	settingsResp := httptest.NewRecorder()
	router.ServeHTTP(settingsResp, settingsReq)
	require.Equal(t, http.StatusOK, settingsResp.Code)
	require.True(t, repo.settings.Enabled)
	require.Equal(t, 60, repo.settings.IntervalMinutes)
	require.Equal(t, 10, repo.settings.JitterMinutes)

	verdictReq := httptest.NewRequest(http.MethodPut, "/admin/intelligence-tests/1/verdict", strings.NewReader(`{"verdict":"pass"}`))
	verdictReq.Header.Set("Content-Type", "application/json")
	verdictResp := httptest.NewRecorder()
	router.ServeHTTP(verdictResp, verdictReq)
	require.Equal(t, http.StatusOK, verdictResp.Code)
	require.Equal(t, "pass", repo.record.Verdict)
	require.True(t, repo.record.ManualOverride)

	// Regular subscriber sees group name only (no raw account name, no secrets, no internal account_id).
	subRouter := gin.New()
	subRouter.GET("/intelligence-tests", withMockViewer(42, service.RoleUser), h.List)
	subRouter.GET("/intelligence-tests/:id", withMockViewer(42, service.RoleUser), h.GetByID)
	for _, path := range []string{"/intelligence-tests", "/intelligence-tests/1"} {
		w := httptest.NewRecorder()
		subRouter.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, w.Body.String(), "GPT Pro20x Event")
		require.NotContains(t, w.Body.String(), "测试来源账号")
		require.NotContains(t, w.Body.String(), "private-secret")
		require.NotContains(t, w.Body.String(), `"account_id"`)
	}
}

func TestIntelligenceTestHandlerRejectsHTTPRunner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newIntelligenceHandlerRepo()
	svc := service.NewIntelligenceTestService(repo, intelligenceHandlerAccounts{}, intelligenceHandlerGenerator{})
	t.Cleanup(svc.Stop)
	router := gin.New()
	router.POST("/admin/accounts/:id/intelligence-tests", NewIntelligenceTestHandler(svc).Create)
	request := httptest.NewRequest(http.MethodPost, "/admin/accounts/42/intelligence-tests", strings.NewReader(`{"model":"gpt-5","runner":"http"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Nil(t, repo.record)
}
