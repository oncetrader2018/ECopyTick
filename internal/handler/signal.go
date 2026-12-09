package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"ecopytick/internal/metrics"
	"ecopytick/internal/model"
	"ecopytick/internal/store"
)

// PublishSignal POST /api/v1/signals  （PRD A-01 / 6.1）
func (h *Handlers) PublishSignal(c *gin.Context) {
	claims := claimsOf(c)
	var sig model.Signal
	if err := c.ShouldBindJSON(&sig); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 安全：MasterID 以鉴权身份为准，防止伪造
	sig.MasterID = claims.Sub

	if err := validateSignal(&sig); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	start := nowMillis()
	if err := h.svc.Publish(c.Request.Context(), &sig); err != nil {
		if err == store.ErrExistsSignal {
			c.JSON(http.StatusOK, gin.H{"status": "duplicate", "signal_id": sig.SignalID})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	metrics.SignalsTotal.WithLabelValues(string(sig.Event)).Inc()
	if sig.Timestamp > 0 {
		latency := float64(start - sig.Timestamp)
		if latency >= 0 {
			metrics.SignalLatency.Observe(latency)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "accepted",
		"signal_id": sig.SignalID,
		"seq":       sig.Seq,
	})
}

func validateSignal(s *model.Signal) error {
	if s.Event == "" {
		return errStr("event is required")
	}
	if s.Ticket == 0 {
		return errStr("ticket is required")
	}
	if s.Symbol == "" {
		return errStr("symbol is required")
	}
	if s.Type == "" {
		return errStr("type is required")
	}
	switch s.Event {
	case model.EventOpen, model.EventClose, model.EventModify,
		model.EventPartialClose, model.EventPendingOpen,
		model.EventPendingCancel, model.EventPendingModify:
	default:
		return errStr("unknown event type: " + string(s.Event))
	}
	return nil
}

// ListSignals GET /api/v1/signals  （PRD A-09 / 6.5，Admin）
// 支持筛选参数：master、ticket、type（方向）、status、start、end、limit
func (h *Handlers) ListSignals(c *gin.Context) {
	claims := claimsOf(c)
	var f store.SignalFilter
	// Master 仅能查看自己的信号；Admin 可按 master 参数筛选
	if claims.Role == model.RoleMaster {
		f.MasterID = claims.Sub
	} else {
		f.MasterID = c.Query("master")
	}
	if v := c.Query("ticket"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.Ticket = n
		}
	}
	if v := c.Query("type"); v != "" {
		f.Type = model.OrderType(v)
	}
	if v := c.Query("status"); v != "" {
		f.Status = model.SignalStatus(v)
	}
	if v := c.Query("start"); v != "" {
		if t, ok := parseTime(v); ok {
			f.StartTime = t
		}
	}
	if v := c.Query("end"); v != "" {
		if t, ok := parseTime(v); ok {
			f.EndTime = t
		}
	}
	f.Limit = 100
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	signals, err := h.svc.Store().ListSignals(c.Request.Context(), f)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"signals": signals})
}

type strError string

func (e strError) Error() string { return string(e) }
func errStr(s string) error      { return strError(s) }
