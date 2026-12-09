package service

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"ecopytick/internal/auth"
	"ecopytick/internal/config"
	"ecopytick/internal/model"
	"ecopytick/internal/store"
)

const recentBufferSize = 2000

type subscriber struct {
	id string
	ch chan model.Signal
}

// Service 业务逻辑层：实时分发（fan-out）+ 幂等 + 持久化编排
type Service struct {
	store store.Store
	auth  *auth.Auth
	cfg   *config.Config

	seqMu sync.Mutex
	seq   uint64

	mu     sync.RWMutex
	subs   map[string]map[string]*subscriber // topic(masterID) -> subID -> sub
	recent map[string][]model.Signal         // topic -> 最近信号（长轮询用）
}

func New(s store.Store, a *auth.Auth, cfg *config.Config) *Service {
	return &Service{
		store:  s,
		auth:   a,
		cfg:    cfg,
		subs:   map[string]map[string]*subscriber{},
		recent: map[string][]model.Signal{},
	}
}

// Store 暴露底层存储（供 handler 查询使用）
func (svc *Service) Store() store.Store { return svc.store }

// IssueAccountToken 管理员为指定账号直接签发 JWT，无需 api_secret。
// 背景：api_secret 仅创建时存在服务端（json:"-" 不下发），Web 控制台
// 无法用 key/secret 换 Token，故提供此接口供"生成 Token"按钮使用。
func (svc *Service) IssueAccountToken(ctx context.Context, id string, role model.Role) (string, error) {
	switch role {
	case model.RoleMaster:
		ms, err := svc.store.ListMasters(ctx)
		if err != nil {
			return "", err
		}
		found := false
		for _, it := range ms {
			if it.ID == id {
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("master %q not found", id)
		}
	case model.RoleSlave:
		sl, err := svc.store.ListSlaves(ctx)
		if err != nil {
			return "", err
		}
		found := false
		for _, it := range sl {
			if it.ID == id {
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("slave %q not found", id)
		}
	default:
		return "", fmt.Errorf("unsupported role: %v", role)
	}
	return svc.auth.IssueToken(id, role)
}

// Login 通过 API Key + Secret 换取 JWT（PRD 6.5）
func (svc *Service) Login(ctx context.Context, apiKey, apiSecret string) (string, model.Role, string, error) {
	// Master
	if m, err := svc.store.ListMasters(ctx); err == nil {
		for _, it := range m {
			if it.APIKey == apiKey && it.APISecret == apiSecret {
				tok, err := svc.auth.IssueToken(it.ID, model.RoleMaster)
				return tok, model.RoleMaster, it.ID, err
			}
		}
	}
	// Slave
	if sl, err := svc.store.ListSlaves(ctx); err == nil {
		for _, it := range sl {
			if it.APIKey == apiKey && it.APISecret == apiSecret {
				tok, err := svc.auth.IssueToken(it.ID, model.RoleSlave)
				return tok, model.RoleSlave, it.ID, err
			}
		}
	}
	// Admin
	if a := svc.cfg.Auth; a.AdminAPIKey != "" && a.AdminAPIKey == apiKey && a.AdminAPISecret == apiSecret {
		tok, err := svc.auth.IssueToken("admin", model.RoleAdmin)
		return tok, model.RoleAdmin, "admin", err
	}
	return "", "", "", store.ErrNotFound
}

// Publish 发布信号：幂等去重 + 持久化 + 实时分发
func (svc *Service) Publish(ctx context.Context, sig *model.Signal) error {
	if sig.SignalID == "" {
		sig.SignalID = uuid.NewString()
	}
	exists, err := svc.store.HasSignal(ctx, sig.SignalID)
	if err != nil {
		return err
	}
	if exists {
		return store.ErrExistsSignal
	}
	svc.seqMu.Lock()
	svc.seq++
	sig.Seq = svc.seq
	svc.seqMu.Unlock()

	now := time.Now()
	sig.CreatedAt = now
	sig.Status = model.SignalPending
	if sig.Timestamp == 0 {
		sig.Timestamp = now.UnixMilli()
	}

	if err := svc.store.SaveSignal(ctx, sig); err != nil {
		return err
	}
	_ = svc.store.UpdateSignalStatus(ctx, sig.SignalID, model.SignalSent)

	svc.fanout(sig)
	return nil
}

func (svc *Service) fanout(sig *model.Signal) {
	svc.mu.Lock()
	// 写入最近缓冲
	buf := svc.recent[sig.MasterID]
	buf = append(buf, *sig)
	if len(buf) > recentBufferSize {
		buf = buf[len(buf)-recentBufferSize:]
	}
	svc.recent[sig.MasterID] = buf

	subs := svc.subs[sig.MasterID]
	dead := make([]string, 0)
	for _, sub := range subs {
		select {
		case sub.ch <- *sig:
		default:
			dead = append(dead, sub.id)
		}
	}
	for _, id := range dead {
		delete(subs, id)
	}
	svc.mu.Unlock()
}

// Subscribe 订阅某 topic（masterID）的实时信号；返回只读通道与取消函数
func (svc *Service) Subscribe(topic, subID string) (<-chan model.Signal, func()) {
	svc.mu.Lock()
	if svc.subs[topic] == nil {
		svc.subs[topic] = map[string]*subscriber{}
	}
	sub := &subscriber{id: subID, ch: make(chan model.Signal, 64)}
	svc.subs[topic][subID] = sub
	svc.mu.Unlock()

	unsub := func() {
		svc.mu.Lock()
		if subs := svc.subs[topic]; subs != nil {
			delete(subs, subID)
		}
		svc.mu.Unlock()
	}
	return sub.ch, unsub
}

// TopicsForSlave 返回该 Slave 所订阅的 Master topic（依据复制关系，仅 enabled）
func (svc *Service) TopicsForSlave(ctx context.Context, slaveID string) ([]string, error) {
	rels, err := svc.store.ListRelations(ctx, "", slaveID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0)
	for _, r := range rels {
		if r.Enabled {
			out = append(out, r.MasterID)
		}
	}
	return out, nil
}

// Poll 长轮询：返回 topic 中 Seq 晚于 since 的最新信号；超时返回 nil（PRD 6.3，204）
func (svc *Service) Poll(ctx context.Context, topic, since string, timeout time.Duration) (*model.Signal, error) {
	ch, unsub := svc.Subscribe(topic, "poll-"+uuid.NewString())
	defer unsub()

	sinceSeq := svc.seqOf(topic, since)

	// 先检查缓冲中是否已有新信号
	if sig := svc.firstAfter(topic, sinceSeq); sig != nil {
		return sig, nil
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case sig := <-ch:
			if sig.Seq > sinceSeq {
				return &sig, nil
			}
		case <-timer.C:
			return nil, nil
		}
	}
}

func (svc *Service) seqOf(topic, since string) uint64 {
	if since == "" {
		return 0
	}
	svc.mu.RLock()
	buf := svc.recent[topic]
	var seq uint64
	for _, s := range buf {
		if s.SignalID == since {
			seq = s.Seq
			break
		}
	}
	svc.mu.RUnlock()
	return seq
}

func (svc *Service) firstAfter(topic string, sinceSeq uint64) *model.Signal {
	svc.mu.RLock()
	defer svc.mu.RUnlock()
	buf := svc.recent[topic]
	for i := len(buf) - 1; i >= 0; i-- {
		if buf[i].Seq > sinceSeq {
			s := buf[i]
			return &s
		}
	}
	return nil
}

// FirstAfter 返回 topic 中晚于 since(signal_id) 的最新信号（用于 SSE 断线重连补偿）
func (svc *Service) FirstAfter(topic, since string) *model.Signal {
	return svc.firstAfter(topic, svc.seqOf(topic, since))
}

// AckExecution 接收 Slave 执行回报（PRD 6.4），更新审计与信号状态
func (svc *Service) AckExecution(ctx context.Context, exec *model.Execution) error {
	if exec.ID == "" {
		exec.ID = uuid.NewString()
	}
	exec.CreatedAt = time.Now()
	if err := svc.store.SaveExecution(ctx, exec); err != nil {
		return err
	}
	status := model.SignalAcked
	if exec.Status == model.ExecRejected || exec.Status == model.ExecError {
		status = model.SignalFailed
	}
	_ = svc.store.UpdateSignalStatus(ctx, exec.SignalID, status)

	_ = svc.store.SaveAudit(ctx, &model.AuditLog{
		ID:        uuid.NewString(),
		Actor:     exec.SlaveID,
		Action:    "execution",
		Detail:    "signal=" + exec.SignalID + " status=" + string(exec.Status) + " ticket=" + strconv.FormatInt(exec.SlaveTicket, 10),
		CreatedAt: time.Now(),
	})
	return nil
}
