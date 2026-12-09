package store

import (
	"context"
	"encoding/json"

	"github.com/redis/go-redis/v9"

	"ecopytick/internal/model"
)

// RedisStore 基于 Redis 的持久化实现（PRD V1：Redis Streams + 查询索引）
// 信号同时写入 JSON 副本（按 signal_id 检索）与 Master 维度集合（列表/轮询）。
type RedisStore struct {
	rdb *redis.Client
}

func NewRedisStore(addr, pass string, db int) (*RedisStore, error) {
	rdb := redis.NewClient(&redis.Options{Addr: addr, Password: pass, DB: db})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}
	return &RedisStore{rdb: rdb}, nil
}

func (s *RedisStore) Name() string { return "redis" }
func (s *RedisStore) Close() error { return s.rdb.Close() }

func sigKey(id string) string      { return "sig:" + id }
func sigMasterSet(m string) string { return "sig:master:" + m }
func sigAllSet() string            { return "sig:all" }

func execKey(id string) string       { return "exec:" + id }
func execAllSet() string             { return "exec:all" }
func execSigSet(sid string) string   { return "exec:sig:" + sid }
func execSlaveSet(sid string) string { return "exec:slave:" + sid }

func masterKey(id string) string   { return "master:" + id }
func slaveKey(id string) string    { return "slave:" + id }
func relKey(id string) string      { return "rel:" + id }
func relMasterSet(m string) string { return "rel:master:" + m }
func relSlaveSet(s string) string  { return "rel:slave:" + s }
func ticketRedisKey(m string, t int64, s string) string {
	return "ticket:" + m + ":" + itoa(t) + ":" + s
}

func (s *RedisStore) SaveSignal(ctx context.Context, sig *model.Signal) error {
	b, err := json.Marshal(sig)
	if err != nil {
		return err
	}
	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, sigKey(sig.SignalID), b, 0)
	pipe.SAdd(ctx, sigAllSet(), sig.SignalID)
	pipe.SAdd(ctx, sigMasterSet(sig.MasterID), sig.SignalID)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisStore) GetSignal(ctx context.Context, id string) (*model.Signal, error) {
	b, err := s.rdb.Get(ctx, sigKey(id)).Bytes()
	if err == redis.Nil {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var sig model.Signal
	if err := json.Unmarshal(b, &sig); err != nil {
		return nil, err
	}
	return &sig, nil
}

func (s *RedisStore) HasSignal(ctx context.Context, id string) (bool, error) {
	n, err := s.rdb.Exists(ctx, sigKey(id)).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *RedisStore) ListSignals(ctx context.Context, f SignalFilter) ([]model.Signal, error) {
	var ids []string
	var err error
	if f.MasterID != "" {
		ids, err = s.rdb.SMembers(ctx, sigMasterSet(f.MasterID)).Result()
	} else {
		ids, err = s.rdb.SMembers(ctx, sigAllSet()).Result()
	}
	if err != nil {
		return nil, err
	}
	out := make([]model.Signal, 0, len(ids))
	for _, id := range ids {
		sig, err := s.GetSignal(ctx, id)
		if err == ErrNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !matchSignalFilter(*sig, f) {
			continue
		}
		out = append(out, *sig)
	}
	sortSignals(out)
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (s *RedisStore) UpdateSignalStatus(ctx context.Context, id string, status model.SignalStatus) error {
	sig, err := s.GetSignal(ctx, id)
	if err != nil {
		return err
	}
	sig.Status = status
	return s.SaveSignal(ctx, sig)
}

func (s *RedisStore) SaveExecution(ctx context.Context, e *model.Execution) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, execKey(e.ID), b, 0)
	pipe.SAdd(ctx, execAllSet(), e.ID)
	pipe.SAdd(ctx, execSigSet(e.SignalID), e.ID)
	pipe.SAdd(ctx, execSlaveSet(e.SlaveID), e.ID)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisStore) ListExecutions(ctx context.Context, signalID, slaveID string, limit int) ([]model.Execution, error) {
	var ids []string
	var err error
	switch {
	case signalID != "":
		ids, err = s.rdb.SMembers(ctx, execSigSet(signalID)).Result()
	case slaveID != "":
		ids, err = s.rdb.SMembers(ctx, execSlaveSet(slaveID)).Result()
	default:
		ids, err = s.rdb.SMembers(ctx, execAllSet()).Result()
	}
	if err != nil {
		return nil, err
	}
	out := make([]model.Execution, 0, len(ids))
	for _, id := range ids {
		b, err := s.rdb.Get(ctx, execKey(id)).Bytes()
		if err == redis.Nil {
			continue
		}
		if err != nil {
			return nil, err
		}
		var e model.Execution
		if err := json.Unmarshal(b, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *RedisStore) SaveMaster(ctx context.Context, m *model.Master) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, masterKey(m.ID), b, 0)
	pipe.SAdd(ctx, "masters", m.ID)
	_, err = pipe.Exec(ctx)
	return err
}
func (s *RedisStore) GetMaster(ctx context.Context, id string) (*model.Master, error) {
	return getJSON[model.Master](ctx, s.rdb, masterKey(id))
}
func (s *RedisStore) ListMasters(ctx context.Context) ([]model.Master, error) {
	return listJSON[model.Master](ctx, s.rdb, "masters", masterKey)
}
func (s *RedisStore) DeleteMaster(ctx context.Context, id string) error {
	return s.rdb.Del(ctx, masterKey(id), "masters").Err()
}

func (s *RedisStore) SaveSlave(ctx context.Context, m *model.Slave) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, slaveKey(m.ID), b, 0)
	pipe.SAdd(ctx, "slaves", m.ID)
	_, err = pipe.Exec(ctx)
	return err
}
func (s *RedisStore) GetSlave(ctx context.Context, id string) (*model.Slave, error) {
	return getJSON[model.Slave](ctx, s.rdb, slaveKey(id))
}
func (s *RedisStore) ListSlaves(ctx context.Context) ([]model.Slave, error) {
	return listJSON[model.Slave](ctx, s.rdb, "slaves", slaveKey)
}
func (s *RedisStore) DeleteSlave(ctx context.Context, id string) error {
	return s.rdb.Del(ctx, slaveKey(id), "slaves").Err()
}

func (s *RedisStore) SaveRelation(ctx context.Context, r *model.CopyRelation) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, relKey(r.ID), b, 0)
	pipe.SAdd(ctx, "rels", r.ID)
	pipe.SAdd(ctx, relMasterSet(r.MasterID), r.ID)
	pipe.SAdd(ctx, relSlaveSet(r.SlaveID), r.ID)
	_, err = pipe.Exec(ctx)
	return err
}
func (s *RedisStore) GetRelation(ctx context.Context, id string) (*model.CopyRelation, error) {
	return getJSON[model.CopyRelation](ctx, s.rdb, relKey(id))
}
func (s *RedisStore) ListRelations(ctx context.Context, masterID, slaveID string) ([]model.CopyRelation, error) {
	var ids []string
	var err error
	switch {
	case masterID != "":
		ids, err = s.rdb.SMembers(ctx, relMasterSet(masterID)).Result()
	case slaveID != "":
		ids, err = s.rdb.SMembers(ctx, relSlaveSet(slaveID)).Result()
	default:
		ids, err = s.rdb.SMembers(ctx, "rels").Result()
	}
	if err != nil {
		return nil, err
	}
	out := make([]model.CopyRelation, 0, len(ids))
	for _, id := range ids {
		r, err := s.GetRelation(ctx, id)
		if err == ErrNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, nil
}
func (s *RedisStore) DeleteRelation(ctx context.Context, id string) error {
	r, err := s.GetRelation(ctx, id)
	if err == nil {
		s.rdb.SRem(ctx, relMasterSet(r.MasterID), id)
		s.rdb.SRem(ctx, relSlaveSet(r.SlaveID), id)
	}
	return s.rdb.Del(ctx, relKey(id), "rels").Err()
}

func (s *RedisStore) SaveTicketMapping(ctx context.Context, m *model.TicketMapping) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, ticketRedisKey(m.MasterID, m.MasterTicket, m.SlaveID), b, 0).Err()
}
func (s *RedisStore) GetTicketMapping(ctx context.Context, masterID string, masterTicket int64, slaveID string) (*model.TicketMapping, error) {
	b, err := s.rdb.Get(ctx, ticketRedisKey(masterID, masterTicket, slaveID)).Bytes()
	if err == redis.Nil {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var m model.TicketMapping
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// ListTicketMappings 遍历键并过滤出本 slave 的映射（MVP：全量扫描，映射量较小可接受）
func (s *RedisStore) ListTicketMappings(ctx context.Context, slaveID, masterID string) ([]model.TicketMapping, error) {
	keys, err := s.rdb.Keys(ctx, "*").Result()
	if err != nil {
		return nil, err
	}
	out := make([]model.TicketMapping, 0)
	for _, k := range keys {
		b, err := s.rdb.Get(ctx, k).Bytes()
		if err != nil {
			continue
		}
		var m model.TicketMapping
		if err := json.Unmarshal(b, &m); err != nil {
			continue
		}
		if m.SlaveID != slaveID {
			continue
		}
		if masterID != "" && m.MasterID != masterID {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *RedisStore) SaveAudit(ctx context.Context, a *model.AuditLog) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	pipe := s.rdb.Pipeline()
	pipe.LPush(ctx, "audits", b)
	pipe.LTrim(ctx, "audits", 0, 9999)
	_, err = pipe.Exec(ctx)
	return err
}
func (s *RedisStore) ListAudits(ctx context.Context, limit int) ([]model.AuditLog, error) {
	raws, err := s.rdb.LRange(ctx, "audits", 0, int64(limit-1)).Result()
	if err != nil {
		return nil, err
	}
	out := make([]model.AuditLog, 0, len(raws))
	for _, r := range raws {
		var a model.AuditLog
		if err := json.Unmarshal([]byte(r), &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func getJSON[T any](ctx context.Context, rdb *redis.Client, key string) (*T, error) {
	b, err := rdb.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func listJSON[T any](ctx context.Context, rdb *redis.Client, set string, keyFn func(string) string) ([]T, error) {
	ids, err := rdb.SMembers(ctx, set).Result()
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(ids))
	for _, id := range ids {
		v, err := getJSON[T](ctx, rdb, keyFn(id))
		if err == ErrNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, nil
}
