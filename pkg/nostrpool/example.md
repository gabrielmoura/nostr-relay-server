# Exemplo

```go
// Exemplo: conecta, inscreve, publica e recebe o próprio evento.
package main

import (
	"context"
	"log"
	"time"

	"github.com/gabrielmoura/nostr-relay-server/pkg/nostrpool"
	"github.com/nbd-wtf/go-nostr"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool := nostrpool.New(ctx, nostrpool.WithObserver(nostrpool.ObserverFunc(
		func(n nostrpool.Notification) {
			if n.Err != nil {
				log.Printf("%s: %v", n.Relay, n.Err)
			}
		})))
	defer pool.Close()

	for _, url := range []string{"wss://relay.damus.io", "wss://nos.lol"} {
		if _, err := pool.Add(url); err != nil {
			return err
		}
	}
	if err := pool.WaitConnected(ctx, 1); err != nil {
		return err
	}

	// Chave descartável; em produção, carregue de uma fonte segura.
	sk := nostr.GeneratePrivateKey()
	pk, err := nostr.GetPublicKey(sk)
	if err != nil {
		return err
	}

	sub, err := pool.Subscribe(ctx, nostr.Filters{{
		Authors: []string{pk},
		Kinds:   []int{nostr.KindTextNote},
	}})
	if err != nil {
		return err
	}
	defer sub.Close()

	ev := nostr.Event{
		PubKey:    pk,
		CreatedAt: nostr.Now(),
		Kind:      nostr.KindTextNote,
		Tags:      nostr.Tags{{"t", "nostrpool"}},
		Content:   "Olá, Nostr!",
	}
	if err := ev.Sign(sk); err != nil {
		return err
	}
	report, err := pool.Publish(ctx, ev)
	if err != nil {
		return err
	}
	log.Printf("aceito por %d de %d relays", report.Accepted(), len(report.Results))

	for {
		select {
		case d, ok := <-sub.Events():
			if !ok {
				return sub.Err()
			}
			log.Printf("recebido de %s: %s", d.Relay, d.Event.Content)
			return nil
		case url := <-sub.RelayEOSE():
			log.Printf("EOSE de %s", url)
		}
	}
}
```