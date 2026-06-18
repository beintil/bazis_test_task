package email

import (
	"bazis_test_task/pkg/logger"
	"context"
	"testing"
	"time"
)

func TestSendInvite_Success(t *testing.T) {
	log, _ := logger.NewLogger()
	s := NewSender(Config{}, log)
	if err := s.SendInvite(context.Background(), "a@b.com", "Team"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestCircuitBreaker_OpensOnFailures(t *testing.T) {
	log, _ := logger.NewLogger()
	s := NewSender(Config{
		SimulateFailure: true,
		MinRequests:     3,
		FailureRatio:    0.5,
		OpenTimeout:     time.Minute,
	}, log)

	ctx := context.Background()
	// Все вызовы падают после порога circuit breaker открывается
	for i := 0; i < 5; i++ {
		if err := s.SendInvite(ctx, "a@b.com", "Team"); err == nil {
			t.Fatal("expected failure from simulated outage")
		}
	}

	// На открытом брикер вызов завершается быстро ошибкой ErrServiceUnavailable
	if err := s.SendInvite(ctx, "a@b.com", "Team"); err != ErrServiceUnavailable {
		t.Fatalf("expected ErrServiceUnavailable when breaker open, got %v", err)
	}
}
