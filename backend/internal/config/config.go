package config

import (
	"fmt"
	"os"
	"time"

	"github.com/ilyakaznacheev/cleanenv"
)

type Config struct {
	Env        string `env:"ENV" env-default:"local"`
	Debug      bool   `env:"DEBUG" env-default:"false"`
	HTTP       HTTPConfig
	Log        LogConfig
	Postgres   PostgresConfig
	Redis      RedisConfig
	RabbitMQ   RabbitMQConfig
	Storage    StorageConfig
	Auth       AuthConfig
	Firebase   FirebaseConfig
	Telegram   TelegramConfig
	B2C        B2CConfig
	Clustering ClusteringConfig
	Relay      RelayConfig
	Scheduler  SchedulerConfig
	Business   BusinessConfig
	Payme      PaymeConfig
	Click      ClickConfig
	Fiscal     FiscalConfig
}

type HTTPConfig struct {
	Port        string   `env:"HTTP_PORT" env-default:":8000"`
	CORSOrigins []string `env:"CORS_ORIGINS" env-default:"*"`
}

type LogConfig struct {
	Level  string `env:"LOG_LEVEL" env-default:"info"`
	Format string `env:"LOG_FORMAT" env-default:"json"`
}

type PostgresConfig struct {
	URL string `env:"DATABASE_URL" env-required:"true"`
}

type RedisConfig struct {
	URL string `env:"REDIS_URL" env-default:"redis://localhost:6379"`
}

type RabbitMQConfig struct {
	URL string `env:"RABBITMQ_URL" env-default:"amqp://guest:123@localhost:5672/"`
}

type StorageConfig struct {
	Endpoint        string `env:"MINIO_ENDPOINT" env-default:"localhost:9000"`
	AccessKeyID     string `env:"MINIO_ACCESS_KEY" env-default:""`
	SecretAccessKey string `env:"MINIO_SECRET_KEY" env-default:""`
	UseSSL          bool   `env:"MINIO_SECURE" env-default:"false"`
}

type AuthConfig struct {
	SecretKey              string        `env:"SECRET_KEY" env-default:""`
	InviteCodeSecretKey    string        `env:"INVITE_CODE_SECRET_KEY" env-default:""`
	AccessTokenExpireMin   int           `env:"ACCESS_TOKEN_EXPIRE_MINUTES" env-default:"15"`
	RefreshTokenExpireDays int           `env:"REFRESH_TOKEN_EXPIRE_DAYS" env-default:"30"`
	AccessTokenTTL         time.Duration `env:"-"`
	RefreshTokenTTL        time.Duration `env:"-"`
}

type FirebaseConfig struct {
	CredentialsPath string `env:"FIREBASE_CREDENTIALS_PATH" env-default:""`
}

type TelegramConfig struct {
	BotToken string `env:"TELEGRAM_BOT_TOKEN" env-default:""`
}

type B2CConfig struct {
	ServiceAPIKey string `env:"B2C_SERVICE_API_KEY" env-default:""`
}

type ClusteringConfig struct {
	GRPCAddr string        `env:"CLUSTERING_GRPC_ADDR" env-default:"localhost:50051"`
	Timeout  time.Duration `env:"CLUSTERING_TIMEOUT" env-default:"10s"`
}

type RelayConfig struct {
	PollInterval time.Duration `env:"OUTBOX_RELAY_POLL_INTERVAL" env-default:"1s"`
	BatchSize    int           `env:"OUTBOX_RELAY_BATCH_SIZE" env-default:"50"`
	MaxRetries   int           `env:"OUTBOX_RELAY_MAX_RETRIES" env-default:"5"`
}

type SchedulerConfig struct {
	DayOfWeek string `env:"ROUTE_SCHEDULER_DAY" env-default:"sun"`
	Hour      int    `env:"ROUTE_SCHEDULER_HOUR" env-default:"23"`
	Minute    int    `env:"ROUTE_SCHEDULER_MINUTE" env-default:"0"`
}

type BusinessConfig struct {
	MinDeliveryDaysOffset int `env:"MIN_DELIVERY_DAYS_OFFSET" env-default:"1"`
}

type PaymeConfig struct {
	MerchantID   string `env:"PAYME_MERCHANT_ID" env-default:""`
	Key          string `env:"PAYME_KEY" env-default:""`
	CheckoutURL  string `env:"PAYME_CHECKOUT_URL" env-default:"https://checkout.paycom.uz"`
	AccountField string `env:"PAYME_ACCOUNT_FIELD" env-default:"order_id"`
	ReturnURL    string `env:"PAYME_RETURN_URL" env-default:""`
}

type ClickConfig struct {
	ServiceID      string `env:"CLICK_SERVICE_ID" env-default:""`
	MerchantID     string `env:"CLICK_MERCHANT_ID" env-default:""`
	MerchantUserID string `env:"CLICK_MERCHANT_USER_ID" env-default:""`
	SecretKey      string `env:"CLICK_SECRET_KEY" env-default:""`
	PayURL         string `env:"CLICK_PAY_URL" env-default:"https://my.click.uz/services/pay"`
	APIURL         string `env:"CLICK_API_URL" env-default:"https://api.click.uz/v2/merchant"`
	ReturnURL      string `env:"CLICK_RETURN_URL" env-default:""`
}

type FiscalConfig struct {
	DefaultIKPU string `env:"FISCAL_DEFAULT_IKPU" env-default:""`
	PackageCode string `env:"FISCAL_PACKAGE_CODE" env-default:""`
	VATPercent  int    `env:"FISCAL_VAT_PERCENT" env-default:"0"`
	TIN         string `env:"FISCAL_TIN" env-default:""`
}

func Load() (*Config, error) {
	var cfg Config

	if _, err := os.Stat(".env"); err == nil {
		if err := cleanenv.ReadConfig(".env", &cfg); err != nil {
			return nil, fmt.Errorf("failed to read .env file: %w", err)
		}
	} else if err := cleanenv.ReadEnv(&cfg); err != nil {
		return nil, fmt.Errorf("failed to read env variables: %w", err)
	}

	cfg.Auth.AccessTokenTTL = time.Duration(cfg.Auth.AccessTokenExpireMin) * time.Minute
	cfg.Auth.RefreshTokenTTL = time.Duration(cfg.Auth.RefreshTokenExpireDays) * 24 * time.Hour

	return &cfg, nil
}

func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		panic(err)
	}
	return cfg
}
