package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"ecopytick/internal/model"
)

// ---- Master ----

type createAccountReq struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MasterToken POST /api/v1/masters/:id/token
// 管理员为指定 Master 直接签发 JWT（api_secret 不下发前端，无法走 key/secret 换 Token）
func (h *Handlers) MasterToken(c *gin.Context) {
	id := c.Param("id")
	tok, err := h.svc.IssueAccountToken(c.Request.Context(), id, model.RoleMaster)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": tok, "role": model.RoleMaster, "id": id})
}

// SlaveToken POST /api/v1/slaves/:id/token —— 同上，面向 Slave
func (h *Handlers) SlaveToken(c *gin.Context) {
	id := c.Param("id")
	tok, err := h.svc.IssueAccountToken(c.Request.Context(), id, model.RoleSlave)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": tok, "role": model.RoleSlave, "id": id})
}

func (h *Handlers) ListMasters(c *gin.Context) {
	ms, err := h.svc.Store().ListMasters(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"masters": ms})
}

func (h *Handlers) CreateMaster(c *gin.Context) {
	var req createAccountReq
	_ = c.ShouldBindJSON(&req)
	if req.ID == "" {
		req.ID = "master-" + uuid.NewString()[:8]
	}
	m := &model.Master{
		ID:        req.ID,
		Name:      req.Name,
		APIKey:    "mk_" + uuid.NewString(),
		APISecret: uuid.NewString(),
		CreatedAt: time.Now(),
	}
	if err := h.svc.Store().SaveMaster(c.Request.Context(), m); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, m)
}

func (h *Handlers) DeleteMaster(c *gin.Context) {
	if err := h.svc.Store().DeleteMaster(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- Slave ----

func (h *Handlers) ListSlaves(c *gin.Context) {
	ss, err := h.svc.Store().ListSlaves(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"slaves": ss})
}

func (h *Handlers) CreateSlave(c *gin.Context) {
	var req createAccountReq
	_ = c.ShouldBindJSON(&req)
	if req.ID == "" {
		req.ID = "slave-" + uuid.NewString()[:8]
	}
	s := &model.Slave{
		ID:        req.ID,
		Name:      req.Name,
		APIKey:    "sk_" + uuid.NewString(),
		APISecret: uuid.NewString(),
		CreatedAt: time.Now(),
	}
	if err := h.svc.Store().SaveSlave(c.Request.Context(), s); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, s)
}

func (h *Handlers) DeleteSlave(c *gin.Context) {
	if err := h.svc.Store().DeleteSlave(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- Copy Relations ----

func (h *Handlers) ListRelations(c *gin.Context) {
	rels, err := h.svc.Store().ListRelations(c.Request.Context(), c.Query("master"), c.Query("slave"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"relations": rels})
}

func (h *Handlers) CreateRelation(c *gin.Context) {
	var r model.CopyRelation
	if err := c.ShouldBindJSON(&r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if r.ID == "" {
		r.ID = "rel-" + uuid.NewString()[:8]
	}
	if r.CopyMode == "" {
		r.CopyMode = model.CopyRatio
	}
	if r.SymbolMapping == nil {
		r.SymbolMapping = map[string]string{}
	}
	r.CreatedAt = time.Now()
	if err := h.svc.Store().SaveRelation(c.Request.Context(), &r); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, r)
}

func (h *Handlers) UpdateRelation(c *gin.Context) {
	id := c.Param("id")
	existing, err := h.svc.Store().GetRelation(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "relation not found"})
		return
	}
	var patch model.CopyRelation
	if err := c.ShouldBindJSON(&patch); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// 仅更新风控/复制字段，保留主键
	if patch.CopyMode != "" {
		existing.CopyMode = patch.CopyMode
	}
	if patch.Ratio != 0 {
		existing.Ratio = patch.Ratio
	}
	if patch.FixedLot != 0 {
		existing.FixedLot = patch.FixedLot
	}
	if patch.MaxLot != 0 {
		existing.MaxLot = patch.MaxLot
	}
	if patch.MaxDailyLoss != 0 {
		existing.MaxDailyLoss = patch.MaxDailyLoss
	}
	if patch.MaxDrawdown != 0 {
		existing.MaxDrawdown = patch.MaxDrawdown
	}
	if patch.Slippage != 0 {
		existing.Slippage = patch.Slippage
	}
	existing.Enabled = patch.Enabled
	if patch.SymbolMapping != nil {
		existing.SymbolMapping = patch.SymbolMapping
	}
	if err := h.svc.Store().SaveRelation(c.Request.Context(), existing); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, existing)
}

func (h *Handlers) DeleteRelation(c *gin.Context) {
	if err := h.svc.Store().DeleteRelation(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- Audit ----

func (h *Handlers) ListAudits(c *gin.Context) {
	limit := 100
	if v := c.Query("limit"); v != "" {
		if n, err := atoiSafe(v); err == nil && n > 0 {
			limit = n
		}
	}
	audits, err := h.svc.Store().ListAudits(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"audits": audits})
}
