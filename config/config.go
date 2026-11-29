// Package config читает настройки из переменных окружения. Для локального запуска их можно
// положить в .env (образец — .env.example). Уже заданные в окружении переменные .env не перекрывает.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/go-playground/validator/v10"
	"github.com/joho/godotenv"
)

const dotEnvPath = ".env"

type Config struct {
	Server   ServerConfig
	Postgres PostgresConfig
	IAM      IAMConfig
	AI       AIConfig
	Import   ImportConfig
}

type ServerConfig struct {
	Host string `env:"LISTEN_ADDR" envDefault:"127.0.0.1:8080" validate:"required"`
	// TrustedProxies — адреса/CIDR прокси, которым разрешено передавать X-Real-IP.
	TrustedProxies  []string      `env:"TRUSTED_PROXY_CIDRS" envSeparator:","`
	BodyLimitBytes  int           `env:"HTTP_BODY_LIMIT_BYTES" envDefault:"5308416" validate:"gte=1"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"30s" validate:"gt=0"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"110s" validate:"gt=0"`
	IdleTimeout     time.Duration `env:"HTTP_IDLE_TIMEOUT" envDefault:"60s" validate:"gt=0"`
	ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"15s" validate:"gt=0"`
}

type PostgresConfig struct {
	DSN      string `env:"DATABASE_URL,required,notEmpty"`
	MaxConns int    `env:"POSTGRES_MAX_CONNS" envDefault:"16" validate:"gte=1"`
}

type IAMConfig struct {
	SessionTTL time.Duration `env:"SESSION_TTL" envDefault:"720h" validate:"gt=0"`
}

type AIConfig struct {
	// APIKey пустой — ИИ выключен, остальное API работает.
	APIKey            string        `env:"OPENROUTER_API_KEY"`
	Model             string        `env:"OPENROUTER_MODEL" envDefault:"deepseek/deepseek-v4-flash-0731" validate:"required"`
	BaseURL           string        `env:"OPENROUTER_URL" envDefault:"https://openrouter.ai/api/v1/chat/completions" validate:"url"`
	Timeout           time.Duration `env:"OPENROUTER_TIMEOUT" envDefault:"75s" validate:"gt=0"`
	GlobalMonthUSD    float64       `env:"AI_GLOBAL_MONTH_USD" envDefault:"10" validate:"gt=0"`
	UserMonthUSD      float64       `env:"AI_USER_MONTH_USD" envDefault:"0.5" validate:"gt=0"`
	UserDailyRequests int           `env:"AI_USER_DAILY_REQUESTS" envDefault:"30" validate:"gte=1"`
}

type ImportConfig struct {
	MaxFileBytes int64         `env:"IMPORT_MAX_FILE_BYTES" envDefault:"5242880" validate:"gte=1"`
	MaxPages     int           `env:"IMPORT_MAX_PAGES" envDefault:"20" validate:"gte=1"`
	Timeout      time.Duration `env:"IMPORT_TIMEOUT" envDefault:"30s" validate:"gt=0"`
	// LibreOfficeBin — на macOS: /Applications/LibreOffice.app/Contents/MacOS/soffice.
	LibreOfficeBin string `env:"LIBREOFFICE_BIN" envDefault:"libreoffice" validate:"required"`
}

// Load подхватывает .env (если файл есть), разбирает окружение и проверяет значения.
func Load() (cfg *Config, err error) {
	if err = godotenv.Load(dotEnvPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("config.Load.DotEnv(path: %s): %w", dotEnvPath, err)
	}

	cfg = &Config{}
	if err = env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("config.Load.Parse: %w", err)
	}

	if err = validator.New().Struct(cfg); err != nil {
		return nil, fmt.Errorf("config.Load.Validate: %w", err)
	}

	return cfg, nil
}
