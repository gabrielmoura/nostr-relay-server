package nostrpool

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/nbd-wtf/go-nostr"
)

// Delivery é um evento com sua origem. Event é compartilhado e imutável.
type Delivery struct {
	Event  *nostr.Event
	Relay  string // primeiro relay que entregou
	SubID  string
	Stored bool // chegou antes do EOSE daquele relay
}

// Subscription é persistente: sobrevive a quedas até Close ou fim do ctx.
type Subscription struct {
	id     string
	pool   *Pool
	cfg    subConfig
	ctx    context.Context
	cancel context.CancelCauseFunc
	out    chan Delivery // nil quando ToAggregate
	sink   chan Delivery
	seen   *dedup
	eose   chan struct{}
	acks   chan string
	done   chan struct{}
	wg     sync.WaitGroup

	dropped atomic.Uint64

	mu         sync.Mutex
	stopped    bool
	eosed      bool
	filters    nostr.Filters
	refreshed  chan struct{}
	generation int
	workers    map[string]context.CancelFunc
	pending    map[string]struct{}
}

// Subscribe abre uma inscrição em todos os relays de leitura (ou nos de On).
func (p *Pool) Subscribe(ctx context.Context, filters nostr.Filters, opts ...SubOption) (*Subscription, error) {
	cfg := defaultSubConfig()
	for _, o := range opts {
		o(&cfg)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.ctx.Err() != nil {
		return nil, ErrPoolClosed
	}
	relays := p.selectLocked(cfg.relays, func(r *Relay) bool { return r.cfg.read })
	if len(relays) == 0 {
		return nil, ErrNoRelays
	}

	ctx, cancel := context.WithCancelCause(ctx)
	s := &Subscription{
		id:   cfg.label + "-" + strconv.FormatUint(p.seq.Add(1), 10),
		pool: p, cfg: cfg, ctx: ctx, cancel: cancel,
		seen: newDedup(cfg.dedupSize),
		eose: make(chan struct{}), acks: make(chan string, len(relays)+16), done: make(chan struct{}),
		filters: cloneFilters(filters), refreshed: make(chan struct{}),
		workers: make(map[string]context.CancelFunc), pending: make(map[string]struct{}),
	}
	if cfg.aggregate {
		s.sink = p.agg
	} else {
		s.out = make(chan Delivery, cfg.buffer)
		s.sink = s.out
	}
	for _, r := range relays {
		s.pending[r.url] = struct{}{}
	}
	for _, r := range relays {
		s.attach(r)
	}
	p.subs[s] = struct{}{}
	go s.supervise()
	return s, nil
}

func (s *Subscription) supervise() {
	stopPool := context.AfterFunc(s.pool.ctx, func() { s.cancel(ErrPoolClosed) })
	defer stopPool()
	if s.cfg.eoseTimeout > 0 {
		go func() {
			if sleep(s.ctx, s.cfg.eoseTimeout) {
				s.finishEOSE()
			}
		}()
	}
	<-s.ctx.Done()
	s.mu.Lock()
	s.stopped = true // impede novos workers antes do Wait
	s.mu.Unlock()
	s.wg.Wait()
	if s.out != nil {
		close(s.out)
	}
	s.pool.mu.Lock()
	delete(s.pool.subs, s)
	s.pool.mu.Unlock()
	close(s.done)
}

func (s *Subscription) ID() string { return s.id }

// Events é o canal próprio (nil com ToAggregate). Fecha ao encerrar.
func (s *Subscription) Events() <-chan Delivery { return s.out }

// EOSE fecha quando todos os relays iniciais terminam o histórico ou no timeout.
// Eventos históricos podem ainda estar no buffer de Events.
func (s *Subscription) EOSE() <-chan struct{} { return s.eose }

// RelayEOSE informa cada relay que enviou EOSE (descarta se ninguém ler).
func (s *Subscription) RelayEOSE() <-chan string { return s.acks }

// Done fecha após a limpeza completa; Err informa a causa.
func (s *Subscription) Done() <-chan struct{} { return s.done }
func (s *Subscription) Err() error            { return context.Cause(s.ctx) }
func (s *Subscription) Dropped() uint64       { return s.dropped.Load() }

// Pending lista relays que ainda não completaram o histórico.
func (s *Subscription) Pending() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.pending))
	for u := range s.pending {
		out = append(out, u)
	}
	slices.Sort(out)
	return out
}

// Close cancela e aguarda a limpeza.
func (s *Subscription) Close() {
	s.cancel(context.Canceled)
	<-s.done
}

// UpdateFilters troca os filtros a quente, mantendo canal e deduplicação.
func (s *Subscription) UpdateFilters(f nostr.Filters) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filters = cloneFilters(f)
	s.generation++
	close(s.refreshed)
	s.refreshed = make(chan struct{})
}

func (s *Subscription) snapshot() (nostr.Filters, int, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneFilters(s.filters), s.generation, s.refreshed
}

func (s *Subscription) attach(r *Relay) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.workers[r.url]; ok || s.stopped {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.workers[r.url] = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer cancel()
		s.work(ctx, r)
	}()
}

func (s *Subscription) detach(url string) {
	s.mu.Lock()
	if cancel, ok := s.workers[url]; ok {
		cancel()
		delete(s.workers, url)
	}
	s.mu.Unlock()
	s.settle(url)
}

// settle retira um relay da espera pelo EOSE.
func (s *Subscription) settle(url string) {
	s.mu.Lock()
	delete(s.pending, url)
	empty := len(s.pending) == 0
	s.mu.Unlock()
	if empty {
		s.finishEOSE()
	}
}

func (s *Subscription) finishEOSE() {
	s.mu.Lock()
	first := !s.eosed
	s.eosed = true
	if first {
		close(s.eose)
	}
	s.mu.Unlock()
	if first && s.cfg.closeOnEOSE {
		s.cancel(nil)
	}
}

// abandon trata a recusa definitiva de um relay.
func (s *Subscription) abandon(url string) {
	s.mu.Lock()
	delete(s.workers, url)
	none := len(s.workers) == 0
	s.mu.Unlock()
	if none {
		s.cancel(ErrRelaysClosedSub)
	}
	s.settle(url)
}

func cloneFilters(in nostr.Filters) nostr.Filters {
	out := make(nostr.Filters, len(in))
	for i, f := range in {
		out[i] = f.Clone()
	}
	return out
}
