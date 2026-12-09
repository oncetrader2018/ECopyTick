package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ecopytick/internal/model"
)

// SaveTicketMapping POST /api/v1/ticket-mappings
// Slave 在开仓/挂单成功后，把本端的 slave_ticket 上报到 PG。
// slave_id 以鉴权身份为准（Slave Token 自带），master_id 来自请求体。
func (h *Handlers) SaveTicketMapping(c *gin.Context) {
	claims := claimsOf(c)
	var m model.TicketMapping
	if err := c.ShouldBindJSON(&m); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	m.SlaveID = claims.Sub // 安全：以鉴权身份为准，Slave 无法伪造他人映射
	if m.MasterID == "" || m.MasterTicket == 0 || m.SlaveTicket == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "master_id, master_ticket, slave_ticket are required"})
		return
	}
	if err := h.svc.Store().SaveTicketMapping(c.Request.Context(), &m); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "saved"})
}

// ListTicketMappings GET /api/v1/ticket-mappings
// Slave 启动时拉取自己的映射（按鉴权身份 slave_id 过滤），用于灾后恢复 / 迁移。
func (h *Handlers) ListTicketMappings(c *gin.Context) {
	claims := claimsOf(c)
	masterID := c.Query("master_id")
	list, err := h.svc.Store().ListTicketMappings(c.Request.Context(), claims.Sub, masterID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"mappings": list})
}
