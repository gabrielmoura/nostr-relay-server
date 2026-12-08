package nostrpool

import (
	"context"
	"net/http"

	"github.com/nbd-wtf/go-nostr"
)

// Signer assina eventos (usado no AUTH do NIP-42).
type Signer func(ctx context.Context, ev *nostr.Event) error

// Dialer isola o pool da biblioteca/transporte (Tor, mocks, outra lib).
type Dialer interface {
	Dial(ctx context.Context, url string, hooks DialHooks) (Conn, error)
}

type DialHooks struct {
	Header   http.Header
	OnNotice func(string)
}

// Conn é uma conexão viva. ctx de Dial vale só para o handshake.
type Conn interface {
	// Subscribe envia REQ; cancelar ctx envia CLOSE.
	Subscribe(ctx context.Context, filters nostr.Filters) (Stream, error)
	Publish(ctx context.Context, ev nostr.Event) error
	Auth(ctx context.Context, sign Signer) error
	Count(ctx context.Context, filters nostr.Filters) (int64, error)
	Done() <-chan struct{}
	Close() error
}

// Stream são os canais crus de uma inscrição. Events fecha quando ela termina.
type Stream struct {
	Events <-chan *nostr.Event
	EOSE   <-chan struct{}
	Closed <-chan string // motivo do CLOSED
}
