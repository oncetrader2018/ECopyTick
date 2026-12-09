package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Config 服务配置
type Config struct {
	Server  ServerConfig  `yaml:"server"`
	Auth    AuthConfig    `yaml:"auth"`
	Store   StoreConfig   `yaml:"store"`
	Metrics MetricsConfig `yaml:"metrics"`
	UI      UIConfig      `yaml:"ui"`
	Seed    SeedConfig    `yaml:"seed"`
}

type UIConfig struct {
	// Enabled 是否启用内嵌的 Web 控制台（需先构建 web/dist）
	Enabled bool `yaml:"enabled"`
}

type ServerConfig struct {
	HTTPAddr  string `yaml:"http_addr"`
	HTTPSAddr string `yaml:"https_addr"`
	CertFile  string `yaml:"cert_file"`
	KeyFile   string `yaml:"key_file"`
}

type AuthConfig struct {
	JWTSecret string `yaml:"jwt_secret"`
	// TokenTTLMinutes JWT 有效期（分钟）
	TokenTTLMinutes int `yaml:"token_ttl_minutes"`
	// AdminAPIKey / AdminAPISecret 管理员登录凭证（PRD 第4章）
	AdminAPIKey    string `yaml:"admin_api_key"`
	AdminAPISecret string `yaml:"admin_api_secret"`
}

type StoreConfig struct {
	// Backend: memory | redis | postgres
	Backend      string `yaml:"backend"`
	SnapshotFile string `yaml:"snapshot_file"` // memory 后端持久化文件
	RedisAddr    string `yaml:"redis_addr"`
	RedisPass    string `yaml:"redis_password"`
	RedisDB      int    `yaml:"redis_db"`
	PGDSN        string `yaml:"postgres_dsn"`
}

type MetricsConfig struct {
	Enabled bool   `yaml:"enabled"`
	Path    string `yaml:"path"`
}

// SeedConfig 启动种子账号（用于演示/测试）
type SeedConfig struct {
	Masters []SeedAccount `yaml:"masters"`
	Slaves  []SeedAccount `yaml:"slaves"`
}

type SeedAccount struct {
	ID        string `yaml:"id"`
	Name      string `yaml:"name"`
	APIKey    string `yaml:"api_key"`
	APISecret string `yaml:"api_secret"`
}

// Load 读取 YAML 配置，未提供文件时使用环境变量/默认值
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config: %w", err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
	}
	applyEnv(cfg)
	return cfg, nil
}

func Default() *Config {
	return &Config{
		Server: ServerConfig{
			HTTPAddr:  getEnv("ECOPY_HTTP_ADDR", ":8080"),
			HTTPSAddr: getEnv("ECOPY_HTTPS_ADDR", ":8443"),
			CertFile:  getEnv("ECOPY_CERT", ""),
			KeyFile:   getEnv("ECOPY_KEY", ""),
		},
		Auth: AuthConfig{
			JWTSecret:       getEnv("ECOPY_JWT_SECRET", "change-me-in-production"),
			TokenTTLMinutes: atoiEnv("ECOPY_TOKEN_TTL", 20160),
			AdminAPIKey:     getEnv("ECOPY_ADMIN_KEY", "admin"),
			AdminAPISecret:  getEnv("ECOPY_ADMIN_SECRET", "admin-secret"),
		},
		Store: StoreConfig{
			Backend:      getEnv("ECOPY_STORE", "memory"),
			SnapshotFile: getEnv("ECOPY_SNAPSHOT", "ecopytick_state.json"),
			RedisAddr:    getEnv("ECOPY_REDIS_ADDR", "localhost:6379"),
			RedisPass:    getEnv("ECOPY_REDIS_PASS", ""),
			RedisDB:      atoiEnv("ECOPY_REDIS_DB", 0),
			PGDSN:        getEnv("ECOPY_PG_DSN", "postgres://40734db6e9:ef066d4625@114.67.222.57:5432/ecopytick?sslmode=disable"),
		},
		Metrics: MetricsConfig{
			Enabled: atobEnv("ECOPY_METRICS", true),
			Path:    getEnv("ECOPY_METRICS_PATH", "/metrics"),
		},
		UI: UIConfig{
			Enabled: atobEnv("ECOPY_UI_ENABLED", true),
		},
	}
}

// applyEnv 用环境变量覆盖配置文件中的值（配置文件缺失时由 Default 的 getEnv 处理）。
// 覆盖项对应 README 中列出的 ECOPY_* 环境变量。
func applyEnv(cfg *Config) {
	if v := os.Getenv("ECOPY_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("ECOPY_HTTPS_ADDR"); v != "" {
		cfg.Server.HTTPSAddr = v
	}
	if v := os.Getenv("ECOPY_CERT"); v != "" {
		cfg.Server.CertFile = v
	}
	if v := os.Getenv("ECOPY_KEY"); v != "" {
		cfg.Server.KeyFile = v
	}
	if v := os.Getenv("ECOPY_JWT_SECRET"); v != "" {
		cfg.Auth.JWTSecret = v
	}
	if v := os.Getenv("ECOPY_TOKEN_TTL"); v != "" {
		cfg.Auth.TokenTTLMinutes = atoiEnv("ECOPY_TOKEN_TTL", cfg.Auth.TokenTTLMinutes)
	}
	if v := os.Getenv("ECOPY_ADMIN_KEY"); v != "" {
		cfg.Auth.AdminAPIKey = v
	}
	if v := os.Getenv("ECOPY_ADMIN_SECRET"); v != "" {
		cfg.Auth.AdminAPISecret = v
	}
	if v := os.Getenv("ECOPY_STORE"); v != "" {
		cfg.Store.Backend = v
	}
	if v := os.Getenv("ECOPY_SNAPSHOT"); v != "" {
		cfg.Store.SnapshotFile = v
	}
	if v := os.Getenv("ECOPY_REDIS_ADDR"); v != "" {
		cfg.Store.RedisAddr = v
	}
	if v := os.Getenv("ECOPY_REDIS_PASS"); v != "" {
		cfg.Store.RedisPass = v
	}
	if v := os.Getenv("ECOPY_REDIS_DB"); v != "" {
		cfg.Store.RedisDB = atoiEnv("ECOPY_REDIS_DB", cfg.Store.RedisDB)
	}
	if v := os.Getenv("ECOPY_PG_DSN"); v != "" {
		cfg.Store.PGDSN = v
	}
	if v := os.Getenv("ECOPY_METRICS"); v != "" {
		cfg.Metrics.Enabled = atobEnv("ECOPY_METRICS", cfg.Metrics.Enabled)
	}
	if v := os.Getenv("ECOPY_METRICS_PATH"); v != "" {
		cfg.Metrics.Path = v
	}
	if v := os.Getenv("ECOPY_UI_ENABLED"); v != "" {
		cfg.UI.Enabled = atobEnv("ECOPY_UI_ENABLED", cfg.UI.Enabled)
	}
}

func getEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func atoiEnv(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func atobEnv(k string, def bool) bool {
	if v := os.Getenv(k); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
