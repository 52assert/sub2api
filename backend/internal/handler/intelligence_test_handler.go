package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type IntelligenceTestHandler struct {
	tests *service.IntelligenceTestService
}

func NewIntelligenceTestHandler(tests *service.IntelligenceTestService) *IntelligenceTestHandler {
	return &IntelligenceTestHandler{tests: tests}
}

// Create is registered only on the admin account-management router.
func (h *IntelligenceTestHandler) Create(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid account ID")
		return
	}
	var req struct {
		Model           string `json:"model" binding:"max=200"`
		ReasoningEffort string `json:"reasoning_effort" binding:"max=16"`
		Prompt          string `json:"prompt" binding:"max=32768"`
		Runner          string `json:"runner" binding:"omitempty,oneof=codex_cli"`
		ProbeType       string `json:"probe_type" binding:"omitempty,oneof=dingdong pelican custom"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid model, thinking level or prompt")
		return
	}
	record, err := h.tests.CreateWithOptions(c.Request.Context(), service.IntelligenceTestCreateOptions{
		AccountID:       id,
		Model:           req.Model,
		ReasoningEffort: req.ReasoningEffort,
		Prompt:          req.Prompt,
		Runner:          req.Runner,
		ProbeType:       req.ProbeType,
		TriggerSource:   service.IntelligenceTestTriggerManual,
	})
	if response.ErrorFrom(c, err) {
		return
	}
	response.Accepted(c, record)
}

func (h *IntelligenceTestHandler) List(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not found in context")
		return
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	result, err := h.tests.ListForViewer(c.Request.Context(), service.IntelligenceTestViewer{
		UserID:         subject.UserID,
		IsAdmin:        role == service.RoleAdmin,
		AcceptLanguage: c.GetHeader("Accept-Language"),
	})
	if response.ErrorFrom(c, err) {
		return
	}
	if result.Items == nil {
		result.Items = []*service.IntelligenceTest{}
	}
	if result.Targets == nil {
		result.Targets = []service.IntelligenceTestTarget{}
	}
	response.Success(c, result)
}

func (h *IntelligenceTestHandler) GetByID(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid test ID")
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not found in context")
		return
	}
	role, _ := middleware.GetUserRoleFromContext(c)
	record, err := h.tests.GetByIDForViewer(c.Request.Context(), id, service.IntelligenceTestViewer{
		UserID:         subject.UserID,
		IsAdmin:        role == service.RoleAdmin,
		AcceptLanguage: c.GetHeader("Accept-Language"),
	})
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, record)
}

// GetSettings returns the global auto-schedule settings (admin only).
func (h *IntelligenceTestHandler) GetSettings(c *gin.Context) {
	settings, err := h.tests.GetSettings(c.Request.Context())
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, settings)
}

// UpdateSettings updates global auto-schedule settings (admin only).
func (h *IntelligenceTestHandler) UpdateSettings(c *gin.Context) {
	var req service.IntelligenceTestScheduleSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid intelligence test schedule settings")
		return
	}
	saved, err := h.tests.UpdateSettings(c.Request.Context(), req)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, saved)
}

// UpdateVerdict sets an admin manual override verdict on a test record.
func (h *IntelligenceTestHandler) UpdateVerdict(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid test ID")
		return
	}
	var req struct {
		Verdict string `json:"verdict" binding:"required,oneof=pass fail"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid verdict")
		return
	}
	updated, err := h.tests.UpdateVerdict(c.Request.Context(), id, req.Verdict)
	if response.ErrorFrom(c, err) {
		return
	}
	response.Success(c, updated)
}
