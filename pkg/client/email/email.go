package email

import (
	"context"
	"errors"
	"time"

	"bazis_test_task/pkg/logger"

	"github.com/sony/gobreaker"
)

// ErrServiceUnavailable возвращается, когда circuit breaker открыт или вызов завершился ошибкой
var ErrServiceUnavailable = errors.New("email service unavailable")

type Sender interface {
	SendInvite(ctx context.Context, to string, teamName string) error
}

type Config struct {
	FailureRatio    float64
	MinRequests     int
	OpenTimeout     time.Duration
	SimulateFailure bool // если true, то внешний вызов всегда падает (для проверки circuit breaker)
}

type breakerSender struct {
	cb              *gobreaker.CircuitBreaker
	log             logger.Logger
	simulateFailure bool
}

func NewSender(cfg Config, log logger.Logger) Sender {
	minReq := uint32(cfg.MinRequests)
	if minReq == 0 {
		minReq = 3
	}
	ratio := cfg.FailureRatio
	if ratio <= 0 {
		ratio = 0.6
	}
	timeout := cfg.OpenTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	settings := gobreaker.Settings{
		Name:    "email-service",
		Timeout: timeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			if counts.Requests < minReq {
				return false
			}
			failureRatio := float64(counts.TotalFailures) / float64(counts.Requests)
			return failureRatio >= ratio
		},
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			log.Warningf("circuit breaker %q: %s -> %s", name, from, to)
		},
	}

	return &breakerSender{
		cb:              gobreaker.NewCircuitBreaker(settings),
		log:             log,
		simulateFailure: cfg.SimulateFailure,
	}
}

func (s *breakerSender) SendInvite(ctx context.Context, to string, teamName string) error {
	_, err := s.cb.Execute(func() (interface{}, error) {
		return nil, s.deliver(ctx, to, teamName)
	})
	if err != nil {
		s.log.Errorf("email SendInvite failed for %s: %v", to, err)
		return ErrServiceUnavailable
	}
	return nil
}

// deliver иммитирует обращение к внешнему email провайдеру
func (s *breakerSender) deliver(_ context.Context, to string, teamName string) error {
	if s.simulateFailure {
		return errors.New("simulated external email provider outage")
	}
	s.log.Infof("[mock-email] приглашение в команду %q отправлено на %s", teamName, to)
	return nil
}
