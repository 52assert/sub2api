package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/util/logredact"
)

const (
	IntelligenceTestRetention     = 10
	IntelligenceTestTimeout       = 15 * time.Minute
	DefaultIntelligenceTestPrompt = "生成 html，内容是 svg 绘制鹈鹕骑自行车 2D 动画，不用进行测试"
	IntelligenceTestRunnerHTTP    = "http"
	IntelligenceTestRunnerCodex   = "codex_cli"
)

var (
	ErrIntelligenceTestQueueFull = infraerrors.TooManyRequests("INTELLIGENCE_TEST_QUEUE_FULL", "The test queue is full. Please try again later.")
	ErrIntelligenceTestNotFound  = infraerrors.NotFound("INTELLIGENCE_TEST_NOT_FOUND", "Test record not found.")
)

// IntelligenceTest stores test metadata and verdict details.
// AccountID is never serialized in JSON; non-admin views mask AccountName/DisplayName to group names.
type IntelligenceTest struct {
	ID              int64      `json:"id"`
	AccountID       int64      `json:"-"`
	AccountName     string     `json:"account_name"`
	DisplayName     string     `json:"display_name,omitempty"`
	TargetKey       string     `json:"target_key,omitempty"`
	GroupNames      []string   `json:"group_names,omitempty"`
	Platform        string     `json:"platform"`
	Model           string     `json:"model"`
	ReasoningEffort string     `json:"reasoning_effort"`
	Prompt          string     `json:"prompt"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	ScheduledAt     *time.Time `json:"scheduled_at,omitempty"`
	DurationMS      int64      `json:"duration_ms"`
	Output          string     `json:"output,omitempty"`
	OutputPreview   string     `json:"output_preview,omitempty"`
	Error           string     `json:"error,omitempty"`
	Runner          string     `json:"runner"`
	RunnerVersion   string     `json:"runner_version"`
	EffectiveModel  string     `json:"effective_model"`
	ArtifactName    string     `json:"artifact_name"`
	FinalMessage    string     `json:"final_message"`
	ProbeType       string     `json:"probe_type"`
	TriggerSource   string     `json:"trigger_source"`
	Verdict         string     `json:"verdict"`
	AutoVerdict     string     `json:"auto_verdict"`
	VerdictReason   string     `json:"verdict_reason,omitempty"`
	ManualOverride  bool       `json:"manual_override"`
	SVGNodeCount    int        `json:"svg_node_count,omitempty"`
}

type IntelligenceTestRepository interface {
	Create(context.Context, *IntelligenceTest) error
	ClaimNext(context.Context) (*IntelligenceTest, error)
	Finish(context.Context, *IntelligenceTest) error
	List(context.Context) ([]*IntelligenceTest, error)
	GetByID(context.Context, int64) (*IntelligenceTest, error)
	RecoverInterrupted(context.Context, time.Time) error
}

type intelligenceTestGenerator interface {
	ValidateIntelligenceTestRunner(context.Context, *Account, string, string, string) error
	RunIntelligenceTestDetailed(context.Context, int64, string, string, string, string) (IntelligenceTestGenerationResult, error)
}

type IntelligenceTestGenerationResult struct {
	Output         string
	RunnerVersion  string
	EffectiveModel string
	ArtifactName   string
	FinalMessage   string
}

// IntelligenceTestService drains a durable queue independently of HTTP request lifetimes.
type IntelligenceTestService struct {
	repo         IntelligenceTestRepository
	accounts     AccountRepository
	generator    intelligenceTestGenerator
	ctx          context.Context
	cancel       context.CancelFunc
	wake         chan struct{}
	scheduleWake chan struct{}
	wg           sync.WaitGroup
	startOnce    sync.Once
	stopOnce     sync.Once
}

func NewIntelligenceTestService(repo IntelligenceTestRepository, accounts AccountRepository, generator intelligenceTestGenerator) *IntelligenceTestService {
	ctx, cancel := context.WithCancel(context.Background())
	return &IntelligenceTestService{
		repo:         repo,
		accounts:     accounts,
		generator:    generator,
		ctx:          ctx,
		cancel:       cancel,
		wake:         make(chan struct{}, 2),
		scheduleWake: make(chan struct{}, 2),
	}
}

func (s *IntelligenceTestService) Create(ctx context.Context, accountID int64, model, effort, prompt string, runners ...string) (*IntelligenceTest, error) {
	runner := ""
	if len(runners) > 0 {
		runner = runners[0]
	}
	return s.CreateWithOptions(ctx, IntelligenceTestCreateOptions{
		AccountID:       accountID,
		Model:           model,
		ReasoningEffort: effort,
		Prompt:          prompt,
		Runner:          runner,
		TriggerSource:   IntelligenceTestTriggerManual,
	})
}

func (s *IntelligenceTestService) CreateWithOptions(ctx context.Context, opts IntelligenceTestCreateOptions) (*IntelligenceTest, error) {
	runner := IntelligenceTestRunnerCodex
	if strings.TrimSpace(opts.Runner) != "" {
		runner = strings.TrimSpace(opts.Runner)
	}
	if runner != IntelligenceTestRunnerCodex {
		return nil, infraerrors.BadRequest("INVALID_TEST_RUNNER", "Select a valid test runner.")
	}
	settings, _ := s.GetSettings(ctx)
	triggerSource := strings.ToLower(strings.TrimSpace(opts.TriggerSource))
	if triggerSource != IntelligenceTestTriggerAuto {
		triggerSource = IntelligenceTestTriggerManual
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" && triggerSource == IntelligenceTestTriggerAuto {
		model = strings.TrimSpace(settings.Model)
	}
	effort := strings.ToLower(strings.TrimSpace(opts.ReasoningEffort))
	if effort == "" {
		effort = "default"
	}
	if model == "" || len(model) > 200 || strings.ContainsAny(model, "\r\n\x00") {
		return nil, infraerrors.BadRequest("INVALID_TEST_MODEL", "Select a valid text model.")
	}
	switch effort {
	case "default", "none", "minimal", "low", "medium", "high", "xhigh", "max":
	default:
		return nil, infraerrors.BadRequest("INVALID_REASONING_EFFORT", "Invalid thinking level.")
	}
	prompt := strings.TrimSpace(opts.Prompt)
	explicitProbe := strings.ToLower(strings.TrimSpace(opts.ProbeType))
	if prompt == "" {
		switch explicitProbe {
		case IntelligenceTestProbeDingdong:
			prompt = settings.DingdongPrompt
			if strings.TrimSpace(prompt) == "" {
				prompt = DefaultDingdongPrompt
			}
		case IntelligenceTestProbePelican:
			prompt = settings.PelicanPrompt
			if strings.TrimSpace(prompt) == "" {
				prompt = DefaultIntelligenceTestPrompt
			}
		default:
			prompt = DefaultIntelligenceTestPrompt
		}
	}
	if len(prompt) > 32*1024 {
		return nil, infraerrors.BadRequest("TEST_PROMPT_TOO_LONG", "Prompt must be at most 32 KiB.")
	}
	probeType := DetectIntelligenceProbeType(explicitProbe, prompt)
	account, err := s.accounts.GetByID(ctx, opts.AccountID)
	if err != nil {
		return nil, err
	}
	if err := s.generator.ValidateIntelligenceTestRunner(ctx, account, model, effort, runner); err != nil {
		return nil, err
	}
	record := &IntelligenceTest{
		AccountID:       opts.AccountID,
		AccountName:     account.Name,
		Platform:        account.Platform,
		Model:           model,
		ReasoningEffort: effort,
		Prompt:          prompt,
		Status:          "queued",
		Runner:          runner,
		ProbeType:       probeType,
		TriggerSource:   triggerSource,
		Verdict:         IntelligenceTestVerdictUnknown,
		AutoVerdict:     IntelligenceTestVerdictUnknown,
		ScheduledAt:     opts.ScheduledAt,
	}
	if err := s.repo.Create(ctx, record); err != nil {
		return nil, err
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return record, nil
}

func (s *IntelligenceTestService) List(ctx context.Context) ([]*IntelligenceTest, error) {
	return s.repo.List(ctx)
}
func (s *IntelligenceTestService) GetByID(ctx context.Context, id int64) (*IntelligenceTest, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *IntelligenceTestService) Start() {
	if s == nil {
		return
	}
	s.startOnce.Do(func() {
		for i := 0; i < 2; i++ {
			s.wg.Add(1)
			go s.worker()
		}
		s.wg.Add(1)
		go s.recoverLoop()
		if s.extRepo() != nil {
			s.wg.Add(1)
			go s.scheduleLoop()
		}
	})
}

func (s *IntelligenceTestService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() { s.cancel(); s.wg.Wait() })
}

func (s *IntelligenceTestService) worker() {
	defer s.wg.Done()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		if s.ctx.Err() != nil {
			return
		}
		ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
		record, err := s.repo.ClaimNext(ctx)
		cancel()
		if err != nil {
			s.logError("claim", err)
		}
		if err == nil && record != nil {
			s.run(record)
			continue
		}
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
	}
}

func (s *IntelligenceTestService) recoverLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
		err := s.repo.RecoverInterrupted(ctx, time.Now().Add(-IntelligenceTestTimeout-2*time.Minute))
		cancel()
		if err != nil {
			s.logError("recover", err)
		}
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *IntelligenceTestService) run(record *IntelligenceTest) {
	ctx, cancel := context.WithTimeout(s.ctx, IntelligenceTestTimeout)
	defer cancel()
	output, err := s.generate(ctx, record)
	if err == nil {
		err = ctx.Err()
	}
	completed := time.Now()
	record.CompletedAt = &completed
	if record.StartedAt != nil {
		record.DurationMS = completed.Sub(*record.StartedAt).Milliseconds()
		if record.DurationMS < 0 {
			record.DurationMS = 0
		}
	}
	record.Status = "succeeded"
	record.Output = output
	if err != nil {
		record.Status = "failed"
		record.Output = ""
		record.FinalMessage = ""
		// Upstream errors can contain endpoints, credential fragments and provider account identity.
		// Only fixed messages belong in the result shared with every user. CLI
		// diagnostics remain private while their classified cause is actionable.
		var cliFailure *intelligenceCLIError
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			record.Error = "Test timed out after 15 minutes."
		case errors.Is(err, context.Canceled):
			record.Error = "Test interrupted by a server restart. Please run it again."
		case errors.As(err, &cliFailure) && cliFailure.publicMessage != "":
			record.Error = cliFailure.publicMessage
		default:
			record.Error = "Generation failed. Check the account, model and thinking level, then try again."
		}
		s.logError(fmt.Sprintf("generate record=%d", record.ID), err)
	}
	var keywords []string
	if settings, settingsErr := s.GetSettings(context.Background()); settingsErr == nil {
		keywords = settings.DingdongKeywords
	}
	EvaluateIntelligenceRecord(record, keywords)
	// Persist even if the upstream request timed out or the server is shutting down.
	for attempt := 0; attempt < 3; attempt++ {
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 2*time.Second)
		finishErr := s.repo.Finish(finishCtx, record)
		finishCancel()
		if finishErr == nil || errors.Is(finishErr, ErrIntelligenceTestNotFound) {
			return
		}
		s.logError("finish", finishErr)
	}
}

func (s *IntelligenceTestService) generate(ctx context.Context, record *IntelligenceTest) (output string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			output = ""
			err = fmt.Errorf("generation panic: %v", recovered)
		}
	}()
	// Older persisted HTTP jobs remain visible in history, but must never use
	// the retired transport after a server upgrade.
	if record.Runner != IntelligenceTestRunnerCodex {
		return "", &intelligenceCLIError{cause: errors.New("retired intelligence test runner"), publicMessage: "HTTP tests are no longer supported. Please submit a new Codex CLI test."}
	}
	result, generationErr := s.generator.RunIntelligenceTestDetailed(ctx, record.AccountID, record.Model, record.Prompt, record.ReasoningEffort, IntelligenceTestRunnerCodex)
	record.RunnerVersion = result.RunnerVersion
	record.EffectiveModel = result.EffectiveModel
	record.ArtifactName = result.ArtifactName
	if generationErr == nil {
		record.FinalMessage = result.FinalMessage
	}
	return result.Output, generationErr
}

func (s *IntelligenceTestService) logError(operation string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	logger.LegacyPrintf("service.intelligence_test", "[IntelligenceTest] %s: %s", operation, logredact.RedactText(err.Error()))
}
