package nostrpool

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/nbd-wtf/go-nostr"
)

// Query coleta o histórico até o EOSE, deduplicado e do mais novo ao mais antigo.
// Se ctx expirar, devolve o parcial junto com o erro.
func (p *Pool) Query(ctx context.Context, filters nostr.Filters, opts ...SubOption) ([]*nostr.Event, error) {
	opts = append(slices.Clip(opts), func(c *subConfig) {
		c.closeOnEOSE, c.aggregate, c.overflow = true, false, Block
	})
	s, err := p.Subscribe(ctx, filters, opts...)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	var events []*nostr.Event
	for d := range s.Events() {
		events = append(events, d.Event)
	}
	slices.SortFunc(events, func(a, b *nostr.Event) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	if ctx.Err() != nil {
		return events, ctx.Err()
	}
	if err := s.Err(); err != nil && err != context.Canceled {
		return events, err
	}
	return events, nil
}

// QueryOne devolve o evento mais recente (útil para kinds substituíveis).
func (p *Pool) QueryOne(ctx context.Context, filter nostr.Filter, opts ...SubOption) (*nostr.Event, error) {
	events, err := p.Query(ctx, nostr.Filters{filter}, opts...)
	if len(events) > 0 {
		return events[0], nil
	}
	if err != nil {
		return nil, err
	}
	return nil, ErrNotFound
}

type CountResult struct {
	Count int64
	Err   error
}

// Count consulta cada relay (NIP-45). Não some: há sobreposição entre relays.
func (p *Pool) Count(ctx context.Context, filters nostr.Filters) map[string]CountResult {
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = make(map[string]CountResult)
	)
	for _, r := range p.Relays() {
		if !r.cfg.read {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := r.Count(ctx, filters)
			mu.Lock()
			defer mu.Unlock()
			out[r.url] = CountResult{n, err}
		}()
	}
	wg.Wait()
	return out
}
