package nostrpool

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/nbd-wtf/go-nostr"
)

// Pool gerencia relays e inscrições. Todos os métodos são seguros para concorrência.
type Pool struct {
	cfg    Config
	hub    *hub
	ctx    context.Context
	cancel context.CancelFunc
	agg    chan Delivery
	store  eventStore
	seq    atomic.Uint64

	duplicates, dropped, invalid atomic.Uint64

	mu     sync.Mutex
	closed bool
	relays map[string]*Relay
	subs   map[*Subscription]struct{}
}

// New cria um pool; cancelar ctx encerra conexões e inscrições.
func New(ctx context.Context, opts ...Option) *Pool {
	cfg := defaultConfig()
	for _, o := range opts {
		o(&cfg)
	}
	ctx, cancel := context.WithCancel(ctx)
	return &Pool{
		cfg: cfg, hub: newHub(cfg.Observers), ctx: ctx, cancel: cancel,
		agg:    make(chan Delivery, cfg.AggregateBuffer),
		relays: make(map[string]*Relay),
		subs:   make(map[*Subscription]struct{}),
	}
}

// Observe registra um observer em tempo de execução.
func (p *Pool) Observe(o Observer) (remove func()) { return p.hub.add(o) }

// Events é o canal agregado das inscrições criadas com ToAggregate().
// Fecha apenas em Close.
func (p *Pool) Events() <-chan Delivery { return p.agg }

// Add registra um relay e conecta em segundo plano. Se já existir, o retorna.
func (p *Pool) Add(url string, opts ...RelayOption) (*Relay, error) {
	url = nostr.NormalizeURL(url)
	if url == "" {
		return nil, ErrNoRelays
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.ctx.Err() != nil {
		return nil, ErrPoolClosed
	}
	if r, ok := p.relays[url]; ok {
		return r, nil
	}
	cfg := relayConfig{Config: p.cfg, read: true, write: true}
	for _, o := range opts {
		o(&cfg)
	}
	r := newRelay(p.ctx, url, cfg, p.hub)
	p.relays[url] = r
	go r.run()
	for s := range p.subs {
		if s.cfg.relays == nil && cfg.read {
			s.attach(r)
		}
	}
	return r, nil
}

// Remove desconecta e esquece o relay.
func (p *Pool) Remove(url string) {
	url = nostr.NormalizeURL(url)
	p.mu.Lock()
	r, ok := p.relays[url]
	delete(p.relays, url)
	if ok {
		for s := range p.subs {
			s.detach(url)
		}
	}
	p.mu.Unlock()
	if ok {
		r.cancel()
		<-r.done
	}
}

func (p *Pool) Relay(url string) (*Relay, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.relays[nostr.NormalizeURL(url)]
	return r, ok
}

// Relays lista os relays ordenados por URL.
func (p *Pool) Relays() []*Relay {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.selectLocked(nil, func(*Relay) bool { return true })
}

func (p *Pool) selectLocked(urls []string, accept func(*Relay) bool) []*Relay {
	var out []*Relay
	if urls == nil {
		for _, r := range p.relays {
			if accept(r) {
				out = append(out, r)
			}
		}
	} else {
		for _, u := range urls {
			if r, ok := p.relays[nostr.NormalizeURL(u)]; ok && accept(r) && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	slices.SortFunc(out, func(a, b *Relay) int { return strings.Compare(a.url, b.url) })
	return out
}

// WaitConnected bloqueia até n relays conectarem.
func (p *Pool) WaitConnected(ctx context.Context, n int) error {
	relays := p.Relays()
	if n > len(relays) {
		return ErrNoRelays
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan error, len(relays))
	for _, r := range relays {
		go func() {
			_, err := r.Await(ctx)
			results <- err
		}()
	}
	for ok, seen := 0, 0; ok < n; seen++ {
		if seen == len(relays) {
			return ErrNotRelayConnected
		}
		select {
		case err := <-results:
			if err == nil {
				ok++
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// Close encerra tudo e fecha os canais. Idempotente.
func (p *Pool) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	relays := p.selectLocked(nil, func(*Relay) bool { return true })
	subs := make([]*Subscription, 0, len(p.subs))
	for s := range p.subs {
		subs = append(subs, s)
	}
	p.mu.Unlock()

	p.cancel()
	for _, s := range subs {
		<-s.done
	}
	for _, r := range relays {
		<-r.done
	}
	close(p.agg) // seguro: todos os produtores terminaram
}
