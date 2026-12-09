package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ecopytick/internal/metrics"
	"ecopytick/internal/model"
)

// AckExecution POST /api/v1/executions  （PRD A-08 / 6.4）
func (h *Handlers) AckExecution(c *gin.Context) {
	claims := claimsOf(c)
	var exec model.Execution
	if err := c.ShouldBindJSON(&exec); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 安全：slave_id 以鉴权身份为准
	exec.SlaveID = claims.Sub

	if exec.SignalID == "" || exec.Status == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "signal_id and status are required"})
		return
	}

	if err := h.svc.AckExecution(c.Request.Context(), &exec); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	metrics.ExecutionsTotal.WithLabelValues(string(exec.Status)).Inc()
	if exec.Status == model.ExecRejected || exec.Status == model.ExecError {
		metrics.ExecutionsFailed.Inc()
	}

	c.JSON(http.StatusOK, gin.H{"status": "acknowledged", "id": exec.ID})
}

// ListExecutions GET /api/v1/executions  （PRD 6.5，Admin）
func (h *Handlers) ListExecutions(c *gin.Context) {
	claims := claimsOf(c)
	signalID := c.Query("signal")
	slaveID := c.Query("slave")
	// Slave 仅能查看自己的执行回报；Admin 可按 slave 参数筛选
	if claims.Role == model.RoleSlave {
		slaveID = claims.Sub
	}
	limit := 100
	if v := c.Query("limit"); v != "" {
		if n, err := atoiSafe(v); err == nil && n > 0 {
			limit = n
		}
	}
	execs, err := h.svc.Store().ListExecutions(c.Request.Context(), signalID, slaveID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"executions": execs})
}
