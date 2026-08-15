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
	Server     ServerConfig              `mapstructure:"server"`
	Proxy      ProxyConfig               `mapstructure:"proxy"`
	Manager    ManagerConfig             `mapstructure:"manager"`
	Redis      RedisConfig               `mapstructure:"redis"`
	Providers  map[string]ProviderConfig `mapstructure:"providers"`
	Guardian   GuardianConfig            `mapstructure:"guardian"`
	Metrics    MetricsConfig             `mapstructure:"metrics"`
	Pricing    PricingConfig            `mapstructure:"pricing"`
	Breaker    BreakerConfig            `mapstructure:"breaker"`
	Logging    LoggingConfig             `mapstructure:"logging"`
}

// PricingConfig controls token-cost computation for the per-identity cost
// metric and budget-estimate reconciliation.
type PricingConfig struct {
	// DefaultRate is the conservative fallback USD cost per 1K tokens when a
	// model is not present in the built-in price table.
	DefaultRate float64 `mapstructure:"default_rate"`
}

// BreakerConfig tunes the per-provider circuit breaker. Values here are used
// unless a provider overrides them via ProviderConfig.Breaker.
type BreakerConfig struct {
	MaxFailures int           `mapstructure:"max_failures"`
	Cooldown    time.Duration `mapstructure:"cooldown"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Host         string        `mapstructure:"host"`
	Port         int           `mapstructure:"port"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
	IdleTimeout  time.Duration `mapstructure:"idle_timeout"`
	TLSEnabled   bool          `mapstructure:"tls_enabled"`
	TLSCert      string        `mapstructure:"tls_cert"`
	TLSKey       string        `mapstructure:"tls_key"`
}

// ProxyConfig holds proxy-specific settings.
type ProxyConfig struct {
	Enabled         bool          `mapstructure:"enabled"`
	DefaultProvider string        `mapstructure:"default_provider"`
	UpstreamTimeout time.Duration `mapstructure:"upstream_timeout"`
	RequireAuth     bool          `mapstructure:"require_auth"`
	MaxRequestBytes int           `mapstructure:"max_request_bytes"`
}

// ManagerConfig holds management API settings.
type ManagerConfig struct {
	Enabled        bool     `mapstructure:"enabled"`
	Host           string   `mapstructure:"host"`
	Port           int      `mapstructure:"port"`
	AdminToken     string   `mapstructure:"admin_token"`
	JWTSecret      string   `mapstructure:"jwt_secret"`
	AllowedOrigins []string `mapstructure:"allowed_origins"`
	WebEnabled     bool     `mapstructure:"web_enabled"`
	WebDistDir     string   `mapstructure:"web_dist_dir"`
}

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

// ProviderConfig holds settings for a single upstream provider.
type ProviderConfig struct {
	Type    string `mapstructure:"type"`
	APIKey  string `mapstructure:"api_key"`
	BaseURL string `mapstructure:"base_url"`
	Enabled bool   `mapstructure:"enabled"`
	// Breaker overrides the global circuit-breaker settings for this provider.
	Breaker BreakerConfig `mapstructure:"breaker"`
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

	// AutomaticEnv only resolves keys that are known (have a default or are
	// explicitly bound). Bind the secret keys so they can be supplied via the
	// environment (MH_MANAGER_ADMIN_TOKEN / MH_MANAGER_JWT_SECRET) as required
	// by the security remediation.
	_ = v.BindEnv("manager.admin_token")
	_ = v.BindEnv("manager.jwt_secret")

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
	v.SetDefault("server.idle_timeout", 120*time.Second)
	v.SetDefault("server.tls_enabled", false)
	v.SetDefault("server.tls_cert", "")
	v.SetDefault("server.tls_key", "")

	v.SetDefault("proxy.enabled", true)
	v.SetDefault("proxy.default_provider", "openai")
	v.SetDefault("proxy.upstream_timeout", 60*time.Second)
	v.SetDefault("proxy.require_auth", true)
	v.SetDefault("proxy.max_request_bytes", 4*1024*1024)

	v.SetDefault("manager.enabled", true)
	v.SetDefault("manager.host", "0.0.0.0")
	v.SetDefault("manager.port", 8090)
	v.SetDefault("manager.allowed_origins", []string{"http://localhost:8090"})
	v.SetDefault("manager.web_enabled", true)
	v.SetDefault("manager.web_dist_dir", "internal/web/dist")

	v.SetDefault("redis.enabled", false)
	v.SetDefault("redis.addr", "localhost:6379")
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)

	v.SetDefault("guardian.enabled", true)
	v.SetDefault("guardian.block_injection", true)
	v.SetDefault("guardian.block_jailbreak", true)
	v.SetDefault("guardian.redact_pii", true)

	v.SetDefault("metrics.enabled", true)
	v.SetDefault("metrics.port", 9091)
	v.SetDefault("metrics.path", "/metrics")

	v.SetDefault("pricing.default_rate", 3.0)

	// Circuit breaker: conservative production defaults. Per-provider overrides
	// may be supplied via providers.<name>.breaker.
	v.SetDefault("breaker.max_failures", 5)
	v.SetDefault("breaker.cooldown", 10*time.Second)

	v.SetDefault("logging.level", "info")
	v.SetDefault("logging.format", "json")
}

// Insecure default secrets that must never be used in a real deployment.
var insecureSecrets = map[string]bool{
	"":                         true,
	"dev-admin-token":          true,
	"dev-jwt-secret-change-me": true,
	"changeme":                 true,
	"secret":                   true,
}

// Validate checks the configuration for correctness.
func (c *Config) Validate() error {
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be between 1 and 65535")
	}
	if c.Manager.Port <= 0 || c.Manager.Port > 65535 {
		return fmt.Errorf("manager.port must be between 1 and 65535")
	}
	if c.Server.TLSEnabled {
		if c.Server.TLSCert == "" || c.Server.TLSKey == "" {
			return fmt.Errorf("server.tls_enabled requires server.tls_cert and server.tls_key")
		}
	}
	if c.Proxy.MaxRequestBytes <= 0 {
		return fmt.Errorf("proxy.max_request_bytes must be greater than 0")
	}
	if c.Guardian.RedactPII && !c.Guardian.Enabled {
		return fmt.Errorf("guardian.redact_pii requires guardian.enabled")
	}
	// Reject wildcard CORS origins in any environment.
	for _, o := range c.Manager.AllowedOrigins {
		if o == "*" {
			return fmt.Errorf("manager.allowed_origins must not contain \"*\"; specify explicit origins")
		}
	}
	// Reject insecure default secrets.
	if insecureSecrets[c.Manager.AdminToken] {
		return fmt.Errorf("manager.admin_token is using an insecure default; set MH_MANAGER_ADMIN_TOKEN")
	}
	if insecureSecrets[c.Manager.JWTSecret] {
		return fmt.Errorf("manager.jwt_secret is using an insecure default; set MH_MANAGER_JWT_SECRET")
	}
	return nil
}
