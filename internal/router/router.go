package router

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"ecopytick/internal/config"
	"ecopytick/internal/handler"
	"ecopytick/internal/model"
	"ecopytick/internal/service"
)

// New 构建 Gin 引擎并注册全部路由（PRD 第6章）
// uiHandler 为可选的 Web 控制台处理器（由 internal/ui 嵌入构建产物提供）
func New(svc *service.Service, h *handler.Handlers, cfg *config.Config, uiHandler http.Handler) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "store": svc.Store().Name()})
	})

	api := r.Group("/api/v1")

	// 公开：获取 JWT
	api.POST("/auth/token", h.Login)

	// Master：发布信号
	api.POST("/signals", h.JWTAuth(model.RoleMaster), h.PublishSignal)
	// Admin / Master：查询信号（Master 仅能看自己的）
	api.GET("/signals", h.JWTAuth(model.RoleAdmin, model.RoleMaster), h.ListSignals)

	// Slave：订阅（SSE / 长轮询）
	api.GET("/stream", h.JWTAuth(model.RoleSlave), h.Stream)
	api.GET("/signals/poll", h.JWTAuth(model.RoleSlave), h.Poll)

	// Slave：执行回报
	api.POST("/executions", h.JWTAuth(model.RoleSlave), h.AckExecution)
	// Admin / Slave：查询执行（Slave 仅能看自己的）
	api.GET("/executions", h.JWTAuth(model.RoleAdmin, model.RoleSlave), h.ListExecutions)

	// Slave：持仓映射上报 / 拉取（多 Slave 场景，按 slave_id 隔离）
	api.POST("/ticket-mappings", h.JWTAuth(model.RoleSlave), h.SaveTicketMapping)
	api.GET("/ticket-mappings", h.JWTAuth(model.RoleSlave), h.ListTicketMappings)

	// Admin / Master / Slave：账号级统计分析（非 Admin 仅能查自己的账号）
	api.GET("/analytics", h.JWTAuth(model.RoleAdmin, model.RoleMaster, model.RoleSlave), h.Analytics)

	// 账号列表：已登录角色均可查看（运维元数据，非敏感）
	api.GET("/masters", h.JWTAuth(model.RoleAdmin, model.RoleMaster, model.RoleSlave), h.ListMasters)
	api.GET("/slaves", h.JWTAuth(model.RoleAdmin, model.RoleMaster, model.RoleSlave), h.ListSlaves)

	// Admin：账号与复制关系管理（增删改 / Token / 关系）
	admin := api.Group("", h.JWTAuth(model.RoleAdmin))
	{
		admin.POST("/masters", h.CreateMaster)
		admin.DELETE("/masters/:id", h.DeleteMaster)
		admin.POST("/masters/:id/token", h.MasterToken)

		admin.POST("/slaves", h.CreateSlave)
		admin.DELETE("/slaves/:id", h.DeleteSlave)
		admin.POST("/slaves/:id/token", h.SlaveToken)

		admin.GET("/copy-relations", h.ListRelations)
		admin.POST("/copy-relations", h.CreateRelation)
		admin.PUT("/copy-relations/:id", h.UpdateRelation)
		admin.DELETE("/copy-relations/:id", h.DeleteRelation)

		admin.GET("/audits", h.ListAudits)
	}

	if cfg.Metrics.Enabled {
		r.GET(cfg.Metrics.Path, gin.WrapH(promhttp.Handler()))
	}

	// 提供 EA 文件下载（.ex5/.mq5/.mqh）：从本地 ea/ 目录读取（已防路径穿越）
	if eaDir := resolveEADir(); eaDir != "" {
		serveEA := func(c *gin.Context) {
			name := filepath.Base(c.Param("filepath"))
			if name == "" || name == "." || name == string(filepath.Separator) {
				c.Status(http.StatusBadRequest)
				return
			}
			c.Header("Content-Disposition", "attachment; filename=\""+name+"\"")
			c.File(filepath.Join(eaDir, name))
		}
		// 同时注册 HEAD，避免通配符路由的自动 HEAD 回退到 SPA（部分下载器会先发 HEAD）
		r.GET("/ea/*filepath", serveEA)
		r.HEAD("/ea/*filepath", serveEA)
	}

	// Web 控制台（SPA）：作为兜底路由，不影响 /api 与 /metrics
	if uiHandler != nil {
		r.NoRoute(func(c *gin.Context) {
			uiHandler.ServeHTTP(c.Writer, c.Request)
		})
	}

	return r
}

// resolveEADir 定位本地 ea 目录：优先取可执行文件同级的 ea/，否则回退到当前工作目录的 ea/
func resolveEADir() string {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "ea")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	if info, err := os.Stat("ea"); err == nil && info.IsDir() {
		if abs, err := filepath.Abs("ea"); err == nil {
			return abs
		}
	}
	return ""
}
