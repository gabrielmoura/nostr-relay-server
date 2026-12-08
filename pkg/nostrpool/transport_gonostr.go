package nostrpool

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/nbd-wtf/go-nostr"
)

// GoNostrDialer é o único ponto que conhece a conexão do go-nostr.
type GoNostrDialer struct{}

func (GoNostrDialer) Dial(ctx context.Context, url string, h DialHooks) (Conn, error) {
	opts := []nostr.RelayOption{nostr.WithRequestHeader(h.Header.Clone())}
	if h.OnNotice != nil {
		opts = append(opts, nostr.WithNoticeHandler(h.OnNotice))
	}
	r, err := nostr.RelayConnect(ctx, url, opts...)
	if err != nil {
		if r != nil {
			_ = r.Close() // libera o contexto interno
		}
		return nil, err
	}
	return &GoNostrConn{relay: r}, nil
}

type GoNostrConn struct {
	relay *nostr.Relay
	once  sync.Once
}

// Raw expõe o *nostr.Relay para operações não cobertas pelo pool.
func (c *GoNostrConn) Raw() *nostr.Relay     { return c.relay }
func (c *GoNostrConn) Done() <-chan struct{} { return c.relay.Context().Done() }

// Close protege contra uma corrida interna do go-nostr entre close() e a
// goroutine de escrita, que zera Relay.Connection e pode causar panic.
func (c *GoNostrConn) Close() (err error) {
	c.once.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				err = fmt.Errorf("go-nostr close: %v", v)
			}
		}()
		err = c.relay.Close()
	})
	return err
}

func (c *GoNostrConn) Subscribe(ctx context.Context, f nostr.Filters) (Stream, error) {
	sub, err := c.relay.Subscribe(ctx, f)
	if err != nil {
		return Stream{}, err
	}
	return Stream{Events: sub.Events, EOSE: sub.EndOfStoredEvents, Closed: sub.ClosedReason}, nil
}

func (c *GoNostrConn) Publish(ctx context.Context, ev nostr.Event) error {
	return c.confirm(c.relay.Publish(ctx, ev))
}

func (c *GoNostrConn) Auth(ctx context.Context, sign Signer) error {
	return c.confirm(c.relay.Auth(ctx, func(ev *nostr.Event) error { return sign(ctx, ev) }))
}

func (c *GoNostrConn) Count(ctx context.Context, f nostr.Filters) (int64, error) {
	n, _, err := c.relay.Count(ctx, f)
	return n, err
}

// confirm corrige duas ambiguidades do go-nostr: Publish retorna nil se a
// conexão cai antes do OK, e a rejeição vem apenas como texto "msg: ...".
func (c *GoNostrConn) confirm(err error) error {
	if err == nil {
		if c.relay.Context().Err() != nil {
			return ErrUnconfirmed
		}
		return nil
	}
	if reason, ok := strings.CutPrefix(err.Error(), "msg: "); ok {
		return &RejectedError{Reason: reason}
	}
	return err
}
