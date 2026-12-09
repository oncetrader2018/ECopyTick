package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"ecopytick/internal/model"
	"ecopytick/internal/store"
)

// AccountStats 账号级统计：单量、盈利点数、止损点数、纯盈利点数
type AccountStats struct {
	Role      string  `json:"role"`
	ID        string  `json:"id"`
	Trades    int     `json:"trades"`         // 单量（回合交易数 = 成对的开/平）
	ProfitPts float64 `json:"profit_points"`  // 盈利点数（毛利，正盈利之和）
	LossPts   float64 `json:"loss_points"`    // 止损点数（毛损，负盈利绝对值之和）
	NetPts    float64 `json:"net_points"`     // 纯盈利点数（净利 = 盈利 - 止损）
}

// Analytics GET /api/v1/analytics?role=master|slave&id=xxx
// 账号级统计分析：单量、盈利点数、止损点数、纯盈利点数（点数 = 价格差 / 品种最小价位）
func (h *Handlers) Analytics(c *gin.Context) {
	claims := claimsOf(c)
	role := c.Query("role")
	id := c.Query("id")
	// 非 Admin 仅能查询自己账号的数据（角色与 ID 以鉴权身份为准）
	if claims.Role != model.RoleAdmin {
		role = string(claims.Role)
		id = claims.Sub
	}
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id required"})
		return
	}
	var s AccountStats
	s.Role = role
	s.ID = id
	ctx := c.Request.Context()
	if role == "slave" {
		h.slaveStats(ctx, id, &s)
	} else {
		h.masterStats(ctx, id, &s)
	}
	c.JSON(http.StatusOK, s)
}

func dirOf(t model.OrderType) int {
	switch t {
	case model.Buy:
		return 1
	case model.Sell:
		return -1
	}
	return 0
}

// tradePoints 计算单笔回合交易的盈亏点数：方向 * (平仓价 - 开仓价) / 最小价位
func tradePoints(openPrice, closePrice, point float64, dir int) float64 {
	if point <= 0 {
		return 0
	}
	return float64(dir) * (closePrice - openPrice) / point
}

func acc(s *AccountStats, pts float64) {
	if pts > 0 {
		s.ProfitPts += pts
	} else if pts < 0 {
		s.LossPts += -pts
	}
	s.NetPts += pts
}

// masterStats 统计 Master 账号：按 ticket 配对 OPEN/CLOSE 信号
func (h *Handlers) masterStats(ctx context.Context, id string, s *AccountStats) {
	sigs, err := h.svc.Store().ListSignals(ctx, store.SignalFilter{MasterID: id})
	if err != nil {
		return
	}
	type pair struct{ open, close *model.Signal }
	m := map[int64]*pair{}
	for i := range sigs {
		sig := &sigs[i]
		p, ok := m[sig.Ticket]
		if !ok {
			p = &pair{}
			m[sig.Ticket] = p
		}
		if (sig.Event == model.EventOpen || sig.Event == model.EventPendingOpen) && p.open == nil {
			p.open = sig
		} else if sig.Event == model.EventClose && p.close == nil {
			p.close = sig
		}
	}
	for _, p := range m {
		if p.open == nil || p.close == nil {
			continue
		}
		point := p.open.Point
		if point <= 0 {
			point = p.close.Point
		}
		pts := tradePoints(p.open.Price, p.close.Price, point, dirOf(p.open.Type))
		s.Trades++
		acc(s, pts)
	}
}

// slaveStats 统计 Slave 账号：通过 ticket_mappings 关联 master_ticket，
// 再按 slave_ticket 配对 OPEN/CLOSE 的成交回报（含成交价与最小价位）
func (h *Handlers) slaveStats(ctx context.Context, id string, s *AccountStats) {
	maps, err := h.svc.Store().ListTicketMappings(ctx, id, "")
	if err != nil || len(maps) == 0 {
		return
	}
	execs, err := h.svc.Store().ListExecutions(ctx, "", id, 1_000_000)
	if err != nil {
		return
	}
	execByTicket := map[int64][]*model.Execution{}
	for i := range execs {
		e := &execs[i]
		execByTicket[e.SlaveTicket] = append(execByTicket[e.SlaveTicket], e)
	}
	// 按 master 批量拉取信号，用于拿到方向与事件类型
	sigMap := map[string]*model.Signal{}
	masterSet := map[string]bool{}
	for _, mp := range maps {
		masterSet[mp.MasterID] = true
	}
	for mid := range masterSet {
		ss, err := h.svc.Store().ListSignals(ctx, store.SignalFilter{MasterID: mid})
		if err == nil {
			for i := range ss {
				sig := &ss[i]
				sigMap[sig.SignalID] = sig
			}
		}
	}
	for _, mp := range maps {
		es := execByTicket[mp.SlaveTicket]
		var openE, closeE *model.Execution
		for _, e := range es {
			sig := sigMap[e.SignalID]
			if sig == nil {
				if g, err := h.svc.Store().GetSignal(ctx, e.SignalID); err == nil {
					sig = g
					sigMap[e.SignalID] = g
				}
			}
			if sig == nil {
				continue
			}
			if (sig.Event == model.EventOpen || sig.Event == model.EventPendingOpen) && openE == nil {
				openE = e
			} else if sig.Event == model.EventClose && closeE == nil {
				closeE = e
			}
		}
		if openE == nil || closeE == nil {
			continue
		}
		openSig := sigMap[openE.SignalID]
		if openSig == nil {
			continue
		}
		point := openE.Point
		if point <= 0 {
			point = closeE.Point
		}
		pts := tradePoints(openE.Price, closeE.Price, point, dirOf(openSig.Type))
		s.Trades++
		acc(s, pts)
	}
}
