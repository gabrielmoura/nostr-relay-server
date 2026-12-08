package nostrpool

import (
	"context"

	"github.com/nbd-wtf/go-nostr"
)

type outcome uint8

const (
	stop outcome = iota
	retry
	refresh
	needAuth
	refused
)

// cursor guarda o progresso de um relay para retomar sem rebaixar o histórico.
type cursor struct {
	synced  bool // recebeu EOSE ao menos uma vez
	last    nostr.Timestamp
	attempt int
	authed  Conn
}

func (s *Subscription) work(ctx context.Context, r *Relay) {
	var cur cursor
	generation := -1
	for ctx.Err() == nil {
		conn, err := r.Await(ctx)
		if err != nil {
			return
		}
		filters, gen, refreshed := s.snapshot()
		if gen != generation {
			cur, generation = cursor{authed: cur.authed}, gen
		}
		switch s.consume(ctx, r, conn, s.resume(filters, cur), refreshed, &cur) {
		case stop:
			return
		case refresh:
			continue
		case refused:
			s.abandon(r.url)
			return
		case needAuth:
			// uma tentativa de AUTH por conexão evita loop
			if cur.authed != conn {
				cur.authed = conn
				actx, cancel := context.WithTimeout(ctx, r.cfg.PublishTimeout)
				err := r.authOn(actx, conn)
				cancel()
				if err == nil {
					continue
				}
				s.report(r.url, err)
			}
			s.abandon(r.url)
			return
		}
		cur.attempt++
		if !sleep(ctx, r.cfg.Backoff.Next(cur.attempt)) {
			return
		}
	}
}

// resume ajusta "since" só se o histórico veio completo: relays entregam do
// mais novo ao mais antigo, e um corte antes do EOSE deixaria buracos.
func (s *Subscription) resume(filters nostr.Filters, cur cursor) nostr.Filters {
	if !cur.synced {
		return filters
	}
	since := cur.last - nostr.Timestamp(s.cfg.overlap.Seconds())
	for i := range filters {
		if filters[i].Since == nil || *filters[i].Since < since {
			v := since
			filters[i].Since = &v
		}
	}
	return filters
}

func (s *Subscription) consume(ctx context.Context, r *Relay, conn Conn, filters nostr.Filters,
	refreshed <-chan struct{}, cur *cursor,
) outcome {
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := conn.Subscribe(subCtx, filters)
	if err != nil {
		if ctx.Err() != nil {
			return stop
		}
		s.report(r.url, err)
		r.drop(conn)
		return retry
	}
	eose := stream.EOSE
	for {
		select {
		case <-ctx.Done():
			return stop
		case <-refreshed:
			return refresh
		case <-conn.Done():
			return retry
		case reason := <-stream.Closed:
			return s.closedBy(r.url, reason)
		case ev, ok := <-stream.Events:
			if !ok {
				select {
				case reason := <-stream.Closed:
					return s.closedBy(r.url, reason)
				default:
					return retry
				}
			}
			s.deliver(ctx, r.url, ev, cur, eose != nil)
		case <-eose:
			s.drain(ctx, r.url, stream.Events, cur)
			eose = nil
			cur.synced, cur.attempt = true, 0
			if cur.last == 0 {
				cur.last = nostr.Now()
			}
			s.pool.hub.emit(Notification{Kind: SubEOSE, Relay: r.url, SubID: s.id})
			select {
			case s.acks <- r.url:
			default:
			}
			s.settle(r.url)
			if s.cfg.closeOnEOSE {
				return stop
			}
		}
	}
}

// drain entrega o que já está enfileirado antes de sinalizar o EOSE.
func (s *Subscription) drain(ctx context.Context, url string, events <-chan *nostr.Event, cur *cursor) {
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			s.deliver(ctx, url, ev, cur, true)
		default:
			return
		}
	}
}

func (s *Subscription) closedBy(url, reason string) outcome {
	s.pool.hub.emit(Notification{Kind: SubClosed, Relay: url, SubID: s.id, Message: reason})
	switch {
	case authRequired(reason):
		return needAuth
	case terminal(reason):
		return refused
	}
	return retry
}

func (s *Subscription) report(url string, err error) {
	s.pool.hub.emit(Notification{Kind: SubError, Relay: url, SubID: s.id, Err: err})
}

func (s *Subscription) deliver(ctx context.Context, url string, ev *nostr.Event, cur *cursor, stored bool) {
	// go-nostr valida a assinatura, mas não se o ID corresponde ao conteúdo.
	if ev == nil || !ev.CheckID() {
		s.pool.invalid.Add(1)
		return
	}
	cur.last = max(cur.last, min(ev.CreatedAt, nostr.Now())) // ignora datas futuras
	if !s.seen.add(ev.ID) {
		s.pool.duplicates.Add(1)
		return
	}
	d := Delivery{Event: s.pool.store.intern(ev), Relay: url, SubID: s.id, Stored: stored}
	switch s.cfg.overflow {
	case DropNewest:
		select {
		case s.sink <- d:
		default:
			s.drop()
		}
	case DropOldest:
		for ctx.Err() == nil {
			select {
			case s.sink <- d:
				return
			default:
			}
			select {
			case <-s.sink:
				s.drop()
			default:
			}
		}
	default:
		select {
		case s.sink <- d:
		case <-ctx.Done():
		}
	}
}

func (s *Subscription) drop() {
	s.dropped.Add(1)
	s.pool.dropped.Add(1)
}
