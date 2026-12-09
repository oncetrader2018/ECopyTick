package store

import (
	"context"
	"encoding/json"
	"os"
	"sync"

	"ecopytick/internal/model"
)

// MemoryStore 纯内存存储 + 可选 JSON 文件快照（PRD MVP：内存 + 文件持久化）
type MemoryStore struct {
	mu        sync.RWMutex
	file      string
	signals   map[string]*model.Signal
	execs     map[string]*model.Execution
	masters   map[string]*model.Master
	slaves    map[string]*model.Slave
	relations map[string]*model.CopyRelation
	tickets   map[string]*model.TicketMapping
	audits    []model.AuditLog
}

func NewMemoryStore(snapshotFile string) (*MemoryStore, error) {
	s := &MemoryStore{
		file:      snapshotFile,
		signals:   map[string]*model.Signal{},
		execs:     map[string]*model.Execution{},
		masters:   map[string]*model.Master{},
		slaves:    map[string]*model.Slave{},
		relations: map[string]*model.CopyRelation{},
		tickets:   map[string]*model.TicketMapping{},
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *MemoryStore) Name() string { return "memory" }

func (s *MemoryStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

// ---- 信号 ----

func (s *MemoryStore) SaveSignal(_ context.Context, sig *model.Signal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signals[sig.SignalID] = sig
	return s.snapshot()
}

func (s *MemoryStore) GetSignal(_ context.Context, id string) (*model.Signal, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.signals[id]
	if !ok {
		return nil, ErrNotFound
	}
	return v, nil
}

func (s *MemoryStore) HasSignal(_ context.Context, id string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.signals[id]
	return ok, nil
}

func (s *MemoryStore) ListSignals(_ context.Context, f SignalFilter) ([]model.Signal, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Signal, 0)
	for _, v := range s.signals {
		if !matchSignalFilter(*v, f) {
			continue
		}
		out = append(out, *v)
	}
	// 按 Seq 升序
	sortSignals(out)
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (s *MemoryStore) UpdateSignalStatus(_ context.Context, id string, status model.SignalStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.signals[id]
	if !ok {
		return ErrNotFound
	}
	v.Status = status
	return nil
}

// ---- 执行 ----

func (s *MemoryStore) SaveExecution(_ context.Context, e *model.Execution) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.execs[e.ID] = e
	return s.snapshot()
}

func (s *MemoryStore) ListExecutions(_ context.Context, signalID, slaveID string, limit int) ([]model.Execution, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Execution, 0)
	for _, v := range s.execs {
		if signalID != "" && v.SignalID != signalID {
			continue
		}
		if slaveID != "" && v.SlaveID != slaveID {
			continue
		}
		out = append(out, *v)
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ---- 账号 ----

func (s *MemoryStore) SaveMaster(_ context.Context, m *model.Master) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.masters[m.ID] = m
	return s.snapshot()
}
func (s *MemoryStore) GetMaster(_ context.Context, id string) (*model.Master, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.masters[id]
	if !ok {
		return nil, ErrNotFound
	}
	return v, nil
}
func (s *MemoryStore) ListMasters(_ context.Context) ([]model.Master, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Master, 0, len(s.masters))
	for _, v := range s.masters {
		out = append(out, *v)
	}
	return out, nil
}
func (s *MemoryStore) DeleteMaster(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.masters, id)
	return s.snapshot()
}

func (s *MemoryStore) SaveSlave(_ context.Context, m *model.Slave) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.slaves[m.ID] = m
	return s.snapshot()
}
func (s *MemoryStore) GetSlave(_ context.Context, id string) (*model.Slave, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.slaves[id]
	if !ok {
		return nil, ErrNotFound
	}
	return v, nil
}
func (s *MemoryStore) ListSlaves(_ context.Context) ([]model.Slave, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Slave, 0, len(s.slaves))
	for _, v := range s.slaves {
		out = append(out, *v)
	}
	return out, nil
}
func (s *MemoryStore) DeleteSlave(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.slaves, id)
	return s.snapshot()
}

// ---- 复制关系 ----

func (s *MemoryStore) SaveRelation(_ context.Context, r *model.CopyRelation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relations[r.ID] = r
	return s.snapshot()
}
func (s *MemoryStore) GetRelation(_ context.Context, id string) (*model.CopyRelation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.relations[id]
	if !ok {
		return nil, ErrNotFound
	}
	return v, nil
}
func (s *MemoryStore) ListRelations(_ context.Context, masterID, slaveID string) ([]model.CopyRelation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.CopyRelation, 0)
	for _, v := range s.relations {
		if masterID != "" && v.MasterID != masterID {
			continue
		}
		if slaveID != "" && v.SlaveID != slaveID {
			continue
		}
		out = append(out, *v)
	}
	return out, nil
}
func (s *MemoryStore) DeleteRelation(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.relations, id)
	return s.snapshot()
}

// ---- Ticket 映射 ----

func (s *MemoryStore) SaveTicketMapping(_ context.Context, m *model.TicketMapping) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := ticketKey(m.MasterID, m.MasterTicket, m.SlaveID)
	s.tickets[key] = m
	return s.snapshot()
}
func (s *MemoryStore) GetTicketMapping(_ context.Context, masterID string, masterTicket int64, slaveID string) (*model.TicketMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.tickets[ticketKey(masterID, masterTicket, slaveID)]
	if !ok {
		return nil, ErrNotFound
	}
	return v, nil
}

// ListTicketMappings 按 slave_id（及可选 master_id）列出持仓映射
func (s *MemoryStore) ListTicketMappings(_ context.Context, slaveID, masterID string) ([]model.TicketMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.TicketMapping, 0)
	for _, m := range s.tickets {
		if m.SlaveID != slaveID {
			continue
		}
		if masterID != "" && m.MasterID != masterID {
			continue
		}
		out = append(out, *m)
	}
	return out, nil
}

// ---- 审计 ----

func (s *MemoryStore) SaveAudit(_ context.Context, a *model.AuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audits = append(s.audits, *a)
	if len(s.audits) > 10000 {
		s.audits = s.audits[len(s.audits)-10000:]
	}
	return nil
}
func (s *MemoryStore) ListAudits(_ context.Context, limit int) ([]model.AuditLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.audits
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

// ---- 工具 ----

func ticketKey(masterID string, masterTicket int64, slaveID string) string {
	return masterID + "|" + itoa(masterTicket) + "|" + slaveID
}

func (s *MemoryStore) load() error {
	if s.file == "" {
		return nil
	}
	data, err := os.ReadFile(s.file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(data) == 0 {
		return nil
	}
	var snap struct {
		Signals   map[string]*model.Signal        `json:"signals"`
		Execs     map[string]*model.Execution     `json:"execs"`
		Masters   map[string]*model.Master        `json:"masters"`
		Slaves    map[string]*model.Slave         `json:"slaves"`
		Relations map[string]*model.CopyRelation  `json:"relations"`
		Tickets   map[string]*model.TicketMapping `json:"tickets"`
		Audits    []model.AuditLog                `json:"audits"`
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	if snap.Signals != nil {
		s.signals = snap.Signals
	}
	if snap.Execs != nil {
		s.execs = snap.Execs
	}
	if snap.Masters != nil {
		s.masters = snap.Masters
	}
	if snap.Slaves != nil {
		s.slaves = snap.Slaves
	}
	if snap.Relations != nil {
		s.relations = snap.Relations
	}
	if snap.Tickets != nil {
		s.tickets = snap.Tickets
	}
	if snap.Audits != nil {
		s.audits = snap.Audits
	}
	return nil
}

// snapshot 将内存状态序列化到文件。调用方必须已持有 s.mu 写锁。
func (s *MemoryStore) snapshot() error {
	if s.file == "" {
		return nil
	}
	snap := struct {
		Signals   map[string]*model.Signal        `json:"signals"`
		Execs     map[string]*model.Execution     `json:"execs"`
		Masters   map[string]*model.Master        `json:"masters"`
		Slaves    map[string]*model.Slave         `json:"slaves"`
		Relations map[string]*model.CopyRelation  `json:"relations"`
		Tickets   map[string]*model.TicketMapping `json:"tickets"`
		Audits    []model.AuditLog                `json:"audits"`
	}{
		Signals:   s.signals,
		Execs:     s.execs,
		Masters:   s.masters,
		Slaves:    s.slaves,
		Relations: s.relations,
		Tickets:   s.tickets,
		Audits:    s.audits,
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.file, data, 0o644)
}
