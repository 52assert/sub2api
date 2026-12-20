package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// SetCustomCodexForecastResetService attaches the hourly forecast reset service
// without changing the existing SettingHandler constructor signature.
func (h *SettingHandler) SetCustomCodexForecastResetService(s *service.CustomCodexForecastResetService) {
	if h == nil {
		return
	}
	h.codexForecastReset = s
}

func (h *SettingHandler) codexAutoResetService(c *gin.Context) (*service.CustomCodexForecastResetService, bool) {
	if h == nil || h.codexForecastReset == nil {
		response.Error(c, http.StatusServiceUnavailable, "Codex auto reset service is unavailable")
		return nil, false
	}
	return h.codexForecastReset, true
}

// GetCodexAutoResetSettings returns the global Codex auto reset state.
// GET /api/v1/admin/settings/codex-auto-reset
func (h *SettingHandler) GetCodexAutoResetSettings(c *gin.Context) {
	svc, ok := h.codexAutoResetService(c)
	if !ok {
		return
	}
	state, err := svc.GetState(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, state)
}

type updateCodexAutoResetSettingsRequest struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

// UpdateCodexAutoResetSettings enables or disables the hourly Codex auto reset.
// PUT /api/v1/admin/settings/codex-auto-reset
func (h *SettingHandler) UpdateCodexAutoResetSettings(c *gin.Context) {
	svc, ok := h.codexAutoResetService(c)
	if !ok {
		return
	}
	var req updateCodexAutoResetSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "enabled is required")
		return
	}
	state, err := svc.SetEnabled(c.Request.Context(), *req.Enabled)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, state)
}

// RunCodexAutoResetNow schedules an immediate check of the forecast endpoint.
// POST /api/v1/admin/settings/codex-auto-reset/run
func (h *SettingHandler) RunCodexAutoResetNow(c *gin.Context) {
	svc, ok := h.codexAutoResetService(c)
	if !ok {
		return
	}
	state, err := svc.TriggerNow(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, state)
}
