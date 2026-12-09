package model

import "time"

// EventType 交易信号事件类型（PRD 15.1）
type EventType string

const (
	EventOpen          EventType = "OPEN"
	EventClose         EventType = "CLOSE"
	EventModify        EventType = "MODIFY"
	EventPartialClose  EventType = "PARTIAL_CLOSE"
	EventPendingOpen   EventType = "PENDING_OPEN"
	EventPendingCancel EventType = "PENDING_CANCEL"
	EventPendingModify EventType = "PENDING_MODIFY"
)

// OrderType 买卖/挂单方向
type OrderType string

const (
	Buy       OrderType = "BUY"
	Sell      OrderType = "SELL"
	BuyLimit  OrderType = "BUY_LIMIT"
	SellLimit OrderType = "SELL_LIMIT"
	BuyStop   OrderType = "BUY_STOP"
	SellStop  OrderType = "SELL_STOP"
	BuyStopLimit  OrderType = "BUY_STOP_LIMIT"
	SellStopLimit OrderType = "SELL_STOP_LIMIT"
)

// SignalStatus 信号状态（PRD 7.2）
type SignalStatus string

const (
	SignalPending SignalStatus = "PENDING"
	SignalSent    SignalStatus = "SENT"
	SignalAcked   SignalStatus = "ACKED"
	SignalFailed  SignalStatus = "FAILED"
	SignalExpired SignalStatus = "EXPIRED"
)

// ExecutionStatus 执行状态（PRD 7.3）
type ExecutionStatus string

const (
	ExecFilled   ExecutionStatus = "FILLED"
	ExecPartial  ExecutionStatus = "PARTIAL"
	ExecRejected ExecutionStatus = "REJECTED"
	ExecError    ExecutionStatus = "ERROR"
)

// Role 账号角色（PRD 第4章）
type Role string

const (
	RoleMaster Role = "master"
	RoleSlave  Role = "slave"
	RoleAdmin  Role = "admin"
)

// Signal 交易信号（PRD 6.1），Seq 为服务端单调递增序号，用于长轮询排序
type Signal struct {
	SignalID  string       `json:"signal_id"`
	MasterID  string       `json:"master_id"`
	Event     EventType    `json:"event"`
	Ticket    int64        `json:"ticket"`
	Symbol    string       `json:"symbol"`
	Type      OrderType    `json:"type"`
	Volume    float64      `json:"volume"`
	Price     float64      `json:"price"`
	Point     float64      `json:"point"`
	SL        float64      `json:"sl"`
	TP        float64      `json:"tp"`
	Timestamp int64        `json:"timestamp"`
	Magic     int64        `json:"magic"`
	Comment   string       `json:"comment"`
	Status    SignalStatus `json:"status"`
	Seq       uint64       `json:"seq,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
}

// Execution Slave 执行回报（PRD 6.4）
type Execution struct {
	ID          string          `json:"id"`
	SignalID    string          `json:"signal_id"`
	SlaveID     string          `json:"slave_id"`
	Status      ExecutionStatus `json:"status"`
	SlaveTicket int64           `json:"slave_ticket"`
	Price       float64         `json:"price"`
	Point       float64         `json:"point"`
	Error       string          `json:"error"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Master 主账号
type Master struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	APIKey    string    `json:"api_key"`
	APISecret string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

// Slave 从账号
type Slave struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	APIKey    string    `json:"api_key"`
	APISecret string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

// CopyMode 复制手数模式
type CopyMode string

const (
	CopyRatio    CopyMode = "ratio"    // 比例手数
	CopyFixed    CopyMode = "fixed"    // 固定手数
	CopyNetRatio CopyMode = "netratio" // 净值比例
)

// CopyRelation 复制关系与风控配置（PRD 5.4 / 15.2）
type CopyRelation struct {
	ID            string            `json:"id"`
	MasterID      string            `json:"master_id"`
	SlaveID       string            `json:"slave_id"`
	Enabled       bool              `json:"enabled"`
	CopyMode      CopyMode          `json:"copy_mode"`
	Ratio         float64           `json:"ratio"`
	FixedLot      float64           `json:"fixed_lot"`
	MaxLot        float64           `json:"max_lot"`
	SymbolMapping map[string]string `json:"symbol_mapping"`
	MaxDailyLoss  float64           `json:"max_daily_loss"`
	MaxDrawdown   float64           `json:"max_drawdown"`
	Slippage      int               `json:"slippage"`
	CreatedAt     time.Time         `json:"created_at"`
}

// TicketMapping Master Ticket -> Slave Ticket
type TicketMapping struct {
	MasterID     string    `json:"master_id"`
	SlaveID      string    `json:"slave_id"`
	MasterTicket int64     `json:"master_ticket"`
	SlaveTicket  int64     `json:"slave_ticket"`
	Symbol       string    `json:"symbol"`
	CreatedAt    time.Time `json:"created_at"`
}

// AuditLog 操作审计日志（PRD 7.1）
type AuditLog struct {
	ID        string    `json:"id"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}
