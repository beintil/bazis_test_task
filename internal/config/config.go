package config

import (
	"bazis_test_task/pkg/logger"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	govalidator "github.com/go-playground/validator/v10"
	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
	"github.com/mitchellh/mapstructure"
	"github.com/spf13/viper"
)

type Env string

var (
	Local Env = "local"
	Dev   Env = "dev"
	Prod  Env = "prod"
)

type Config struct {
	*fileConfig
	*envConfig
}

type envConfig struct {
	Env           Env  `env:"ENV" env-default:"local"`
	RunMigrations bool `env:"RUN_MIGRATIONS" env-default:"true"`
	MySQL         MySQLConfig
	Redis         RedisConfig
	Auth          AuthConfig
	Email         EmailConfig
}

type MySQLConfig struct {
	Host            string        `env:"MYSQL_HOST" env-default:"localhost"`
	Port            int           `env:"MYSQL_PORT" env-default:"3306"`
	User            string        `env:"MYSQL_USER" env-required:"true"`
	Password        string        `env:"MYSQL_PASSWORD" env-required:"true"`
	Database        string        `env:"MYSQL_DATABASE" env-required:"true"`
	MaxOpenConns    int           `env:"MYSQL_MAX_OPEN_CONNS" env-default:"25"`
	MaxIdleConns    int           `env:"MYSQL_MAX_IDLE_CONNS" env-default:"25"`
	ConnMaxLifetime time.Duration `env:"MYSQL_CONN_MAX_LIFETIME" env-default:"5m"`
	ConnMaxIdleTime time.Duration `env:"MYSQL_CONN_MAX_IDLE_TIME" env-default:"5m"`
	RequestTimeout  time.Duration `env:"MYSQL_REQUEST_TIMEOUT" env-default:"5s"`
}

func (c MySQLConfig) DSN() string {
	return fmt.Sprintf(
		"%s:%s@tcp(%s:%d)/%s?parseTime=true&charset=utf8mb4&loc=UTC&multiStatements=true",
		c.User, c.Password, c.Host, c.Port, c.Database,
	)
}

type RedisConfig struct {
	Host     string `env:"REDIS_HOST" env-default:"localhost"`
	Port     string `env:"REDIS_PORT" env-default:"6379"`
	Password string `env:"REDIS_PASSWORD" env-default:""`
	DB       int    `env:"REDIS_DB" env-default:"0"`
}

type AuthConfig struct {
	JWTSecret         string `env:"AUTH_JWT_SECRET" env-required:"true"`
	AccessTokenTTLSec int    `env:"ACCESS_TOKEN_TTL_SEC" env-default:"3600"`
}

func (c AuthConfig) AccessTokenTTL() time.Duration {
	return time.Duration(c.AccessTokenTTLSec) * time.Second
}

type EmailConfig struct {
	FailureRatio    float64       `env:"EMAIL_CB_FAILURE_RATIO" env-default:"0.6"`
	MinRequests     int           `env:"EMAIL_CB_MIN_REQUESTS" env-default:"3"`
	OpenTimeout     time.Duration `env:"EMAIL_CB_OPEN_TIMEOUT" env-default:"10s"`
	SimulateFailure bool          `env:"EMAIL_SIMULATE_FAILURE" env-default:"false"`
}

type fileConfig struct {
	Server  ServerConfig  `mapstructure:"server" validate:"required"`
	Handler HandlerConfig `mapstructure:"handler" validate:"required"`
	Cache   CacheConfig   `mapstructure:"cache" validate:"required"`
}

type CacheConfig struct {
	// TeamTasksTTL - время жизни кеша списка задач команды
	TeamTasksTTL time.Duration `mapstructure:"team_tasks_ttl" validate:"required"`
}

type ServerConfig struct {
	Port            int           `mapstructure:"port" validate:"required"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout" validate:"required"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout" validate:"required"`
	MaxHeaderBytes  int           `mapstructure:"max_header_bytes" validate:"required"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout" validate:"required"`
}

type HandlerConfig struct {
	RequestTimeout     time.Duration `mapstructure:"request_timeout" validate:"required"`
	AllowedCORSOrigins string        `mapstructure:"allowed_cors_origins"`
	RateLimitPerMin    int           `mapstructure:"rate_limit_per_min"` // запросов в минуту на пользователя
}

func MustConfig(log logger.Logger) *Config {
	if err := loadDotEnvUpwards(); err != nil {
		log.Warningf("no .env file loaded: %v", err)
	}

	path := fetchConfigPath()
	if path == "" {
		log.Panic("config path is empty (use --config or CONFIG_PATH)")
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		log.Panic("config file does not exist: " + path)
	}

	viper.SetConfigFile(path)
	viper.SetConfigType("yaml")

	if err := viper.ReadInConfig(); err != nil {
		log.Panicf("Error reading config file: %v", err)
	}

	var fileCfg fileConfig
	if err := viper.Unmarshal(&fileCfg, viper.DecodeHook(
		mapstructure.StringToTimeDurationHookFunc(),
	)); err != nil {
		log.Panicf("unable to decode config into struct: %v", err)
	}

	if fileCfg.Handler.RateLimitPerMin == 0 {
		fileCfg.Handler.RateLimitPerMin = 100
	}

	validate := govalidator.New()
	if err := validate.Struct(fileCfg); err != nil {
		log.Panicf("unable to validate config file: %v", err)
	}

	var envCfg envConfig
	if err := cleanenv.ReadEnv(&envCfg); err != nil {
		log.Panic("failed to read envConfig: " + err.Error())
	}

	return &Config{
		fileConfig: &fileCfg,
		envConfig:  &envCfg,
	}
}

func loadDotEnvUpwards() error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	dir := wd
	for i := 0; i < 10; i++ {
		envPath := filepath.Join(dir, ".env")
		if _, statErr := os.Stat(envPath); statErr == nil {
			return godotenv.Load(envPath)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return godotenv.Load()
}

func fetchConfigPath() string {
	var res string
	flag.StringVar(&res, "config", "", "path to config file")
	flag.Parse()
	if res == "" {
		res = os.Getenv("CONFIG_PATH")
	}
	return res
}
