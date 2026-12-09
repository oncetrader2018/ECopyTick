package store

import (
	"context"
	"errors"
	"time"

	"ecopytick/internal/model"
)

// 通用错误
var (
	ErrNotFound     = errors.New("not found")
	ErrDuplicate    = errors.New("duplicate")
	ErrExistsSignal = errors.New("signal already exists")
)

// Store 持久化与查询接口（实时分发在 service 层完成，见 service.Service）
// 不同后端（memory / redis / postgres）实现该接口。
type Store interface {
	Name() string
	Close() error

	// ---- 信号 ----
	SaveSignal(ctx context.Context, s *model.Signal) error
	GetSignal(ctx context.Context, signalID string) (*model.Signal, error)
	HasSignal(ctx context.Context, signalID string) (bool, error)
	ListSignals(ctx context.Context, f SignalFilter) ([]model.Signal, error)
	UpdateSignalStatus(ctx context.Context, signalID string, status model.SignalStatus) error

	// ---- 执行回报 ----
	SaveExecution(ctx context.Context, e *model.Execution) error
	ListExecutions(ctx context.Context, signalID, slaveID string, limit int) ([]model.Execution, error)

	// ---- 账号 ----
	SaveMaster(ctx context.Context, m *model.Master) error
	GetMaster(ctx context.Context, id string) (*model.Master, error)
	ListMasters(ctx context.Context) ([]model.Master, error)
	DeleteMaster(ctx context.Context, id string) error

	SaveSlave(ctx context.Context, s *model.Slave) error
	GetSlave(ctx context.Context, id string) (*model.Slave, error)
	ListSlaves(ctx context.Context) ([]model.Slave, error)
	DeleteSlave(ctx context.Context, id string) error

	// ---- 复制关系 ----
	SaveRelation(ctx context.Context, r *model.CopyRelation) error
	GetRelation(ctx context.Context, id string) (*model.CopyRelation, error)
	ListRelations(ctx context.Context, masterID, slaveID string) ([]model.CopyRelation, error)
	DeleteRelation(ctx context.Context, id string) error

	// ---- Ticket 映射 ----
	SaveTicketMapping(ctx context.Context, m *model.TicketMapping) error
	GetTicketMapping(ctx context.Context, masterID string, masterTicket int64, slaveID string) (*model.TicketMapping, error)
	ListTicketMappings(ctx context.Context, slaveID, masterID string) ([]model.TicketMapping, error)

	// ---- 审计 ----
	SaveAudit(ctx context.Context, a *model.AuditLog) error
	ListAudits(ctx context.Context, limit int) ([]model.AuditLog, error)
}

// SignalFilter 信号列表筛选条件（PRD 仪表盘/信号流水查询）
// 任意字段为零值（空串/0/未设置）均表示不限制该项。
type SignalFilter struct {
	MasterID  string             // 按 Master 账号过滤
	Ticket    int64              // 按 Ticket 过滤
	Type      model.OrderType    // 按方向（订单类型）过滤
	Status    model.SignalStatus // 按信号状态过滤
	StartTime time.Time          // 时间范围起点（含），按 created_at
	EndTime   time.Time          // 时间范围终点（含），按 created_at
	Limit     int                // 返回条数上限，<=0 表示不限制
}
