package nostrpool

import (
	"context"
	"math"
	"math/rand/v2"
	"time"
)

// Backoff define o intervalo antes da tentativa n (começa em 1).
type Backoff interface {
	Next(attempt int) time.Duration
}

// Exponential cresce Initial*Factor^(n-1), limitado a Max, com jitter ±Jitter (0..1).
type Exponential struct {
	Initial, Max   time.Duration
	Factor, Jitter float64
}

func (e Exponential) Next(attempt int) time.Duration {
	d := float64(e.Initial) * math.Pow(e.Factor, float64(max(attempt, 1)-1))
	d = math.Min(d, float64(e.Max))
	d *= 1 + e.Jitter*(2*rand.Float64()-1)
	return time.Duration(d)
}

// Schedule usa intervalos explícitos; o último se repete.
type Schedule []time.Duration

func (s Schedule) Next(attempt int) time.Duration {
	if len(s) == 0 {
		return time.Second
	}
	return s[min(max(attempt, 1), len(s))-1]
}

// sleep espera d; retorna false se ctx encerrar antes.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
