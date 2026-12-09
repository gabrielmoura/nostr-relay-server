package nostrpool

// Fachada compatível com a API anterior (singleton).
// É o único arquivo que depende de config e log do projeto.

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/nbd-wtf/go-nostr"
	"go.uber.org/zap"
)

const legacyTimeout = 10 * time.Second

var (
	defaultMu   sync.RWMutex
	defaultPool *Pool
)

// Init cria o pool padrão. Relays que falharem seguem tentando em segundo plano.
func Init(ctx context.Context, relayURLs []string, opts ...Option) error {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultPool != nil {
		return nil
	}
	h := http.Header{}
	h.Set("User-Agent", config.Cfg.RelayInformation.Name+"/"+config.Cfg.RelayInformation.Version)
	h.Set("X-Nostr-Relay-Contact", config.Cfg.RelayInformation.Contact)

	poolOpts := []Option{WithHeader(h), WithObserver(ObserverFunc(logNotification))}
	p := New(ctx, append(poolOpts, opts...)...)
	var relays []*Relay
	for _, u := range relayURLs {
		r, err := p.Add(u)
		if err != nil {
			p.Close()
			return err
		}
		relays = append(relays, r)
	}
	defaultPool = p

	var firstErr error
	connected := 0
	for _, r := range relays {
		<-r.tried
		if st := r.Status(); st.Connected {
			connected++
		} else if firstErr == nil {
			r.mu.Lock()
			firstErr = r.lastErr
			r.mu.Unlock()
		}
	}
	if connected == 0 {
		return ErrNotRelayConnectedAll
	}
	return firstErr
}

func logNotification(n Notification) {
	switch n.Kind {
	case RelayDialFailed, RelaySuspended, SubError:
		log.Logger.Warn("nostrpool", zap.String("url", n.Relay), zap.Int("attempt", n.Attempt),
			zap.Duration("retry_in", n.Delay), zap.Error(n.Err))
	case RelayNotice, SubClosed:
		log.Logger.Warn("nostrpool", zap.String("url", n.Relay), zap.String("message", n.Message))
	}
}

// Default retorna o pool criado por Init (nil antes disso).
func Default() *Pool {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultPool
}

func Stats() PoolStats {
	if p := Default(); p != nil {
		return p.Stats()
	}
	return PoolStats{Relays: []RelayStatus{}}
}

// Subscribe entrega eventos por 10s e fecha o canal.
func Subscribe(filters nostr.Filters) (<-chan *nostr.Event, error) {
	p := Default()
	if p == nil {
		return nil, ErrPollNotInitialized
	}
	if p.Stats().ConnectedRelays == 0 {
		return nil, ErrNotRelayConnected
	}
	ctx, cancel := context.WithTimeout(context.Background(), legacyTimeout)
	s, err := p.Subscribe(ctx, filters)
	if err != nil {
		cancel()
		return nil, err
	}
	out := make(chan *nostr.Event, 128)
	go func() {
		defer cancel()
		defer close(out)
		for d := range s.Events() {
			select {
			case out <- d.Event:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}

// Publish retorna erro se qualquer relay falhar, como antes.
func Publish(ev *nostr.Event) error {
	p := Default()
	if p == nil {
		return ErrPollNotInitialized
	}
	ctx, cancel := context.WithTimeout(context.Background(), legacyTimeout)
	defer cancel()
	report, err := p.Publish(ctx, *ev)
	if err != nil {
		return err
	}
	return report.Failures()
}
