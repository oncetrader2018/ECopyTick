package store

import (
	"context"
	"fmt"

	"ecopytick/internal/config"
)

// New 根据配置创建对应后端的 Store
func New(ctx context.Context, cfg config.StoreConfig) (Store, error) {
	switch cfg.Backend {
	case "memory", "":
		return NewMemoryStore(cfg.SnapshotFile)
	case "redis":
		return NewRedisStore(cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB)
	case "postgres":
		return NewPostgresStore(cfg.PGDSN)
	default:
		return nil, fmt.Errorf("unsupported store backend: %s", cfg.Backend)
	}
}
