//go:build unit

package service

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type intelligenceExtMemoryRepo struct {
	mu           sync.Mutex
	records      []*IntelligenceTest
	settings     IntelligenceTestScheduleSettings
	states       []IntelligenceTestScheduleState
	adminRows    []IntelligenceTestAdminTargetRow
	subRows      []IntelligenceTestSubscriberTargetRow
	activeJobs   map[string]bool
	verdictCalls int
}

func newIntelligenceExtMemoryRepo() *intelligenceExtMemoryRepo {
	return &intelligenceExtMemoryRepo{
		settings:   DefaultIntelligenceTestScheduleSettings(),
		activeJobs: make(map[string]bool),
	}
}

func (r *intelligenceExtMemoryRepo) Create(_ context.Context, record *IntelligenceTest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	record.ID = int64(len(r.records) + 1)
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}
	cp := *record
	r.records = append(r.records, &cp)
	return nil
}
func (*intelligenceExtMemoryRepo) ClaimNext(context.Context) (*IntelligenceTest, error) {
	return nil, nil
}
func (*intelligenceExtMemoryRepo) Finish(context.Context, *IntelligenceTest) error { return nil }
func (r *intelligenceExtMemoryRepo) List(context.Context) ([]*IntelligenceTest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*IntelligenceTest, 0, len(r.records))
	for _, rec := range r.records {
		cp := *rec
		out = append(out, &cp)
	}
	return out, nil
}
func (r *intelligenceExtMemoryRepo) GetByID(_ context.Context, id int64) (*IntelligenceTest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rec := range r.records {
		if rec.ID == id {
			cp := *rec
			return &cp, nil
		}
	}
	return nil, ErrIntelligenceTestNotFound
}
func (*intelligenceExtMemoryRepo) RecoverInterrupted(context.Context, time.Time) error { return nil }

func (r *intelligenceExtMemoryRepo) GetSettings(context.Context) (IntelligenceTestScheduleSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settings, nil
}
func (r *intelligenceExtMemoryRepo) SaveSettings(_ context.Context, s IntelligenceTestScheduleSettings) (IntelligenceTestScheduleSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	s.UpdatedAt = &now
	r.settings = s
	return s, nil
}
func (r *intelligenceExtMemoryRepo) UpdateVerdict(_ context.Context, id int64, verdict string) (*IntelligenceTest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.verdictCalls++
	for _, rec := range r.records {
		if rec.ID == id {
			rec.Verdict = verdict
			rec.ManualOverride = true
			cp := *rec
			return &cp, nil
		}
	}
	return nil, ErrIntelligenceTestNotFound
}
func (r *intelligenceExtMemoryRepo) ListScheduleStates(context.Context) ([]IntelligenceTestScheduleState, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]IntelligenceTestScheduleState(nil), r.states...), nil
}
func (r *intelligenceExtMemoryRepo) UpsertScheduleState(_ context.Context, st IntelligenceTestScheduleState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.states {
		if r.states[i].AccountID == st.AccountID && r.states[i].ProbeType == st.ProbeType {
			r.states[i] = st
			return nil
		}
	}
	r.states = append(r.states, st)
	return nil
}
func (r *intelligenceExtMemoryRepo) DeleteScheduleStatesNotIn(context.Context, []int64, bool) error {
	return nil
}
func (r *intelligenceExtMemoryRepo) HasActiveJob(_ context.Context, accountID int64, probeType string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.activeJobs[string(rune(accountID))+":"+probeType], nil
}
func (*intelligenceExtMemoryRepo) WithScheduleLock(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *intelligenceExtMemoryRepo) ListAdminTargets(context.Context, time.Time) ([]IntelligenceTestAdminTargetRow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]IntelligenceTestAdminTargetRow(nil), r.adminRows...), nil
}
func (r *intelligenceExtMemoryRepo) ListSubscriberTargets(context.Context, int64, string) ([]IntelligenceTestSubscriberTargetRow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]IntelligenceTestSubscriberTargetRow(nil), r.subRows...), nil
}

type intelligenceAccountMap struct {
	AccountRepository
	byID map[int64]*Account
}

func (m intelligenceAccountMap) GetByID(_ context.Context, id int64) (*Account, error) {
	if acc, ok := m.byID[id]; ok {
		return acc, nil
	}
	return nil, ErrAccountNotFound
}

func TestNormalizeAndValidateIntelligenceTestSettings(t *testing.T) {
	in := DefaultIntelligenceTestScheduleSettings()
	in.IntervalMinutes = 60
	in.JitterMinutes = 10
	in.PelicanCadence = "6h"
	in.DingdongKeywords = []string{" 大狗叫 ", "大狗叫", "大狗大狗叫", ""}
	in.AccountIDs = []int64{9, 3, 9, -1, 0}

	out, err := NormalizeAndValidateIntelligenceTestSettings(in)
	require.NoError(t, err)
	require.Equal(t, []string{"大狗叫", "大狗大狗叫"}, out.DingdongKeywords)
	require.Equal(t, []int64{3, 9}, out.AccountIDs)

	bad := in
	bad.IntervalMinutes = 45
	_, err = NormalizeAndValidateIntelligenceTestSettings(bad)
	require.Error(t, err)

	bad = in
	bad.JitterMinutes = 7
	_, err = NormalizeAndValidateIntelligenceTestSettings(bad)
	require.Error(t, err)

	bad = in
	bad.DingdongKeywords = []string{"  "}
	_, err = NormalizeAndValidateIntelligenceTestSettings(bad)
	require.Error(t, err)

	bad = in
	bad.PelicanCadence = "2h"
	_, err = NormalizeAndValidateIntelligenceTestSettings(bad)
	require.Error(t, err)
}

func TestIntelligenceTestListAndGetMaskForSubscribers(t *testing.T) {
	repo := newIntelligenceExtMemoryRepo()
	repo.records = []*IntelligenceTest{
		{ID: 1, AccountID: 37, AccountName: "Secret Pro200 Event", Platform: PlatformOpenAI, Status: "succeeded", Output: "大狗大狗叫叫叫！", Verdict: "pass", ProbeType: "dingdong"},
		{ID: 2, AccountID: 38, AccountName: "Secret Pro200 Hero", Platform: PlatformOpenAI, Status: "succeeded", Output: "ok", Verdict: "pass", ProbeType: "dingdong"},
		{ID: 3, AccountID: 99, AccountName: "Unbound Pool Alpha", Platform: PlatformOpenAI, Status: "succeeded", Output: "ok", Verdict: "pass", ProbeType: "dingdong"},
		{ID: 4, AccountID: 100, AccountName: "Unbound Pool Beta", Platform: PlatformOpenAI, Status: "succeeded", Output: "ok", Verdict: "pass", ProbeType: "dingdong"},
		{ID: 5, AccountID: 999, AccountName: "Deleted Pro200 Milo", Platform: PlatformOpenAI, Status: "succeeded", Output: "ok", Verdict: "pass", ProbeType: "dingdong"},
	}
	repo.adminRows = []IntelligenceTestAdminTargetRow{
		{AccountID: 37, AccountName: "Secret Pro200 Event", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: true, GroupNames: []string{"GPT Pro20x Event"}},
		{AccountID: 38, AccountName: "Secret Pro200 Hero", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: true, GroupNames: []string{"GPT Pro20x Hero"}},
		{AccountID: 41, AccountName: "No Proxy Live", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: false},
		{AccountID: 99, AccountName: "Unbound Pool Alpha", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: true, GroupNames: []string{"Team Pool"}},
		{AccountID: 100, AccountName: "Unbound Pool Beta", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: true, GroupNames: []string{"Team Pool"}},
	}
	// Subscriber has group 9 (1 account: 37) and group 10 (2 accounts: 99, 100). Account 38 is NOT subscribed.
	repo.subRows = []IntelligenceTestSubscriberTargetRow{
		{GroupID: 9, GroupName: "GPT Pro20x Event", AccountID: 37, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true},
		{GroupID: 10, GroupName: "Team Pool", AccountID: 99, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true},
		{GroupID: 10, GroupName: "Team Pool", AccountID: 100, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true},
	}

	svc := NewIntelligenceTestService(repo, intelligenceAccountMap{}, &intelligenceTestGeneratorStub{})
	t.Cleanup(svc.Stop)

	// Admin sees raw names (no group names) and account_id on live targets only, and deleted accounts are omitted.
	adminRes, err := svc.ListForViewer(context.Background(), IntelligenceTestViewer{UserID: 1, IsAdmin: true})
	require.NoError(t, err)
	require.True(t, adminRes.IsAdmin)
	require.Equal(t, 72, adminRes.RetentionHours)
	require.Len(t, adminRes.Items, 4)
	require.Len(t, adminRes.Targets, 5)
	require.Equal(t, int64(37), adminRes.Targets[0].AccountID)
	require.Equal(t, "Secret Pro200 Event", adminRes.Targets[0].DisplayName)
	require.Empty(t, adminRes.Targets[0].GroupNames)
	require.True(t, adminRes.Targets[0].Eligible)
	require.Equal(t, int64(41), adminRes.Targets[2].AccountID)
	require.False(t, adminRes.Targets[2].Eligible)
	adminJSON, err := json.Marshal(adminRes)
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"account_id"`)
	require.Contains(t, string(adminJSON), `"eligible":false`)
	require.NotContains(t, string(adminJSON), "Deleted Pro200 Milo")
	require.NotContains(t, string(adminJSON), "account:999")

	// Subscriber sees only accounts 37, 99, 100 with group-name masking and NO raw account name or account_id.
	subRes, err := svc.ListForViewer(context.Background(), IntelligenceTestViewer{UserID: 42, IsAdmin: false})
	require.NoError(t, err)
	require.False(t, subRes.IsAdmin)
	require.Len(t, subRes.Targets, 3)
	require.Equal(t, "GPT Pro20x Event", subRes.Targets[0].DisplayName)
	require.Equal(t, "Team Pool #1", subRes.Targets[1].DisplayName)
	require.Equal(t, "Team Pool #2", subRes.Targets[2].DisplayName)
	require.Len(t, subRes.Items, 3)

	rawJSON, err := json.Marshal(subRes)
	require.NoError(t, err)
	for _, secret := range []string{"Secret Pro200 Event", "Secret Pro200 Hero", "Unbound Pool Alpha", "Unbound Pool Beta", "Deleted Pro200 Milo", `"account_id"`} {
		require.NotContains(t, string(rawJSON), secret)
	}
	require.Contains(t, string(rawJSON), "GPT Pro20x Event")
	require.Contains(t, string(rawJSON), "Team Pool #1")
	require.Contains(t, string(rawJSON), "Team Pool #2")

	// Cross-group and deleted access are denied with 404.
	_, err = svc.GetByIDForViewer(context.Background(), 2, IntelligenceTestViewer{UserID: 42, IsAdmin: false})
	require.ErrorIs(t, err, ErrIntelligenceTestNotFound)
	_, err = svc.GetByIDForViewer(context.Background(), 5, IntelligenceTestViewer{UserID: 42, IsAdmin: false})
	require.ErrorIs(t, err, ErrIntelligenceTestNotFound)

	// Authorized detail is masked.
	detail, err := svc.GetByIDForViewer(context.Background(), 1, IntelligenceTestViewer{UserID: 42, IsAdmin: false})
	require.NoError(t, err)
	require.Equal(t, "GPT Pro20x Event", detail.AccountName)
	require.Equal(t, "GPT Pro20x Event", detail.DisplayName)
}

func TestIntelligenceTestSchedulerTickEnqueuesDueAndSkipsActive(t *testing.T) {
	repo := newIntelligenceExtMemoryRepo()
	repo.settings.Enabled = true
	repo.settings.IntervalMinutes = 30
	repo.settings.JitterMinutes = 5
	repo.settings.PelicanCadence = PelicanCadenceManual
	repo.adminRows = []IntelligenceTestAdminTargetRow{
		{AccountID: 37, AccountName: "Pro200 Event", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: true},
		{AccountID: 38, AccountName: "Pro200 ZERO", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: true},
		{AccountID: 39, AccountName: "No Proxy Account", Platform: PlatformOpenAI, AccountType: AccountTypeOAuth, Status: StatusActive, Schedulable: true, HasProxy: false},
		{AccountID: 43, AccountName: "External API Key", Platform: PlatformOpenAI, AccountType: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, HasProxy: false},
	}
	past := time.Now().UTC().Add(-2 * time.Minute)
	repo.states = []IntelligenceTestScheduleState{
		{AccountID: 37, ProbeType: IntelligenceTestProbeDingdong, NextScheduledAt: past, NextRunAt: past},
		{AccountID: 38, ProbeType: IntelligenceTestProbeDingdong, NextScheduledAt: past, NextRunAt: past},
		{AccountID: 39, ProbeType: IntelligenceTestProbeDingdong, NextScheduledAt: past, NextRunAt: past},
		{AccountID: 43, ProbeType: IntelligenceTestProbeDingdong, NextScheduledAt: past, NextRunAt: past},
	}
	// Mark account 38 as already having an active job.
	repo.activeJobs[string(rune(38))+":"+IntelligenceTestProbeDingdong] = true

	proxyID := int64(8)
	proxy := &Proxy{ID: proxyID, Protocol: "socks5", Host: "172.18.0.1", Port: 1083}
	accounts := intelligenceAccountMap{byID: map[int64]*Account{
		37: {ID: 37, Name: "Pro200 Event", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, ProxyID: &proxyID, Proxy: proxy},
		38: {ID: 38, Name: "Pro200 ZERO", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, ProxyID: &proxyID, Proxy: proxy},
		39: {ID: 39, Name: "No Proxy Account", Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true},
		43: {ID: 43, Name: "External API Key", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true},
	}}
	svc := NewIntelligenceTestService(repo, accounts, &intelligenceTestGeneratorStub{})
	t.Cleanup(svc.Stop)

	require.NoError(t, svc.tickScheduler(context.Background()))
	require.Len(t, repo.records, 2)
	enqueuedIDs := []int64{repo.records[0].AccountID, repo.records[1].AccountID}
	require.ElementsMatch(t, []int64{37, 43}, enqueuedIDs)
	for _, rec := range repo.records {
		require.Equal(t, IntelligenceTestTriggerAuto, rec.TriggerSource)
		require.Equal(t, IntelligenceTestProbeDingdong, rec.ProbeType)
		require.NotNil(t, rec.ScheduledAt)
	}

	for _, st := range repo.states {
		if st.AccountID == 39 {
			// OAuth account 39 without proxy must never be scheduled or enqueued.
			require.Equal(t, past, st.NextRunAt)
			continue
		}
		require.True(t, st.NextRunAt.After(time.Now().UTC()))
	}
}

func TestIntelligenceTestUpdateVerdict(t *testing.T) {
	repo := newIntelligenceExtMemoryRepo()
	repo.records = []*IntelligenceTest{
		{ID: 7, AccountID: 37, Status: "succeeded", ProbeType: IntelligenceTestProbePelican, Verdict: IntelligenceTestVerdictFail, AutoVerdict: IntelligenceTestVerdictFail},
	}
	svc := NewIntelligenceTestService(repo, intelligenceAccountMap{}, &intelligenceTestGeneratorStub{})
	t.Cleanup(svc.Stop)

	_, err := svc.UpdateVerdict(context.Background(), 7, "invalid")
	require.Error(t, err)

	updated, err := svc.UpdateVerdict(context.Background(), 7, IntelligenceTestVerdictPass)
	require.NoError(t, err)
	require.Equal(t, IntelligenceTestVerdictPass, updated.Verdict)
	require.True(t, updated.ManualOverride)
	require.Equal(t, 1, repo.verdictCalls)
}
