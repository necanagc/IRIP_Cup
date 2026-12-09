package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ilyakaznacheev/cleanenv"
)

type Config struct {
	HTTPServer HTTPServerConfig
	CORS       CORSConfig
	Cookie     CookieConfig
	Postgres   PostgresConfig
	Redis      RedisConfig
	Argon      ArgonConfig
	JWT        JWTConfig
	Docx       DocxConfig
	Storage    StorageConfig
	ML         MLConfig
	Logger     LoggerConfig
}

type HTTPServerConfig struct {
	Port              string        `env:"HTTP_SERVER_PORT" env-default:"8080"`
	ReadTimeout       time.Duration `env:"HTTP_SERVER_READ_TIMEOUT" env-default:"30s"`
	ReadHeaderTimeout time.Duration `env:"HTTP_SERVER_READ_HEADER_TIMEOUT" env-default:"5s"`
	WriteTimeout      time.Duration `env:"HTTP_SERVER_WRITE_TIMEOUT" env-default:"60s"`
	IdleTimeout       time.Duration `env:"HTTP_SERVER_IDLE_TIMEOUT" env-default:"120s"`
	ShutdownTimeout   time.Duration `env:"HTTP_SERVER_SHUT_DOWN_TIMEOUT" env-default:"5s"`
}

type CORSConfig struct {
	AllowedOrigins []string `env:"CORS_ALLOWED_ORIGINS" env-separator:"," env-default:"http://localhost,http://localhost:5173"`
}

type CookieConfig struct {
	Name     string `env:"COOKIE_NAME" env-default:"refresh_token"`
	Path     string `env:"COOKIE_PATH" env-default:"/api/v1/auth"`
	Domain   string `env:"COOKIE_DOMAIN"`
	Secure   bool   `env:"COOKIE_SECURE" env-default:"false"`
	HTTPOnly bool   `env:"COOKIE_HTTP_ONLY" env-default:"true"`
	SameSite string `env:"COOKIE_SAME_SITE" env-default:"lax"`
}

type PostgresConfig struct {
	User              string        `env:"POSTGRES_USER" env-required:"true"`
	Password          string        `env:"POSTGRES_PASSWORD" env-required:"true"`
	Host              string        `env:"POSTGRES_HOST" env-required:"true"`
	Port              string        `env:"POSTGRES_PORT" env-default:"5432"`
	DB                string        `env:"POSTGRES_DB" env-required:"true"`
	SSLMode           string        `env:"POSTGRES_SSL_MODE" env-default:"disable"`
	MaxConns          int32         `env:"POSTGRES_MAX_CONNS" env-default:"25"`
	MinConns          int32         `env:"POSTGRES_MIN_CONNS" env-default:"5"`
	MaxConnLifetime   time.Duration `env:"POSTGRES_MAX_CONN_LIFETIME" env-default:"1h"`
	MaxConnIdleTime   time.Duration `env:"POSTGRES_MAX_CONN_IDLE_TIME" env-default:"30m"`
	HealthCheckPeriod time.Duration `env:"POSTGRES_HEALTH_CHECK_PERIOD" env-default:"1m"`
	ConnectTimeout    time.Duration `env:"POSTGRES_CONNECT_TIMEOUT" env-default:"5s"`
	StatementTimeout  time.Duration `env:"POSTGRES_STATEMENT_TIMEOUT" env-default:"30s"`
}

type RedisConfig struct {
	Host              string        `env:"REDIS_HOST" env-required:"true"`
	Port              string        `env:"REDIS_PORT" env-default:"6379"`
	DB                int           `env:"REDIS_DB" env-default:"0"`
	User              string        `env:"REDIS_USER" env-default:"default"`
	Password          string        `env:"REDIS_PASSWORD"`
	PoolSize          int           `env:"REDIS_POOL_SIZE" env-default:"20"`
	MinIdleConns      int           `env:"REDIS_MIN_IDLE_CONNS" env-default:"5"`
	PoolTimeout       time.Duration `env:"REDIS_POOL_TIMEOUT" env-default:"1s"`
	ConnMaxIdleTime   time.Duration `env:"REDIS_CONN_MAX_IDLE_TIME" env-default:"5m"`
	DialTimeout       time.Duration `env:"REDIS_DIAL_TIMEOUT" env-default:"2s"`
	ReadTimeout       time.Duration `env:"REDIS_READ_TIMEOUT" env-default:"800ms"`
	WriteTimeout      time.Duration `env:"REDIS_WRITE_TIMEOUT" env-default:"800ms"`
	MaxRetries        int           `env:"REDIS_MAX_RETRIES" env-default:"3"`
	AIQueueKey        string        `env:"REDIS_AI_QUEUE_KEY" env-default:"ai_queue"`
	EphemeralCheckTTL time.Duration `env:"REDIS_EPHEMERAL_CHECK_TTL" env-default:"15m"`
}

type ArgonConfig struct {
	Memory      uint32 `env:"ARGON_MEMORY" env-default:"65536"`
	Iterations  uint32 `env:"ARGON_ITERATIONS" env-default:"3"`
	Parallelism uint8  `env:"ARGON_PARALLELISM" env-default:"1"`
	SaltLength  uint32 `env:"ARGON_SALT_LENGTH" env-default:"16"`
	KeyLength   uint32 `env:"ARGON_KEY_LENGTH" env-default:"32"`
}

type JWTConfig struct {
	PrivateKeyPath  string        `env:"JWT_PRIVATE_KEY_PATH" env-required:"true"`
	PublicKeyPath   string        `env:"JWT_PUBLIC_KEY_PATH" env-required:"true"`
	RefreshTokenTTL time.Duration `env:"JWT_REFRESH_TOKEN_TTL" env-default:"720h"`
	AccessTokenTTL  time.Duration `env:"JWT_ACCESS_TOKEN_TTL" env-default:"15m"`
}

type DocxConfig struct {
	MaxUploadMB     int    `env:"DOCX_MAX_UPLOAD_MB" env-default:"25"`
	MaxXMLMB        int    `env:"DOCX_MAX_XML_MB" env-default:"50"`
	MaxZipFiles     int    `env:"DOCX_MAX_ZIP_FILES" env-default:"200"`
	GostProfilesDir string `env:"GOST_PROFILES_DIR" env-default:"./configs/gost_profiles"`
}

type StorageConfig struct {
	LocalDir string `env:"STORAGE_LOCAL_DIR" env-default:"./data/uploads"`
}

type MLConfig struct {
	ServiceGRPCAddr   string        `env:"ML_SERVICE_GRPC_ADDR" env-default:"ml:50051"`
	GRPCTimeout       time.Duration `env:"ML_GRPC_TIMEOUT" env-default:"30s"`
	WorkerConcurrency int           `env:"ML_WORKER_CONCURRENCY" env-default:"2"`
}

type LoggerConfig struct {
	Level  string `env:"LOGGER_LEVEL" env-default:"info"`
	Status string `env:"LOGGER_STATUS" env-default:"production"`
}

func NewConfig() (*Config, error) {
	var cfg Config

	for _, path := range []string{".env", filepath.Join("backend-go", ".env")} {
		_, err := os.Stat(path)
		if err == nil {
			if err := cleanenv.ReadConfig(path, &cfg); err != nil {
				return nil, fmt.Errorf("read %s: %w", path, err)
			}
			return &cfg, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("stat %s: %w", path, err)
		}
	}

	if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
