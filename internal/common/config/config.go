package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 包含启动依赖，密钥通过 BASE_ 环境变量覆盖。
type Config struct {
	Server   Server   `mapstructure:"server"`
	Database Database `mapstructure:"database"`
	Redis    Redis    `mapstructure:"redis"`
	Security Security `mapstructure:"security"`
	Log      Log      `mapstructure:"log"`
}

// Server 约束监听地址与 HTTP 生命周期。
type Server struct {
	Addr            string
	Mode            string
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
	MaxBodyBytes    int64         `mapstructure:"max_body_bytes"`
	Swagger         bool
}

// Database 控制 MySQL 连接池。
type Database struct {
	Enabled bool
	DSN     string
	MaxOpen int `mapstructure:"max_open"`
	MaxIdle int `mapstructure:"max_idle"`
}

// Redis 配置可选缓存连接。
type Redis struct {
	Enabled  bool
	Addr     string
	Password string
	DB       int
}

// Security 选择 JWT 或 Redis 会话，Issuer 与 Audience 限制令牌用途。
type Security struct {
	Mode     string
	Secret   string
	Issuer   string
	Audience string
	TTL      time.Duration
}

// Log 配置结构化日志及可选滚动文件。
type Log struct {
	Level string
	File  string
}

// Load 从指定 YAML 读取配置并应用环境覆盖。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetEnvPrefix("BASE")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	defaults := map[string]any{
		"server.addr": ":8080", "server.mode": "debug", "server.read_timeout": "10s", "server.write_timeout": "15s", "server.shutdown_timeout": "10s", "server.max_body_bytes": 1048576, "server.swagger": false,
		"database.enabled": false, "database.dsn": "", "database.max_open": 20, "database.max_idle": 5,
		"redis.enabled": false, "redis.addr": "127.0.0.1:6379", "redis.password": "", "redis.db": 0,
		"security.mode": "jwt", "security.secret": "", "security.issuer": "base", "security.audience": "base-api", "security.ttl": "2h",
		"log.level": "info", "log.file": "",
	}
	for k, val := range defaults {
		v.SetDefault(k, val)
	}
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("读取配置: %w", err)
	}
	var c Config
	if err := v.Unmarshal(&c); err != nil {
		return nil, fmt.Errorf("解析配置: %w", err)
	}
	if c.Server.Mode != "debug" && c.Server.Mode != "release" && c.Server.Mode != "test" {
		return nil, fmt.Errorf("server.mode 无效")
	}
	if c.Server.Addr == "" || c.Server.ReadTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.ShutdownTimeout <= 0 || c.Server.MaxBodyBytes <= 0 {
		return nil, fmt.Errorf("HTTP 配置无效")
	}
	if c.Database.Enabled && (c.Database.DSN == "" || c.Database.MaxOpen < 1 || c.Database.MaxIdle < 0 || c.Database.MaxIdle > c.Database.MaxOpen) {
		return nil, fmt.Errorf("数据库配置无效")
	}
	if c.Redis.Enabled && (c.Redis.Addr == "" || c.Redis.DB < 0) {
		return nil, fmt.Errorf("Redis 配置无效")
	}
	if c.Security.Mode != "jwt" && c.Security.Mode != "redis" {
		return nil, fmt.Errorf("security.mode 必须为 jwt 或 redis")
	}
	if c.Security.Mode == "redis" && !c.Redis.Enabled {
		return nil, fmt.Errorf("Redis 会话模式要求启用 Redis")
	}
	if len(c.Security.Secret) < 32 || c.Security.TTL <= 0 || c.Security.Issuer == "" || c.Security.Audience == "" {
		return nil, fmt.Errorf("请设置至少 32 字节 BASE_SECURITY_SECRET 及有效的令牌配置")
	}
	return &c, nil
}
