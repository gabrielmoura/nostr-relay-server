package nostrpool

import (
	"context"
	"errors"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// PublishResult é o desfecho em um relay.
type PublishResult struct {
	Relay    string
	Attempts int
	Duration time.Duration
	Err      error
}

// Publish envia a um único relay, com reconexão, AUTH e novas tentativas.
func (r *Relay) Publish(ctx context.Context, ev nostr.Event) PublishResult {
	start := time.Now()
	res := PublishResult{Relay: r.url}
	for res.Attempts < max(r.cfg.PublishAttempts, 1) {
		res.Attempts++
		conn, err := r.publishOnce(ctx, ev)
		res.Err = err
		if err == nil || ctx.Err() != nil || errors.Is(err, ErrRelayClosed) {
			break
		}
		var rej *RejectedError
		switch {
		case errors.As(err, &rej):
			if !transient(rej.Reason) {
				res.Duration = time.Since(start)
				r.published(res)
				return res
			}
		case conn == nil: // não conectou a tempo; o supervisor segue tentando
		case !alive(conn) || !errors.Is(err, context.DeadlineExceeded):
			r.drop(conn) // falha de transporte; relay apenas lento não é derrubado
		}
		if res.Attempts >= r.cfg.PublishAttempts || !sleep(ctx, r.cfg.Backoff.Next(res.Attempts)) {
			break
		}
	}
	res.Duration = time.Since(start)
	r.published(res)
	return res
}

func (r *Relay) published(res PublishResult) {
	r.hub.emit(Notification{Kind: PublishDone, Relay: r.url, Attempt: res.Attempts, Err: res.Err})
}

func (r *Relay) publishOnce(ctx context.Context, ev nostr.Event) (Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, r.cfg.PublishTimeout)
	defer cancel()
	conn, err := r.Await(ctx)
	if err != nil {
		return nil, err
	}
	err = conn.Publish(ctx, ev)
	var rej *RejectedError
	if errors.As(err, &rej) && authRequired(rej.Reason) {
		if aerr := r.authOn(ctx, conn); aerr != nil {
			return conn, errors.Join(err, aerr)
		}
		err = conn.Publish(ctx, ev)
	}
	return conn, err
}

// Auth executa o NIP-42 com o signer configurado.
func (r *Relay) Auth(ctx context.Context) error {
	conn, err := r.Await(ctx)
	if err != nil {
		return err
	}
	return r.authOn(ctx, conn)
}

func (r *Relay) authOn(ctx context.Context, conn Conn) error {
	if r.cfg.Signer == nil {
		return ErrNoSigner
	}
	return conn.Auth(ctx, r.cfg.Signer)
}

// Count executa NIP-45 neste relay.
func (r *Relay) Count(ctx context.Context, filters nostr.Filters) (int64, error) {
	conn, err := r.Await(ctx)
	if err != nil {
		return 0, err
	}
	return conn.Count(ctx, filters)
}
