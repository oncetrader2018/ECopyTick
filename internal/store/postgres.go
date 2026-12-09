package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"

	"ecopytick/internal/model"
)

// PostgresStore 基于 PostgreSQL 的持久化实现（PRD V1：持久化与审计）
type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(dsn string) (*PostgresStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(context.Background()); err != nil {
		// 库不存在时自动创建，降低上手成本
		if isDatabaseNotExist(err) {
			if cerr := ensureDatabase(dsn); cerr != nil {
				db.Close()
				return nil, fmt.Errorf("create database: %w", cerr)
			}
			db.Close()
			db, err = sql.Open("pgx", dsn)
			if err != nil {
				return nil, err
			}
			if err := db.PingContext(context.Background()); err != nil {
				db.Close()
				return nil, err
			}
		} else {
			db.Close()
			return nil, err
		}
	}
	s := &PostgresStore{db: db}
	if err := s.migrate(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

// isDatabaseNotExist 判断错误是否为"数据库不存在"（SQLSTATE 3D000）
func isDatabaseNotExist(err error) bool {
	return err != nil && strings.Contains(err.Error(), "does not exist")
}

// ensureDatabase 连接到维护库（postgres）并创建目标数据库
func ensureDatabase(dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if dbName == "" {
		return fmt.Errorf("dsn 缺少数据库名")
	}
	if !isValidIdentifier(dbName) {
		return fmt.Errorf("非法的数据库名: %s", dbName)
	}
	m := *u
	m.Path = "/postgres"
	mdb, err := sql.Open("pgx", m.String())
	if err != nil {
		return err
	}
	defer mdb.Close()
	if err := mdb.PingContext(context.Background()); err != nil {
		return err
	}
	// 并发创建可能重复，忽略"已存在"错误
	_, err = mdb.ExecContext(context.Background(), fmt.Sprintf(`CREATE DATABASE "%s"`, dbName))
	if err != nil && !strings.Contains(err.Error(), "already exists") {
		return err
	}
	return nil
}

func isValidIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') &&
			!(r >= '0' && r <= '9') && r != '_' {
			return false
		}
	}
	return true
}

func (s *PostgresStore) Name() string { return "postgres" }
func (s *PostgresStore) Close() error { return s.db.Close() }

func (s *PostgresStore) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS signals (
			signal_id TEXT PRIMARY KEY,
			master_id TEXT NOT NULL,
			event TEXT NOT NULL,
			ticket BIGINT NOT NULL,
			symbol TEXT NOT NULL,
			type TEXT NOT NULL,
			volume DOUBLE PRECISION,
			price DOUBLE PRECISION,
			sl DOUBLE PRECISION,
			tp DOUBLE PRECISION,
			point DOUBLE PRECISION,
			ts BIGINT,
			magic BIGINT,
			comment TEXT,
			status TEXT,
			seq BIGSERIAL,
			created_at TIMESTAMPTZ DEFAULT now()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_signals_master ON signals(master_id)`,
		`CREATE TABLE IF NOT EXISTS executions (
			id TEXT PRIMARY KEY,
			signal_id TEXT NOT NULL,
			slave_id TEXT NOT NULL,
			status TEXT,
			slave_ticket BIGINT,
			price DOUBLE PRECISION,
			point DOUBLE PRECISION,
			error TEXT,
			created_at TIMESTAMPTZ DEFAULT now()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_exec_sig ON executions(signal_id)`,
		`CREATE INDEX IF NOT EXISTS idx_exec_slave ON executions(slave_id)`,
		`CREATE TABLE IF NOT EXISTS masters (
			id TEXT PRIMARY KEY, name TEXT, api_key TEXT, api_secret TEXT, created_at TIMESTAMPTZ DEFAULT now()
		)`,
		`CREATE TABLE IF NOT EXISTS slaves (
			id TEXT PRIMARY KEY, name TEXT, api_key TEXT, api_secret TEXT, created_at TIMESTAMPTZ DEFAULT now()
		)`,
		`CREATE TABLE IF NOT EXISTS copy_relations (
			id TEXT PRIMARY KEY, master_id TEXT, slave_id TEXT, enabled BOOLEAN,
			copy_mode TEXT, ratio DOUBLE PRECISION, fixed_lot DOUBLE PRECISION,
			max_lot DOUBLE PRECISION, symbol_mapping JSONB, max_daily_loss DOUBLE PRECISION,
			max_drawdown DOUBLE PRECISION, slippage INT, created_at TIMESTAMPTZ DEFAULT now()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rel_master ON copy_relations(master_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rel_slave ON copy_relations(slave_id)`,
		`CREATE TABLE IF NOT EXISTS ticket_mappings (
			master_id TEXT, slave_id TEXT, master_ticket BIGINT, slave_ticket BIGINT,
			symbol TEXT, created_at TIMESTAMPTZ DEFAULT now(),
			PRIMARY KEY (master_id, master_ticket, slave_id)
		)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id TEXT PRIMARY KEY, actor TEXT, action TEXT, detail TEXT,
			created_at TIMESTAMPTZ DEFAULT now()
		)`,
		// 兼容已有库：为已存在的表追加新列（幂等）
		`ALTER TABLE signals ADD COLUMN IF NOT EXISTS point DOUBLE PRECISION`,
		`ALTER TABLE executions ADD COLUMN IF NOT EXISTS point DOUBLE PRECISION`,
		// 旧行 point 为 NULL，回填为 0 并设默认值，避免扫描 NULL 报错
		`UPDATE signals SET point = 0 WHERE point IS NULL`,
		`UPDATE executions SET point = 0 WHERE point IS NULL`,
		`ALTER TABLE signals ALTER COLUMN point SET DEFAULT 0`,
		`ALTER TABLE executions ALTER COLUMN point SET DEFAULT 0`,
	}
	for _, st := range stmts {
		if _, err := s.db.ExecContext(ctx, st); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) SaveSignal(ctx context.Context, sig *model.Signal) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO signals (signal_id, master_id, event, ticket, symbol, type, volume, price, point, sl, tp, ts, magic, comment, status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		 ON CONFLICT (signal_id) DO UPDATE SET status=EXCLUDED.status`,
		sig.SignalID, sig.MasterID, string(sig.Event), sig.Ticket, sig.Symbol, string(sig.Type),
		sig.Volume, sig.Price, sig.Point, sig.SL, sig.TP, sig.Timestamp, sig.Magic, sig.Comment, string(sig.Status))
	return err
}

func (s *PostgresStore) GetSignal(ctx context.Context, id string) (*model.Signal, error) {
	row := s.db.QueryRowContext(ctx, `SELECT signal_id, master_id, event, ticket, symbol, type, volume, price, COALESCE(point,0) AS point, sl, tp, ts, magic, comment, status, created_at FROM signals WHERE signal_id=$1`, id)
	return scanSignal(row)
}

func (s *PostgresStore) HasSignal(ctx context.Context, id string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(1) FROM signals WHERE signal_id=$1`, id).Scan(&n)
	return n > 0, err
}

func (s *PostgresStore) ListSignals(ctx context.Context, f SignalFilter) ([]model.Signal, error) {
	cols := `signal_id, master_id, event, ticket, symbol, type, volume, price, COALESCE(point,0) AS point, sl, tp, ts, magic, comment, status, created_at`
	q := `SELECT ` + cols + ` FROM signals`
	var conds []string
	var args []interface{}
	idx := 1
	if f.MasterID != "" {
		conds = append(conds, fmt.Sprintf("master_id=$%d", idx))
		args = append(args, f.MasterID)
		idx++
	}
	if f.Ticket != 0 {
		conds = append(conds, fmt.Sprintf("ticket=$%d", idx))
		args = append(args, f.Ticket)
		idx++
	}
	if f.Type != "" {
		conds = append(conds, fmt.Sprintf("type=$%d", idx))
		args = append(args, string(f.Type))
		idx++
	}
	if f.Status != "" {
		conds = append(conds, fmt.Sprintf("status=$%d", idx))
		args = append(args, string(f.Status))
		idx++
	}
	if !f.StartTime.IsZero() {
		conds = append(conds, fmt.Sprintf("created_at>=$%d", idx))
		args = append(args, f.StartTime)
		idx++
	}
	if !f.EndTime.IsZero() {
		conds = append(conds, fmt.Sprintf("created_at<=$%d", idx))
		args = append(args, f.EndTime)
		idx++
	}
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	q += " ORDER BY seq DESC"
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT $%d", idx)
		args = append(args, f.Limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Signal, 0)
	for rows.Next() {
		sig, err := scanSignal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sig)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpdateSignalStatus(ctx context.Context, id string, status model.SignalStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE signals SET status=$2 WHERE signal_id=$1`, id, string(status))
	return err
}

func scanSignal(r interface {
	Scan(...interface{}) error
}) (*model.Signal, error) {
	var sig model.Signal
	var typ, event, status string
	var createdAt sql.NullTime
	err := r.Scan(&sig.SignalID, &sig.MasterID, &event, &sig.Ticket, &sig.Symbol, &typ,
		&sig.Volume, &sig.Price, &sig.Point, &sig.SL, &sig.TP, &sig.Timestamp, &sig.Magic, &sig.Comment, &status, &createdAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sig.Event = model.EventType(event)
	sig.Type = model.OrderType(typ)
	sig.Status = model.SignalStatus(status)
	if createdAt.Valid {
		sig.CreatedAt = createdAt.Time
	}
	return &sig, nil
}

func (s *PostgresStore) SaveExecution(ctx context.Context, e *model.Execution) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO executions (id, signal_id, slave_id, status, slave_ticket, price, point, error)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (id) DO UPDATE SET status=EXCLUDED.status`,
		e.ID, e.SignalID, e.SlaveID, string(e.Status), e.SlaveTicket, e.Price, e.Point, e.Error)
	return err
}

func (s *PostgresStore) ListExecutions(ctx context.Context, signalID, slaveID string, limit int) ([]model.Execution, error) {
	var rows *sql.Rows
	var err error
	switch {
	case signalID != "":
		rows, err = s.db.QueryContext(ctx, `SELECT id, signal_id, slave_id, status, slave_ticket, price, COALESCE(point,0) AS point, error, created_at FROM executions WHERE signal_id=$1 ORDER BY created_at DESC LIMIT $2`, signalID, limit)
	case slaveID != "":
		rows, err = s.db.QueryContext(ctx, `SELECT id, signal_id, slave_id, status, slave_ticket, price, COALESCE(point,0) AS point, error, created_at FROM executions WHERE slave_id=$1 ORDER BY created_at DESC LIMIT $2`, slaveID, limit)
	default:
		rows, err = s.db.QueryContext(ctx, `SELECT id, signal_id, slave_id, status, slave_ticket, price, COALESCE(point,0) AS point, error, created_at FROM executions ORDER BY created_at DESC LIMIT $1`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Execution, 0)
	for rows.Next() {
		var e model.Execution
		var status string
		var createdAt sql.NullTime
		if err := rows.Scan(&e.ID, &e.SignalID, &e.SlaveID, &status, &e.SlaveTicket, &e.Price, &e.Point, &e.Error, &createdAt); err != nil {
			return nil, err
		}
		e.Status = model.ExecutionStatus(status)
		if createdAt.Valid {
			e.CreatedAt = createdAt.Time
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *PostgresStore) SaveMaster(ctx context.Context, m *model.Master) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO masters (id, name, api_key, api_secret) VALUES ($1,$2,$3,$4) ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, api_key=EXCLUDED.api_key, api_secret=EXCLUDED.api_secret`,
		m.ID, m.Name, m.APIKey, m.APISecret)
	return err
}
func (s *PostgresStore) GetMaster(ctx context.Context, id string) (*model.Master, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, name, api_key, api_secret, created_at FROM masters WHERE id=$1`, id)
	var m model.Master
	var createdAt sql.NullTime
	if err := row.Scan(&m.ID, &m.Name, &m.APIKey, &m.APISecret, &createdAt); err == sql.ErrNoRows {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if createdAt.Valid {
		m.CreatedAt = createdAt.Time
	}
	return &m, nil
}
func (s *PostgresStore) ListMasters(ctx context.Context) ([]model.Master, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, api_key, api_secret, created_at FROM masters`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Master
	for rows.Next() {
		var m model.Master
		var createdAt sql.NullTime
		if err := rows.Scan(&m.ID, &m.Name, &m.APIKey, &m.APISecret, &createdAt); err != nil {
			return nil, err
		}
		if createdAt.Valid {
			m.CreatedAt = createdAt.Time
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (s *PostgresStore) DeleteMaster(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM masters WHERE id=$1`, id)
	return err
}

func (s *PostgresStore) SaveSlave(ctx context.Context, m *model.Slave) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO slaves (id, name, api_key, api_secret) VALUES ($1,$2,$3,$4) ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, api_key=EXCLUDED.api_key, api_secret=EXCLUDED.api_secret`,
		m.ID, m.Name, m.APIKey, m.APISecret)
	return err
}
func (s *PostgresStore) GetSlave(ctx context.Context, id string) (*model.Slave, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, name, api_key, api_secret, created_at FROM slaves WHERE id=$1`, id)
	var m model.Slave
	var createdAt sql.NullTime
	if err := row.Scan(&m.ID, &m.Name, &m.APIKey, &m.APISecret, &createdAt); err == sql.ErrNoRows {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if createdAt.Valid {
		m.CreatedAt = createdAt.Time
	}
	return &m, nil
}
func (s *PostgresStore) ListSlaves(ctx context.Context) ([]model.Slave, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, api_key, api_secret, created_at FROM slaves`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Slave
	for rows.Next() {
		var m model.Slave
		var createdAt sql.NullTime
		if err := rows.Scan(&m.ID, &m.Name, &m.APIKey, &m.APISecret, &createdAt); err != nil {
			return nil, err
		}
		if createdAt.Valid {
			m.CreatedAt = createdAt.Time
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (s *PostgresStore) DeleteSlave(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM slaves WHERE id=$1`, id)
	return err
}

func (s *PostgresStore) SaveRelation(ctx context.Context, r *model.CopyRelation) error {
	mapping, _ := json.Marshal(r.SymbolMapping)
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO copy_relations (id, master_id, slave_id, enabled, copy_mode, ratio, fixed_lot, max_lot, symbol_mapping, max_daily_loss, max_drawdown, slippage)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		 ON CONFLICT (id) DO UPDATE SET enabled=EXCLUDED.enabled, copy_mode=EXCLUDED.copy_mode, ratio=EXCLUDED.ratio,
		 fixed_lot=EXCLUDED.fixed_lot, max_lot=EXCLUDED.max_lot, symbol_mapping=EXCLUDED.symbol_mapping,
		 max_daily_loss=EXCLUDED.max_daily_loss, max_drawdown=EXCLUDED.max_drawdown, slippage=EXCLUDED.slippage`,
		r.ID, r.MasterID, r.SlaveID, r.Enabled, string(r.CopyMode), r.Ratio, r.FixedLot, r.MaxLot, string(mapping), r.MaxDailyLoss, r.MaxDrawdown, r.Slippage)
	return err
}
func (s *PostgresStore) GetRelation(ctx context.Context, id string) (*model.CopyRelation, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, master_id, slave_id, enabled, copy_mode, ratio, fixed_lot, max_lot, symbol_mapping, max_daily_loss, max_drawdown, slippage, created_at FROM copy_relations WHERE id=$1`, id)
	return scanRelation(row)
}
func (s *PostgresStore) ListRelations(ctx context.Context, masterID, slaveID string) ([]model.CopyRelation, error) {
	var rows *sql.Rows
	var err error
	switch {
	case masterID != "" && slaveID != "":
		rows, err = s.db.QueryContext(ctx, `SELECT id, master_id, slave_id, enabled, copy_mode, ratio, fixed_lot, max_lot, symbol_mapping, max_daily_loss, max_drawdown, slippage, created_at FROM copy_relations WHERE master_id=$1 AND slave_id=$2`, masterID, slaveID)
	case masterID != "":
		rows, err = s.db.QueryContext(ctx, `SELECT id, master_id, slave_id, enabled, copy_mode, ratio, fixed_lot, max_lot, symbol_mapping, max_daily_loss, max_drawdown, slippage, created_at FROM copy_relations WHERE master_id=$1`, masterID)
	case slaveID != "":
		rows, err = s.db.QueryContext(ctx, `SELECT id, master_id, slave_id, enabled, copy_mode, ratio, fixed_lot, max_lot, symbol_mapping, max_daily_loss, max_drawdown, slippage, created_at FROM copy_relations WHERE slave_id=$1`, slaveID)
	default:
		rows, err = s.db.QueryContext(ctx, `SELECT id, master_id, slave_id, enabled, copy_mode, ratio, fixed_lot, max_lot, symbol_mapping, max_daily_loss, max_drawdown, slippage, created_at FROM copy_relations`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.CopyRelation, 0)
	for rows.Next() {
		r, err := scanRelation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}
func (s *PostgresStore) DeleteRelation(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM copy_relations WHERE id=$1`, id)
	return err
}

func scanRelation(r interface {
	Scan(...interface{}) error
}) (*model.CopyRelation, error) {
	var rel model.CopyRelation
	var mode, mapping string
	var createdAt sql.NullTime
	err := r.Scan(&rel.ID, &rel.MasterID, &rel.SlaveID, &rel.Enabled, &mode, &rel.Ratio, &rel.FixedLot,
		&rel.MaxLot, &mapping, &rel.MaxDailyLoss, &rel.MaxDrawdown, &rel.Slippage, &createdAt)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rel.CopyMode = model.CopyMode(mode)
	if mapping != "" {
		_ = json.Unmarshal([]byte(mapping), &rel.SymbolMapping)
	}
	if rel.SymbolMapping == nil {
		rel.SymbolMapping = map[string]string{}
	}
	if createdAt.Valid {
		rel.CreatedAt = createdAt.Time
	}
	return &rel, nil
}

func (s *PostgresStore) SaveTicketMapping(ctx context.Context, m *model.TicketMapping) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO ticket_mappings (master_id, slave_id, master_ticket, slave_ticket, symbol) VALUES ($1,$2,$3,$4,$5)
		 ON CONFLICT (master_id, master_ticket, slave_id) DO UPDATE SET slave_ticket=EXCLUDED.slave_ticket, symbol=EXCLUDED.symbol`,
		m.MasterID, m.SlaveID, m.MasterTicket, m.SlaveTicket, m.Symbol)
	return err
}
func (s *PostgresStore) GetTicketMapping(ctx context.Context, masterID string, masterTicket int64, slaveID string) (*model.TicketMapping, error) {
	row := s.db.QueryRowContext(ctx, `SELECT master_id, slave_id, master_ticket, slave_ticket, symbol, created_at FROM ticket_mappings WHERE master_id=$1 AND master_ticket=$2 AND slave_id=$3`, masterID, masterTicket, slaveID)
	var m model.TicketMapping
	var createdAt sql.NullTime
	if err := row.Scan(&m.MasterID, &m.SlaveID, &m.MasterTicket, &m.SlaveTicket, &m.Symbol, &createdAt); err == sql.ErrNoRows {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if createdAt.Valid {
		m.CreatedAt = createdAt.Time
	}
	return &m, nil
}

// ListTicketMappings 按 slave_id（及可选 master_id）列出持仓映射
func (s *PostgresStore) ListTicketMappings(ctx context.Context, slaveID, masterID string) ([]model.TicketMapping, error) {
	q := `SELECT master_id, slave_id, master_ticket, slave_ticket, symbol, created_at FROM ticket_mappings WHERE slave_id=$1`
	args := []interface{}{slaveID}
	if masterID != "" {
		q += ` AND master_id=$2`
		args = append(args, masterID)
	}
	q += ` ORDER BY created_at DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.TicketMapping, 0)
	for rows.Next() {
		var m model.TicketMapping
		var createdAt sql.NullTime
		if err := rows.Scan(&m.MasterID, &m.SlaveID, &m.MasterTicket, &m.SlaveTicket, &m.Symbol, &createdAt); err != nil {
			return nil, err
		}
		if createdAt.Valid {
			m.CreatedAt = createdAt.Time
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PostgresStore) SaveAudit(ctx context.Context, a *model.AuditLog) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO audit_logs (id, actor, action, detail) VALUES ($1,$2,$3,$4)`,
		a.ID, a.Actor, a.Action, a.Detail)
	return err
}
func (s *PostgresStore) ListAudits(ctx context.Context, limit int) ([]model.AuditLog, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, actor, action, detail, created_at FROM audit_logs ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AuditLog, 0)
	for rows.Next() {
		var a model.AuditLog
		var createdAt sql.NullTime
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.Detail, &createdAt); err != nil {
			return nil, err
		}
		if createdAt.Valid {
			a.CreatedAt = createdAt.Time
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
