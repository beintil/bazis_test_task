package config

import "time"

// NewTestConfig собирает минимальную конфигурацию для unit тестов
// (без чтения файлов и переменных окружения)
func NewTestConfig(jwtSecret string, accessTTLSec int) Config {
	return Config{
		fileConfig: &fileConfig{
			Server: ServerConfig{
				Port:            8080,
				ReadTimeout:     5 * time.Second,
				WriteTimeout:    5 * time.Second,
				MaxHeaderBytes:  1 << 20,
				ShutdownTimeout: 5 * time.Second,
			},
			Handler: HandlerConfig{
				RequestTimeout:  5 * time.Second,
				RateLimitPerMin: 100,
			},
		},
		envConfig: &envConfig{
			Env: Local,
			Auth: AuthConfig{
				JWTSecret:         jwtSecret,
				AccessTokenTTLSec: accessTTLSec,
			},
		},
	}
}
