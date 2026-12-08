package nostrpool

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type State string

const (
	StateConnecting State = "connecting"
	StateConnected  State = "connected"
	StateBackoff    State = "backoff"
	StateSuspended  State = "suspended"
	StateClosed     State = "closed"
)

// Relay é uma conexão supervisionada: uma goroutine disca, observa e reconecta.
type Relay struct {
	url    string
	cfg    relayConfig
	hub    *hub
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	tried  chan struct{} // fecha após a primeira tentativa
	kick   chan struct{}

	mu          sync.Mutex
	conn        Conn
	state       State
	changed     chan struct{} // fechado e recriado a cada transição
	failures    int
	lastErr     error
	connectedAt time.Time
}

func newRelay(ctx context.Context, url string, cfg relayConfig, h *hub) *Relay {
	ctx, cancel := context.WithCancel(ctx)
	return &Relay{
		url: url, cfg: cfg, hub: h, ctx: ctx, cancel: cancel,
		done: make(chan struct{}), tried: make(chan struct{}), kick: make(chan struct{}, 1),
		state: StateConnecting, changed: make(chan struct{}),
	}
}

func (r *Relay) URL() string { return r.url }

func (r *Relay) run() {
	var once sync.Once
	markTried := func() { once.Do(func() { close(r.tried) }) }
	defer close(r.done)
	defer markTried()
	defer r.transition(StateClosed, nil, nil)

	attempt := 0
	for r.ctx.Err() == nil {
		r.transition(StateConnecting, nil, nil)
		conn, err := r.dial()
		if err != nil {
			attempt++
			delay, state, kind := r.cfg.Backoff.Next(attempt), StateBackoff, RelayDialFailed
			if r.cfg.MaxAttempts > 0 && attempt >= r.cfg.MaxAttempts {
				delay, state, kind = r.cfg.Cooldown, StateSuspended, RelaySuspended
				err = fmt.Errorf("%w: %w", ErrMaxConnectFailure, err)
			}
			r.setFailures(attempt)
			r.transition(state, nil, err)
			markTried()
			r.hub.emit(Notification{Kind: kind, Relay: r.url, Attempt: attempt, Delay: delay, Err: err})
			r.wait(delay)
			continue
		}

		up := time.Now()
		select { // descarta kick antigo
		case <-r.kick:
		default:
		}
		r.setFailures(0)
		r.transition(StateConnected, conn, nil)
		markTried()
		r.hub.emit(Notification{Kind: RelayConnected, Relay: r.url})

		select {
		case <-r.ctx.Done():
			_ = conn.Close()
			return
		case <-conn.Done():
		}
		_ = conn.Close()
		if time.Since(up) >= r.cfg.StableAfter {
			attempt = 0
		}
		attempt++ // protege contra relay que aceita e derruba em loop
		delay := r.cfg.Backoff.Next(attempt)
		r.transition(StateBackoff, nil, nil)
		r.hub.emit(Notification{Kind: RelayDisconnected, Relay: r.url, Attempt: attempt, Delay: delay})
		r.wait(delay)
	}
}

func (r *Relay) dial() (Conn, error) {
	ctx, cancel := context.WithTimeout(r.ctx, r.cfg.DialTimeout)
	defer cancel()
	return r.cfg.Dialer.Dial(ctx, r.url, DialHooks{
		Header: r.cfg.Header,
		OnNotice: func(msg string) {
			r.hub.emit(Notification{Kind: RelayNotice, Relay: r.url, Message: msg})
		},
	})
}

func (r *Relay) wait(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-r.kick:
	case <-r.ctx.Done():
	}
}

func (r *Relay) setFailures(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failures = n
}

func (r *Relay) transition(s State, conn Conn, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state, r.conn = s, conn
	if err != nil {
		r.lastErr = err
	}
	if s == StateConnected {
		r.lastErr, r.connectedAt = nil, time.Now()
	}
	close(r.changed)
	r.changed = make(chan struct{})
}

// Await bloqueia até haver conexão viva, ctx encerrar ou o relay ser removido.
func (r *Relay) Await(ctx context.Context) (Conn, error) {
	for {
		r.mu.Lock()
		conn, changed := r.conn, r.changed
		r.mu.Unlock()
		if conn != nil && alive(conn) {
			return conn, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-r.done:
			return nil, ErrRelayClosed
		}
	}
}

func alive(c Conn) bool {
	select {
	case <-c.Done():
		return false
	default:
		return true
	}
}

// drop descarta uma conexão defeituosa. Idempotente entre chamadas concorrentes.
func (r *Relay) drop(c Conn) {
	r.mu.Lock()
	if r.conn == c {
		r.conn, r.state = nil, StateBackoff
		close(r.changed)
		r.changed = make(chan struct{})
	}
	r.mu.Unlock()
	_ = c.Close()
}

// Reconnect derruba a conexão atual ou encurta a espera em andamento.
func (r *Relay) Reconnect() {
	r.mu.Lock()
	conn := r.conn
	r.mu.Unlock()
	if conn != nil {
		r.drop(conn)
	}
	select {
	case r.kick <- struct{}{}:
	default:
	}
}
