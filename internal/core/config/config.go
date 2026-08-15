// Package config loads and validates Management Harness configuration.
package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config is the top-level configuration for the Management Harness.
type Config struct {
	Server    ServerConfig              `mapstructure:"server"`
	Proxy     ProxyConfig               `mapstructure:"proxy"`
	Manager   ManagerConfig             `mapstructure:"manager"`
	Redis     RedisConfig               `mapstructure:"redis"`
	Postgres  PostgresConfig            `mapstructure:"postgres"`
	Providers map[string]ProviderConfig `mapstructure:"providers"`
	Guardian  GuardianConfig            `mapstructure:"guardian"`
	Metrics   MetricsConfig             `mapstructure:"metrics"`
	Logging   LoggingConfig             `mapstructure:"logging"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Host         string        `mapstructure:"host"`
	Port         int           `mapstructure:"port"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
}

// ProxyConfig holds proxy-specific settings.
type ProxyConfig struct {
	Enabled         bool          `mapstructure:"enabled"`
	DefaultProvider string        `mapstructure:"default_provider"`
	UpstreamTimeout time.Duration `mapstructure:"upstream_timeout"`
	RequireAuth     bool          `mapstructure:"require_auth"`
}

// ManagerConfig holds management API settings.
type ManagerConfig struct {
	Enabled    bool   `mapstructure:"enabled"`
	Host       string `mapstructure:"host"`
	Port       int    `mapstructure:"port"`
	AdminToken string `mapstructure:"admin_token"`
	JWTSecret  string `mapstructure:"jwt_secret"`
	WebEnabled bool   `mapstructure:"web_enabled"`
	WebDistDir string `mapstructure:"web_dist_dir"`
}

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

// PostgresConfig holds PostgreSQL connection settings.
type PostgresConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	DSN     string `mapstructure:"dsn"`
}

// ProviderConfig holds settings for a single upstream provider.
type ProviderConfig struct {
	Type    string `mapstructure:"type"`
	APIKey  string `mapstructure:"api_key"`
	BaseURL string `mapstructure:"base_url"`
	Enabled bool   `mapstructure:"enabled"`
}

// GuardianConfig holds security guardian settings.
type GuardianConfig struct {
	Enabled        bool `mapstructure:"enabled"`
	BlockInjection bool `mapstructure:"block_injection"`
	BlockJailbreak bool `mapstructure:"block_jailbreak"`
	RedactPII      bool `mapstructure:"redact_pii"`
}

// MetricsConfig holds Prometheus metrics settings.
type MetricsConfig struct {
	Enabled bool   `mapstructure:"enabled"`
	Port    int    `mapstructure:"port"`
	Path    string `mapstructure:"path"`
}

// LoggingConfig holds logging settings.
type LoggingConfig struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"`
}

// Load reads configuration from the given file (optional) and environment variables.
// Environment variables use the MH_ prefix (e.g. MH_SERVER_PORT).
func Load(configFile string) *Config {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("./configs")
	v.AddConfigPath("/etc/management-harness")

	if configFile != "" {
		v.SetConfigFile(configFile)
	}

	v.SetEnvPrefix("MH")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	setDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		if configFile != "" {
			// Only fatal if an explicit config file was requested.
			panic(fmt.Sprintf("failed to read config %q: %v", configFile, err))
		}
		// Otherwise fall back to defaults + env.
	}

	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		panic(fmt.Sprintf("failed to unmarshal config: %v", err))
	}
	if err := cfg.Validate(); err != nil {
		panic(fmt.Sprintf("invalid configuration: %v", err))
	}
	return cfg
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.read_timeout", 30*time.Second)
	v.SetDefault("server.write_timeout", 30*time.Second)

	v.SetDefault("proxy.enabled", true)
	v.SetDefault("proxy.default_provider", "openai")
	v.SetDefault("proxy.upstream_timeout", 60*time.Second)
	v.SetDefault("proxy.require_auth", true)

	v.SetDefault("manager.enabled", true)
	v.SetDefault("manager.host", "0.0.0.0")
	v.SetDefault("manager.port", 8090)
	v.SetDefault("manager.web_enabled", true)
	v.SetDefault("manager.web_dist_dir", "internal/web/dist")

	v.SetDefault("redis.enabled", false)
	v.SetDefault("redis.addr", "localhost:6379")
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)

	v.SetDefault("postgres.enabled", false)
	v.SetDefault("postgres.dsn", "postgres://postgres:postgres@localhost:5432/harness?sslmode=disable")

	v.SetDefault("guardian.enabled", true)
	v.SetDefault("guardian.block_injection", true)
	v.SetDefault("guardian.block_jailbreak", true)
	v.SetDefault("guardian.redact_pii", true)

	v.SetDefault("metrics.enabled", true)
	v.SetDefault("metrics.port", 9091)
	v.SetDefault("metrics.path", "/metrics")

	v.SetDefault("logging.level", "info")
	v.SetDefault("logging.format", "json")
}

// Validate checks the configuration for correctness.
func (c *Config) Validate() error {
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535")
	}
	if c.Proxy.Enabled && c.Proxy.RequireAuth && len(c.Providers) == 0 && len(c.Providers) == 0 {
		// auth can be satisfied by the key store; no hard requirement on providers here.
	}
	if c.Guardian.RedactPII && !c.Guardian.Enabled {
		return fmt.Errorf("guardian.redact_pii requires guardian.enabled")
	}
	return nil
}
