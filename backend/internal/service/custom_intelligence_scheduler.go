package service

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
)

const (
	PelicanCadence6h     = "6h"
	PelicanCadence12h    = "12h"
	PelicanCadenceManual = "manual"

	intelligenceScheduleTickInterval = 15 * time.Second
)

// IntelligenceTestScheduleSettings configures automated dual-probe intelligence tests.
type IntelligenceTestScheduleSettings struct {
	Enabled          bool       `json:"enabled"`
	IntervalMinutes  int        `json:"interval_minutes"`
	JitterMinutes    int        `json:"jitter_minutes"`
	Model            string     `json:"model"`
	ReasoningEffort  string     `json:"reasoning_effort"`
	DingdongPrompt   string     `json:"dingdong_prompt"`
	DingdongKeywords []string   `json:"dingdong_keywords"`
	PelicanCadence   string     `json:"pelican_cadence"`
	PelicanPrompt    string     `json:"pelican_prompt"`
	AccountIDs       []int64    `json:"account_ids"`
	UpdatedAt        *time.Time `json:"updated_at,omitempty"`
}

// IntelligenceTestScheduleSummary is safe to return to both admins and subscribers.
type IntelligenceTestScheduleSummary struct {
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"interval_minutes"`
	JitterMinutes   int    `json:"jitter_minutes"`
	PelicanCadence  string `json:"pelican_cadence"`
	Model           string `json:"model"`
	ReasoningEffort string `json:"reasoning_effort"`
}

// IntelligenceTestScheduleState tracks the next nominal and jittered execution timestamp per account/probe.
type IntelligenceTestScheduleState struct {
	AccountID       int64
	ProbeType       string
	NextScheduledAt time.Time
	NextRunAt       time.Time
	LastRunAt       *time.Time
}

// IntelligenceTestTarget represents one selectable target in the dot-matrix switcher.
// AccountID is strictly omitted for non-admin subscribers.
type IntelligenceTestTarget struct {
	TargetKey   string     `json:"target_key"`
	AccountID   int64      `json:"account_id,omitempty"`
	DisplayName string     `json:"display_name"`
	GroupNames  []string   `json:"group_names,omitempty"`
	Platform    string     `json:"platform"`
	Status      string     `json:"status,omitempty"`
	Schedulable bool       `json:"schedulable,omitempty"`
	HasProxy    bool       `json:"has_proxy,omitempty"`
	Eligible    bool       `json:"eligible"`
	NextRunAt   *time.Time `json:"next_run_at,omitempty"`
}

// IntelligenceTestAdminTargetRow is returned by the repository for admin views and scheduler ticks.
type IntelligenceTestAdminTargetRow struct {
	AccountID   int64
	AccountName string
	Platform    string
	AccountType string
	Status      string
	Schedulable bool
	HasProxy    bool
	GroupNames  []string
	NextRunAt   *time.Time
}

// IntelligenceTestSubscriberTargetRow is returned by the repository for subscriber isolation.
type IntelligenceTestSubscriberTargetRow struct {
	GroupID     int64
	GroupName   string
	AccountID   int64
	Platform    string
	Status      string
	Schedulable bool
	NextRunAt   *time.Time
}

// IntelligenceTestViewer identifies the caller reading intelligence-test results.
type IntelligenceTestViewer struct {
	UserID         int64
	IsAdmin        bool
	AcceptLanguage string
}

// IntelligenceTestListResult is returned by GET /api/v1/intelligence-tests.
type IntelligenceTestListResult struct {
	IsAdmin        bool                            `json:"is_admin"`
	Retention      int                             `json:"retention"`
	RetentionHours int                             `json:"retention_hours"`
	Targets        []IntelligenceTestTarget        `json:"targets"`
	Items          []*IntelligenceTest             `json:"items"`
	Schedule       IntelligenceTestScheduleSummary `json:"schedule"`
}

// IntelligenceTestCreateOptions configures manual or automated task creation.
type IntelligenceTestCreateOptions struct {
	AccountID       int64
	Model           string
	ReasoningEffort string
	Prompt          string
	Runner          string
	ProbeType       string
	TriggerSource   string
	ScheduledAt     *time.Time
}

// IntelligenceTestExtendedRepository defines persistence for scheduling, settings, verdict overrides,
// and viewer-scoped target resolution. Kept separate from IntelligenceTestRepository so lightweight
// unit stubs remain compatible.
type IntelligenceTestExtendedRepository interface {
	GetSettings(context.Context) (IntelligenceTestScheduleSettings, error)
	SaveSettings(context.Context, IntelligenceTestScheduleSettings) (IntelligenceTestScheduleSettings, error)
	UpdateVerdict(context.Context, int64, string) (*IntelligenceTest, error)
	ListScheduleStates(context.Context) ([]IntelligenceTestScheduleState, error)
	UpsertScheduleState(context.Context, IntelligenceTestScheduleState) error
	DeleteScheduleStatesNotIn(context.Context, []int64, bool) error
	HasActiveJob(context.Context, int64, string) (bool, error)
	WithScheduleLock(context.Context, func(context.Context) error) error
	ListAdminTargets(context.Context, time.Time) ([]IntelligenceTestAdminTargetRow, error)
	ListSubscriberTargets(context.Context, int64, string) ([]IntelligenceTestSubscriberTargetRow, error)
}

// DefaultIntelligenceTestScheduleSettings returns safe default settings (disabled until admin enables).
func DefaultIntelligenceTestScheduleSettings() IntelligenceTestScheduleSettings {
	return IntelligenceTestScheduleSettings{
		Enabled:          false,
		IntervalMinutes:  30,
		JitterMinutes:    5,
		Model:            DefaultIntelligenceScheduleModel,
		ReasoningEffort:  DefaultIntelligenceScheduleEff,
		DingdongPrompt:   DefaultDingdongPrompt,
		DingdongKeywords: DefaultDingdongKeywordsSlice(),
		PelicanCadence:   PelicanCadenceManual,
		PelicanPrompt:    DefaultIntelligenceTestPrompt,
		AccountIDs:       []int64{},
	}
}

func (s IntelligenceTestScheduleSettings) Summary() IntelligenceTestScheduleSummary {
	return IntelligenceTestScheduleSummary{
		Enabled:         s.Enabled,
		IntervalMinutes: s.IntervalMinutes,
		JitterMinutes:   s.JitterMinutes,
		PelicanCadence:  s.PelicanCadence,
		Model:           s.Model,
		ReasoningEffort: s.ReasoningEffort,
	}
}

// NormalizeAndValidateIntelligenceTestSettings validates and normalizes schedule settings.
func NormalizeAndValidateIntelligenceTestSettings(in IntelligenceTestScheduleSettings) (IntelligenceTestScheduleSettings, error) {
	out := in
	if out.IntervalMinutes != 30 && out.IntervalMinutes != 60 && out.IntervalMinutes != 120 {
		return out, infraerrors.BadRequest("INVALID_SCHEDULE_INTERVAL", "巡检间隔仅支持 30、60 或 120 分钟。")
	}
	if out.JitterMinutes != 0 && out.JitterMinutes != 5 && out.JitterMinutes != 10 && out.JitterMinutes != 15 {
		return out, infraerrors.BadRequest("INVALID_SCHEDULE_JITTER", "随机时间偏移仅支持 0、5、10 或 15 分钟。")
	}
	out.PelicanCadence = strings.ToLower(strings.TrimSpace(out.PelicanCadence))
	if out.PelicanCadence != PelicanCadence6h && out.PelicanCadence != PelicanCadence12h && out.PelicanCadence != PelicanCadenceManual {
		return out, infraerrors.BadRequest("INVALID_PELICAN_CADENCE", "鹈鹕抽检频率仅支持 6h、12h 或 manual。")
	}
	out.Model = strings.TrimSpace(out.Model)
	if out.Model == "" || len(out.Model) > 200 || strings.ContainsAny(out.Model, "\r\n\x00") {
		return out, infraerrors.BadRequest("INVALID_TEST_MODEL", "Select a valid text model.")
	}
	out.ReasoningEffort = strings.ToLower(strings.TrimSpace(out.ReasoningEffort))
	if out.ReasoningEffort == "" {
		out.ReasoningEffort = "default"
	}
	switch out.ReasoningEffort {
	case "default", "none", "minimal", "low", "medium", "high", "xhigh", "max":
	default:
		return out, infraerrors.BadRequest("INVALID_REASONING_EFFORT", "Invalid thinking level.")
	}
	out.DingdongPrompt = strings.TrimSpace(out.DingdongPrompt)
	if out.DingdongPrompt == "" {
		out.DingdongPrompt = DefaultDingdongPrompt
	}
	if len(out.DingdongPrompt) > 32*1024 {
		return out, infraerrors.BadRequest("TEST_PROMPT_TOO_LONG", "Prompt must be at most 32 KiB.")
	}
	out.PelicanPrompt = strings.TrimSpace(out.PelicanPrompt)
	if out.PelicanPrompt == "" {
		out.PelicanPrompt = DefaultIntelligenceTestPrompt
	}
	if len(out.PelicanPrompt) > 32*1024 {
		return out, infraerrors.BadRequest("TEST_PROMPT_TOO_LONG", "Prompt must be at most 32 KiB.")
	}
	seenKW := make(map[string]struct{}, len(out.DingdongKeywords))
	cleanKW := make([]string, 0, len(out.DingdongKeywords))
	for _, kw := range out.DingdongKeywords {
		trimmed := strings.TrimSpace(kw)
		if trimmed == "" || len(trimmed) > 120 {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seenKW[key]; exists {
			continue
		}
		seenKW[key] = struct{}{}
		cleanKW = append(cleanKW, trimmed)
	}
	if len(cleanKW) == 0 {
		return out, infraerrors.BadRequest("INVALID_DINGDONG_KEYWORDS", "请至少保留一个叮咚鸡判定关键词。")
	}
	out.DingdongKeywords = cleanKW

	seenAcc := make(map[int64]struct{}, len(out.AccountIDs))
	cleanAcc := make([]int64, 0, len(out.AccountIDs))
	for _, id := range out.AccountIDs {
		if id <= 0 {
			continue
		}
		if _, exists := seenAcc[id]; exists {
			continue
		}
		seenAcc[id] = struct{}{}
		cleanAcc = append(cleanAcc, id)
	}
	sort.Slice(cleanAcc, func(i, j int) bool { return cleanAcc[i] < cleanAcc[j] })
	out.AccountIDs = cleanAcc
	return out, nil
}

func (s *IntelligenceTestService) extRepo() IntelligenceTestExtendedRepository {
	if s == nil || s.repo == nil {
		return nil
	}
	ext, _ := s.repo.(IntelligenceTestExtendedRepository)
	return ext
}

// GetSettings returns the current auto-schedule settings or safe defaults.
func (s *IntelligenceTestService) GetSettings(ctx context.Context) (IntelligenceTestScheduleSettings, error) {
	ext := s.extRepo()
	if ext == nil {
		return DefaultIntelligenceTestScheduleSettings(), nil
	}
	settings, err := ext.GetSettings(ctx)
	if err != nil {
		return DefaultIntelligenceTestScheduleSettings(), err
	}
	if settings.IntervalMinutes == 0 {
		return DefaultIntelligenceTestScheduleSettings(), nil
	}
	if len(settings.DingdongKeywords) == 0 {
		settings.DingdongKeywords = DefaultDingdongKeywordsSlice()
	}
	if settings.AccountIDs == nil {
		settings.AccountIDs = []int64{}
	}
	return settings, nil
}

// UpdateSettings validates, saves settings, reconciles next run times, and wakes the scheduler loop.
func (s *IntelligenceTestService) UpdateSettings(ctx context.Context, in IntelligenceTestScheduleSettings) (IntelligenceTestScheduleSettings, error) {
	ext := s.extRepo()
	if ext == nil {
		return IntelligenceTestScheduleSettings{}, infraerrors.InternalServer("INTELLIGENCE_TEST_SETTINGS_UNAVAILABLE", "Settings storage is unavailable.")
	}
	prev, err := s.GetSettings(ctx)
	if err != nil {
		return IntelligenceTestScheduleSettings{}, err
	}
	normalized, err := NormalizeAndValidateIntelligenceTestSettings(in)
	if err != nil {
		return IntelligenceTestScheduleSettings{}, err
	}
	saved, err := ext.SaveSettings(ctx, normalized)
	if err != nil {
		return IntelligenceTestScheduleSettings{}, err
	}
	scheduleChanged := prev.Enabled != saved.Enabled ||
		prev.IntervalMinutes != saved.IntervalMinutes ||
		prev.JitterMinutes != saved.JitterMinutes ||
		prev.PelicanCadence != saved.PelicanCadence ||
		!slices.Equal(prev.AccountIDs, saved.AccountIDs)
	if scheduleChanged {
		if reconcileErr := s.reconcileScheduleStates(ctx, saved); reconcileErr != nil {
			s.logError("reconcile_schedule", reconcileErr)
		}
	}
	select {
	case s.scheduleWake <- struct{}{}:
	default:
	}
	return saved, nil
}

// UpdateVerdict sets an admin manual override verdict on an existing test record.
func (s *IntelligenceTestService) UpdateVerdict(ctx context.Context, id int64, verdict string) (*IntelligenceTest, error) {
	verdict = strings.ToLower(strings.TrimSpace(verdict))
	if verdict != IntelligenceTestVerdictPass && verdict != IntelligenceTestVerdictFail {
		return nil, infraerrors.BadRequest("INVALID_VERDICT", "判定结果仅支持 pass 或 fail。")
	}
	ext := s.extRepo()
	if ext == nil {
		return nil, infraerrors.InternalServer("INTELLIGENCE_TEST_VERDICT_UNAVAILABLE", "Verdict update is unavailable.")
	}
	updated, err := ext.UpdateVerdict(ctx, id, verdict)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func buildSubscriberTargetMap(rows []IntelligenceTestSubscriberTargetRow) ([]IntelligenceTestTarget, map[int64]IntelligenceTestTarget) {
	groupCounts := make(map[int64]int)
	// Count distinct accounts per group so single-account groups omit "#1".
	groupSeenAccount := make(map[int64]map[int64]struct{})
	for _, row := range rows {
		if row.AccountID <= 0 || row.GroupID <= 0 {
			continue
		}
		set := groupSeenAccount[row.GroupID]
		if set == nil {
			set = make(map[int64]struct{})
			groupSeenAccount[row.GroupID] = set
		}
		if _, exists := set[row.AccountID]; !exists {
			set[row.AccountID] = struct{}{}
			groupCounts[row.GroupID]++
		}
	}

	groupSeq := make(map[int64]int)
	groupSeqByAccount := make(map[int64]map[int64]int)
	targets := make([]IntelligenceTestTarget, 0, len(rows))
	idxByAccount := make(map[int64]int)

	for _, row := range rows {
		if row.AccountID <= 0 || row.GroupID <= 0 {
			continue
		}
		name := strings.TrimSpace(row.GroupName)
		if name == "" {
			name = fmt.Sprintf("Group %d", row.GroupID)
		}
		seqMap := groupSeqByAccount[row.GroupID]
		if seqMap == nil {
			seqMap = make(map[int64]int)
			groupSeqByAccount[row.GroupID] = seqMap
		}
		seq, ok := seqMap[row.AccountID]
		if !ok {
			groupSeq[row.GroupID]++
			seq = groupSeq[row.GroupID]
			seqMap[row.AccountID] = seq
		}
		if existingIdx, exists := idxByAccount[row.AccountID]; exists {
			if !slices.Contains(targets[existingIdx].GroupNames, name) {
				targets[existingIdx].GroupNames = append(targets[existingIdx].GroupNames, name)
			}
			continue
		}
		display := name
		if groupCounts[row.GroupID] > 1 {
			display = fmt.Sprintf("%s #%d", name, seq)
		}
		target := IntelligenceTestTarget{
			TargetKey:   fmt.Sprintf("group:%d:%d", row.GroupID, seq),
			AccountID:   0, // Strictly never expose account IDs to subscribers.
			DisplayName: display,
			GroupNames:  []string{name},
			Platform:    row.Platform,
			Status:      row.Status,
			Schedulable: row.Schedulable,
			NextRunAt:   row.NextRunAt,
		}
		idxByAccount[row.AccountID] = len(targets)
		targets = append(targets, target)
	}

	byAccount := make(map[int64]IntelligenceTestTarget, len(idxByAccount))
	for accID, idx := range idxByAccount {
		byAccount[accID] = targets[idx]
	}
	return targets, byAccount
}

func maskRecordForSubscriber(rec *IntelligenceTest, target IntelligenceTestTarget) {
	rec.AccountName = target.DisplayName
	rec.DisplayName = target.DisplayName
	rec.TargetKey = target.TargetKey
	rec.GroupNames = append([]string(nil), target.GroupNames...)
}

// ListForViewer returns 72-hour intelligence test results.
// Admins see all live accounts by clean account name; subscribers only see their active groups masked by group name.
func (s *IntelligenceTestService) ListForViewer(ctx context.Context, viewer IntelligenceTestViewer) (*IntelligenceTestListResult, error) {
	settings, settingsErr := s.GetSettings(ctx)
	if settingsErr != nil {
		settings = DefaultIntelligenceTestScheduleSettings()
	}
	items, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	ext := s.extRepo()
	result := &IntelligenceTestListResult{
		IsAdmin:        viewer.IsAdmin,
		Retention:      IntelligenceTestMaxRetainedPerAccount,
		RetentionHours: IntelligenceTestRetentionHours,
		Targets:        []IntelligenceTestTarget{},
		Items:          []*IntelligenceTest{},
		Schedule:       settings.Summary(),
	}

	if viewer.IsAdmin {
		byAccount := make(map[int64]IntelligenceTestTarget)
		if ext != nil {
			since := time.Now().UTC().Add(-IntelligenceTestRetentionHours * time.Hour)
			rows, rowsErr := ext.ListAdminTargets(ctx, since)
			if rowsErr != nil {
				return nil, rowsErr
			}
			for _, row := range rows {
				t := IntelligenceTestTarget{
					TargetKey:   fmt.Sprintf("account:%d", row.AccountID),
					AccountID:   row.AccountID,
					DisplayName: row.AccountName,
					GroupNames:  nil,
					Platform:    row.Platform,
					Status:      row.Status,
					Schedulable: row.Schedulable,
					HasProxy:    row.HasProxy,
					Eligible:    isAdminRowEligible(row),
					NextRunAt:   row.NextRunAt,
				}
				result.Targets = append(result.Targets, t)
				byAccount[row.AccountID] = t
			}
		}

		hasDeleted := false
		for _, rec := range items {
			if rec == nil {
				continue
			}
			ensureRecordDisplayDefaults(rec)
			if target, ok := byAccount[rec.AccountID]; ok {
				rec.TargetKey = target.TargetKey
				if strings.TrimSpace(target.DisplayName) != "" {
					rec.DisplayName = target.DisplayName
					rec.AccountName = target.DisplayName
				} else {
					rec.DisplayName = rec.AccountName
				}
				rec.GroupNames = nil
				result.Items = append(result.Items, rec)
			} else if ext != nil {
				// Skip soft-deleted, shadow, or excluded accounts when authoritative target rows are available.
				continue
			} else if rec.AccountID > 0 {
				key := fmt.Sprintf("account:%d", rec.AccountID)
				name := strings.TrimSpace(rec.AccountName)
				if name == "" {
					name = fmt.Sprintf("#%d", rec.AccountID)
				}
				t := IntelligenceTestTarget{
					TargetKey:   key,
					AccountID:   rec.AccountID,
					DisplayName: name,
					Platform:    rec.Platform,
				}
				result.Targets = append(result.Targets, t)
				byAccount[rec.AccountID] = t
				rec.TargetKey = key
				rec.DisplayName = name
				result.Items = append(result.Items, rec)
			} else {
				hasDeleted = true
				rec.TargetKey = "account:0"
				if strings.TrimSpace(rec.AccountName) != "" {
					rec.DisplayName = rec.AccountName
				} else {
					rec.DisplayName = "已删除账号"
				}
				result.Items = append(result.Items, rec)
			}
		}
		if hasDeleted {
			result.Targets = append(result.Targets, IntelligenceTestTarget{
				TargetKey:   "account:0",
				DisplayName: "已删除账号",
				Platform:    PlatformOpenAI,
			})
		}
		return result, nil
	}

	// Non-admin subscriber path: strictly restrict to active subscription groups and mask names.
	if ext == nil || viewer.UserID <= 0 {
		return result, nil
	}
	subRows, err := ext.ListSubscriberTargets(ctx, viewer.UserID, viewer.AcceptLanguage)
	if err != nil {
		return nil, err
	}
	targets, byAccount := buildSubscriberTargetMap(subRows)
	result.Targets = targets
	for _, rec := range items {
		if rec == nil || rec.AccountID <= 0 {
			continue
		}
		target, ok := byAccount[rec.AccountID]
		if !ok {
			continue
		}
		ensureRecordDisplayDefaults(rec)
		maskRecordForSubscriber(rec, target)
		result.Items = append(result.Items, rec)
	}
	return result, nil
}

// GetByIDForViewer returns a single test record if authorized for the viewer, masking internal account identity for subscribers.
func (s *IntelligenceTestService) GetByIDForViewer(ctx context.Context, id int64, viewer IntelligenceTestViewer) (*IntelligenceTest, error) {
	record, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	ensureRecordDisplayDefaults(record)
	ext := s.extRepo()

	if viewer.IsAdmin {
		if ext != nil {
			if record.AccountID <= 0 {
				return nil, ErrIntelligenceTestNotFound
			}
			since := time.Now().UTC().Add(-IntelligenceTestRetentionHours * time.Hour)
			rows, rowsErr := ext.ListAdminTargets(ctx, since)
			if rowsErr != nil {
				return nil, rowsErr
			}
			for _, row := range rows {
				if row.AccountID == record.AccountID {
					record.TargetKey = fmt.Sprintf("account:%d", row.AccountID)
					record.GroupNames = nil
					if strings.TrimSpace(row.AccountName) != "" {
						record.DisplayName = row.AccountName
						record.AccountName = row.AccountName
					} else {
						record.DisplayName = record.AccountName
					}
					return record, nil
				}
			}
			return nil, ErrIntelligenceTestNotFound
		}
		record.TargetKey = fmt.Sprintf("account:%d", record.AccountID)
		record.DisplayName = record.AccountName
		return record, nil
	}

	if ext == nil || viewer.UserID <= 0 || record.AccountID <= 0 {
		return nil, ErrIntelligenceTestNotFound
	}
	subRows, err := ext.ListSubscriberTargets(ctx, viewer.UserID, viewer.AcceptLanguage)
	if err != nil {
		return nil, err
	}
	_, byAccount := buildSubscriberTargetMap(subRows)
	target, ok := byAccount[record.AccountID]
	if !ok {
		return nil, ErrIntelligenceTestNotFound
	}
	maskRecordForSubscriber(record, target)
	return record, nil
}

func ensureRecordDisplayDefaults(rec *IntelligenceTest) {
	if rec.ProbeType == "" {
		rec.ProbeType = DetectIntelligenceProbeType("", rec.Prompt)
	}
	if rec.TriggerSource == "" {
		rec.TriggerSource = IntelligenceTestTriggerManual
	}
	if rec.Verdict == "" {
		rec.Verdict = IntelligenceTestVerdictUnknown
	}
	if rec.AutoVerdict == "" {
		rec.AutoVerdict = rec.Verdict
	}
}

func isAdminRowEligible(row IntelligenceTestAdminTargetRow) bool {
	if row.Platform != PlatformOpenAI {
		return false
	}
	if row.Status != StatusActive || !row.Schedulable {
		return false
	}
	switch row.AccountType {
	case AccountTypeOAuth:
		return row.HasProxy
	case AccountTypeAPIKey:
		return true
	default:
		return false
	}
}

func pelicanCadenceDuration(cadence string) (time.Duration, bool) {
	switch cadence {
	case PelicanCadence6h:
		return 6 * time.Hour, true
	case PelicanCadence12h:
		return 12 * time.Hour, true
	default:
		return 0, false
	}
}

func (s *IntelligenceTestService) resolveScheduledAccounts(ctx context.Context, settings IntelligenceTestScheduleSettings) ([]*Account, error) {
	ext := s.extRepo()
	if ext == nil {
		return nil, nil
	}
	since := time.Now().UTC().Add(-IntelligenceTestRetentionHours * time.Hour)
	rows, err := ext.ListAdminTargets(ctx, since)
	if err != nil {
		return nil, err
	}
	allowAll := len(settings.AccountIDs) == 0
	allowed := make(map[int64]struct{}, len(settings.AccountIDs))
	for _, id := range settings.AccountIDs {
		allowed[id] = struct{}{}
	}
	eligible := make([]*Account, 0, len(rows))
	for _, row := range rows {
		if !isAdminRowEligible(row) {
			continue
		}
		if !allowAll {
			if _, ok := allowed[row.AccountID]; !ok {
				continue
			}
		}
		acc, getErr := s.accounts.GetByID(ctx, row.AccountID)
		if getErr != nil || acc == nil {
			continue
		}
		if acc.Type == AccountTypeOAuth && (acc.ProxyID == nil || *acc.ProxyID <= 0 || acc.Proxy == nil) {
			continue
		}
		if acc.Type == AccountTypeAPIKey && !openai_compat.ShouldUseResponsesAPI(acc.Extra) {
			continue
		}
		if s.generator != nil {
			if valErr := s.generator.ValidateIntelligenceTestRunner(ctx, acc, settings.Model, settings.ReasoningEffort, IntelligenceTestRunnerCodex); valErr != nil {
				continue
			}
		}
		eligible = append(eligible, acc)
	}
	return eligible, nil
}

func (s *IntelligenceTestService) reconcileScheduleStates(ctx context.Context, settings IntelligenceTestScheduleSettings) error {
	ext := s.extRepo()
	if ext == nil {
		return nil
	}
	if !settings.Enabled {
		return nil
	}
	accounts, err := s.resolveScheduledAccounts(ctx, settings)
	if err != nil {
		return err
	}
	activeIDs := make([]int64, 0, len(accounts))
	for _, acc := range accounts {
		activeIDs = append(activeIDs, acc.ID)
	}
	pelicanInterval, pelicanEnabled := pelicanCadenceDuration(settings.PelicanCadence)
	ddInterval := time.Duration(settings.IntervalMinutes) * time.Minute
	now := time.Now().UTC()

	return ext.WithScheduleLock(ctx, func(lockCtx context.Context) error {
		if delErr := ext.DeleteScheduleStatesNotIn(lockCtx, activeIDs, pelicanEnabled); delErr != nil {
			return delErr
		}
		for idx, acc := range accounts {
			stagger := time.Duration(idx*15) * time.Second
			nextScheduled, nextRun := ComputeNextScheduledRun(now.Add(stagger), now, ddInterval, settings.JitterMinutes, nil)
			if err := ext.UpsertScheduleState(lockCtx, IntelligenceTestScheduleState{
				AccountID:       acc.ID,
				ProbeType:       IntelligenceTestProbeDingdong,
				NextScheduledAt: nextScheduled,
				NextRunAt:       nextRun,
			}); err != nil {
				return err
			}
			if pelicanEnabled {
				pScheduled, pRun := ComputeNextScheduledRun(now.Add(stagger+30*time.Second), now, pelicanInterval, settings.JitterMinutes, nil)
				if err := ext.UpsertScheduleState(lockCtx, IntelligenceTestScheduleState{
					AccountID:       acc.ID,
					ProbeType:       IntelligenceTestProbePelican,
					NextScheduledAt: pScheduled,
					NextRunAt:       pRun,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *IntelligenceTestService) scheduleLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(intelligenceScheduleTickInterval)
	defer ticker.Stop()
	for {
		if s.ctx.Err() != nil {
			return
		}
		tickCtx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
		if err := s.tickScheduler(tickCtx); err != nil {
			s.logError("schedule_tick", err)
		}
		cancel()
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		case <-s.scheduleWake:
		}
	}
}

func (s *IntelligenceTestService) tickScheduler(ctx context.Context) error {
	ext := s.extRepo()
	if ext == nil {
		return nil
	}
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.Enabled {
		return nil
	}
	eligibleAccounts, err := s.resolveScheduledAccounts(ctx, settings)
	if err != nil {
		return err
	}
	eligibleIDs := make([]int64, 0, len(eligibleAccounts))
	for _, acc := range eligibleAccounts {
		eligibleIDs = append(eligibleIDs, acc.ID)
	}
	ddInterval := time.Duration(settings.IntervalMinutes) * time.Minute
	pelicanInterval, pelicanEnabled := pelicanCadenceDuration(settings.PelicanCadence)
	now := time.Now().UTC()

	return ext.WithScheduleLock(ctx, func(lockCtx context.Context) error {
		if delErr := ext.DeleteScheduleStatesNotIn(lockCtx, eligibleIDs, pelicanEnabled); delErr != nil {
			return delErr
		}
		states, listErr := ext.ListScheduleStates(lockCtx)
		if listErr != nil {
			return listErr
		}
		type stateKey struct {
			accountID int64
			probeType string
		}
		stateMap := make(map[stateKey]IntelligenceTestScheduleState, len(states))
		for _, st := range states {
			stateMap[stateKey{accountID: st.AccountID, probeType: st.ProbeType}] = st
		}
		activeProbes := []struct {
			probeType string
			interval  time.Duration
			prompt    string
		}{
			{probeType: IntelligenceTestProbeDingdong, interval: ddInterval, prompt: settings.DingdongPrompt},
		}
		if pelicanEnabled {
			activeProbes = append(activeProbes, struct {
				probeType string
				interval  time.Duration
				prompt    string
			}{probeType: IntelligenceTestProbePelican, interval: pelicanInterval, prompt: settings.PelicanPrompt})
		}

		for idx, acc := range eligibleAccounts {
			for _, probe := range activeProbes {
				key := stateKey{accountID: acc.ID, probeType: probe.probeType}
				st, exists := stateMap[key]
				if !exists {
					stagger := time.Duration(idx*15) * time.Second
					nextScheduled, nextRun := ComputeNextScheduledRun(now.Add(stagger), now, probe.interval, settings.JitterMinutes, nil)
					if err := ext.UpsertScheduleState(lockCtx, IntelligenceTestScheduleState{
						AccountID:       acc.ID,
						ProbeType:       probe.probeType,
						NextScheduledAt: nextScheduled,
						NextRunAt:       nextRun,
					}); err != nil {
						return err
					}
					continue
				}
				if st.NextRunAt.After(now) {
					continue
				}
				prevScheduled := st.NextScheduledAt
				nextScheduled, nextRun := ComputeNextScheduledRun(prevScheduled, now, probe.interval, settings.JitterMinutes, nil)
				nowCopy := now
				if err := ext.UpsertScheduleState(lockCtx, IntelligenceTestScheduleState{
					AccountID:       acc.ID,
					ProbeType:       probe.probeType,
					NextScheduledAt: nextScheduled,
					NextRunAt:       nextRun,
					LastRunAt:       &nowCopy,
				}); err != nil {
					return err
				}
				active, activeErr := ext.HasActiveJob(lockCtx, acc.ID, probe.probeType)
				if activeErr != nil {
					s.logError("has_active_job", activeErr)
					continue
				}
				if active {
					continue
				}
				record := &IntelligenceTest{
					AccountID:       acc.ID,
					AccountName:     acc.Name,
					Platform:        acc.Platform,
					Model:           settings.Model,
					ReasoningEffort: settings.ReasoningEffort,
					Prompt:          probe.prompt,
					Status:          "queued",
					Runner:          IntelligenceTestRunnerCodex,
					ProbeType:       probe.probeType,
					TriggerSource:   IntelligenceTestTriggerAuto,
					Verdict:         IntelligenceTestVerdictUnknown,
					AutoVerdict:     IntelligenceTestVerdictUnknown,
					ScheduledAt:     &prevScheduled,
				}
				if createErr := s.repo.Create(lockCtx, record); createErr != nil {
					s.logError("schedule_enqueue", createErr)
					continue
				}
				select {
				case s.wake <- struct{}{}:
				default:
				}
			}
		}
		return nil
	})
}
