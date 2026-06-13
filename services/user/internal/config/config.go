// Package config defines the user-service configuration, sourced entirely from
// the environment (Twelve-Factor). Defaults are dev-friendly; production
// overrides everything via the deployment's ConfigMap/Secret + env.
package config

import (
	"time"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/config"
)

// Config is the fully-resolved user-service configuration.
type Config struct {
	ServiceName string
	Environment string
	Version     string

	HTTPPort  int
	GRPCPort  int
	AdminPort int

	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
	HTTPIdleTimeout  time.Duration
	ShutdownTimeout  time.Duration

	LogLevel  string
	LogFormat string

	PostgresDSN       string
	PGMaxConns        int32
	PGMinConns        int32
	PGMaxConnLifetime time.Duration

	RedisAddr     string
	RedisPassword string
	RedisDB       int
	CacheTTL      time.Duration

	KafkaBrokers         []string
	KafkaTopicUserEvents string

	OTLPEndpoint     string
	OTLPInsecure     bool
	OTELSamplerRatio float64
	OTELNamespace    string
	OTELEnabled      bool

	JWTSigningKey string
	JWTIssuer     string
	JWTAudience   string
	JWTAccessTTL  time.Duration
	AuthEnabled   bool

	RateLimitRPS   float64
	RateLimitBurst int

	OutboxInterval  time.Duration
	OutboxBatchSize int
	BcryptCost      int
}

// Load reads configuration from the environment.
func Load() Config {
	return Config{
		ServiceName: config.String("SERVICE_NAME", "user-service"),
		Environment: config.String("ENVIRONMENT", "development"),
		Version:     config.String("VERSION", "dev"),

		HTTPPort:  config.Int("HTTP_PORT", 8080),
		GRPCPort:  config.Int("GRPC_PORT", 9090),
		AdminPort: config.Int("ADMIN_PORT", 9091),

		HTTPReadTimeout:  config.Duration("HTTP_READ_TIMEOUT", 5*time.Second),
		HTTPWriteTimeout: config.Duration("HTTP_WRITE_TIMEOUT", 10*time.Second),
		HTTPIdleTimeout:  config.Duration("HTTP_IDLE_TIMEOUT", 120*time.Second),
		ShutdownTimeout:  config.Duration("SHUTDOWN_TIMEOUT", 20*time.Second),

		LogLevel:  config.String("LOG_LEVEL", "info"),
		LogFormat: config.String("LOG_FORMAT", "json"),

		PostgresDSN:       config.String("POSTGRES_DSN", "postgres://app:app@localhost:5432/users?sslmode=disable"),
		PGMaxConns:        int32(config.Int("POSTGRES_MAX_CONNS", 20)),
		PGMinConns:        int32(config.Int("POSTGRES_MIN_CONNS", 2)),
		PGMaxConnLifetime: config.Duration("POSTGRES_MAX_CONN_LIFETIME", time.Hour),

		RedisAddr:     config.String("REDIS_ADDR", "localhost:6379"),
		RedisPassword: config.String("REDIS_PASSWORD", ""),
		RedisDB:       config.Int("REDIS_DB", 0),
		CacheTTL:      config.Duration("CACHE_TTL", 5*time.Minute),

		KafkaBrokers:         config.Strings("KAFKA_BROKERS", []string{"localhost:9092"}),
		KafkaTopicUserEvents: config.String("KAFKA_TOPIC_USER_EVENTS", "user.events.v1"),

		OTLPEndpoint:     config.String("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317"),
		OTLPInsecure:     config.Bool("OTEL_EXPORTER_OTLP_INSECURE", true),
		OTELSamplerRatio: config.Float("OTEL_TRACES_SAMPLER_RATIO", 1.0),
		OTELNamespace:    config.String("OTEL_SERVICE_NAMESPACE", "platform"),
		OTELEnabled:      config.Bool("OTEL_ENABLED", true),

		JWTSigningKey: config.String("JWT_SIGNING_KEY", "dev-only-insecure-change-me-please-32-bytes"),
		JWTIssuer:     config.String("JWT_ISSUER", "https://auth.platform.local"),
		JWTAudience:   config.String("JWT_AUDIENCE", "platform"),
		JWTAccessTTL:  config.Duration("JWT_ACCESS_TTL", 15*time.Minute),
		AuthEnabled:   config.Bool("AUTH_ENABLED", true),

		RateLimitRPS:   config.Float("RATE_LIMIT_RPS", 100),
		RateLimitBurst: config.Int("RATE_LIMIT_BURST", 200),

		OutboxInterval:  config.Duration("OUTBOX_POLL_INTERVAL", time.Second),
		OutboxBatchSize: config.Int("OUTBOX_BATCH_SIZE", 100),
		BcryptCost:      config.Int("BCRYPT_COST", 10),
	}
}
