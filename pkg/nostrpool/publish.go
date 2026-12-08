package nostrpool

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/nbd-wtf/go-nostr"
)

type publishConfig struct {
	relays  []string
	minAcks int
}

type PublishOption func(*publishConfig)

// To restringe os destinos.
func To(urls ...string) PublishOption {
	return func(c *publishConfig) { c.relays = append([]string{}, urls...) }
}

// MinAcks define quantos relays precisam aceitar (padrão 1).
func MinAcks(n int) PublishOption { return func(c *publishConfig) { c.minAcks = max(n, 1) } }

type PublishReport struct{ Results []PublishResult }

func (r PublishReport) Accepted() (n int) {
	for _, res := range r.Results {
		if res.Err == nil {
			n++
		}
	}
	return n
}

// Failures junta os erros por relay (nil se todos aceitaram).
func (r PublishReport) Failures() error {
	var errs []error
	for _, res := range r.Results {
		if res.Err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", res.Relay, res.Err))
		}
	}
	return errors.Join(errs...)
}

// PublishAsync entrega cada resultado assim que chega; o canal fecha ao final.
func (p *Pool) PublishAsync(ctx context.Context, ev nostr.Event, opts ...PublishOption) (<-chan PublishResult, error) {
	cfg := publishConfig{minAcks: 1}
	for _, o := range opts {
		o(&cfg)
	}
	p.mu.Lock()
	closed := p.closed
	relays := p.selectLocked(cfg.relays, func(r *Relay) bool { return r.cfg.write })
	p.mu.Unlock()
	if closed {
		return nil, ErrPoolClosed
	}
	if len(relays) == 0 {
		return nil, ErrNoRelays
	}
	out := make(chan PublishResult, len(relays)) // bufferizado: nunca vaza goroutine
	var wg sync.WaitGroup
	for _, r := range relays {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out <- r.Publish(ctx, ev)
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()
	return out, nil
}

// Publish aguarda todos os destinos e exige o quórum.
func (p *Pool) Publish(ctx context.Context, ev nostr.Event, opts ...PublishOption) (PublishReport, error) {
	cfg := publishConfig{minAcks: 1}
	for _, o := range opts {
		o(&cfg)
	}
	var report PublishReport
	results, err := p.PublishAsync(ctx, ev, opts...)
	if err != nil {
		return report, err
	}
	for res := range results {
		report.Results = append(report.Results, res)
	}
	if got := report.Accepted(); got < cfg.minAcks {
		return report, fmt.Errorf("%w (%d/%d): %w", ErrQuorum, got, cfg.minAcks, report.Failures())
	}
	return report, nil
}
