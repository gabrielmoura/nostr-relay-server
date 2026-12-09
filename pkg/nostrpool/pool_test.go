package nostrpool

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

type fakeConn struct {
	d    *fakeDialer
	once sync.Once
	done chan struct{}
}

type fakeDialer struct {
	mu      sync.Mutex
	events  []*nostr.Event
	conns   []*fakeConn
	reqs    []nostr.Filters
	pubErrs []error
}

func (d *fakeDialer) Dial(context.Context, string, DialHooks) (Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := &fakeConn{d: d, done: make(chan struct{})}
	d.conns = append(d.conns, c)
	return c, nil
}

func (c *fakeConn) Subscribe(ctx context.Context, f nostr.Filters) (Stream, error) {
	c.d.mu.Lock()
	c.d.reqs = append(c.d.reqs, f)
	stored := append([]*nostr.Event{}, c.d.events...)
	c.d.mu.Unlock()
	ev, eose := make(chan *nostr.Event), make(chan struct{}, 1)
	go func() {
		defer close(ev)
		for _, e := range stored {
			cp := *e
			select {
			case ev <- &cp:
			case <-ctx.Done():
				return
			}
		}
		eose <- struct{}{}
		select {
		case <-ctx.Done():
		case <-c.done:
		}
	}()
	return Stream{Events: ev, EOSE: eose, Closed: make(chan string)}, nil
}

func (c *fakeConn) Publish(context.Context, nostr.Event) error {
	c.d.mu.Lock()
	defer c.d.mu.Unlock()
	if len(c.d.pubErrs) == 0 {
		return nil
	}
	err := c.d.pubErrs[0]
	c.d.pubErrs = c.d.pubErrs[1:]
	return err
}
func (c *fakeConn) Auth(context.Context, Signer) error                  { return nil }
func (c *fakeConn) Count(context.Context, nostr.Filters) (int64, error) { return 0, nil }
func (c *fakeConn) Done() <-chan struct{}                               { return c.done }
func (c *fakeConn) Close() error                                        { c.once.Do(func() { close(c.done) }); return nil }

func event(content string) *nostr.Event {
	e := &nostr.Event{Kind: 1, Content: content, CreatedAt: nostr.Now(), Tags: nostr.Tags{}}
	e.ID = e.GetID()
	return e
}

func setup(t *testing.T, d *fakeDialer, urls ...string) (*Pool, context.Context) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	p := New(ctx, WithDialer(d), WithBackoff(Schedule{time.Millisecond}))
	t.Cleanup(func() { p.Close(); cancel() })
	for _, u := range urls {
		if _, err := p.Add(u); err != nil {
			t.Fatal(err)
		}
	}
	return p, ctx
}

func TestQueryDedupAndInvalidID(t *testing.T) {
	forged := event("x")
	forged.Content = "adulterado"
	d := &fakeDialer{events: []*nostr.Event{event("a"), event("b"), forged}}
	p, ctx := setup(t, d, "wss://a.test", "wss://b.test")
	got, err := p.Query(ctx, nostr.Filters{{Kinds: []int{1}}})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d err %v", len(got), err)
	}
	again, _ := p.Query(ctx, nostr.Filters{{Kinds: []int{1}}})
	if len(again) != 2 || again[0] != got[0] {
		t.Fatal("flyweight deveria reutilizar a instância")
	}
	runtime.KeepAlive(got)
}

func TestSubscriptionsShareRelayConnection(t *testing.T) {
	d := &fakeDialer{events: []*nostr.Event{event("shared")}}
	p, ctx := setup(t, d, "wss://a.test")

	first, err := p.Subscribe(ctx, nostr.Filters{{Kinds: []int{1}}}, CloseOnEOSE())
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Subscribe(ctx, nostr.Filters{{Kinds: []int{0}}}, CloseOnEOSE())
	if err != nil {
		t.Fatal(err)
	}
	for range first.Events() {
	}
	for range second.Events() {
	}

	d.mu.Lock()
	connections, requests := len(d.conns), len(d.reqs)
	d.mu.Unlock()
	if connections != 1 || requests != 2 {
		t.Fatalf("connections=%d requests=%d, want one connection and two subscriptions", connections, requests)
	}
}

func TestPersistentSubResumesAfterDrop(t *testing.T) {
	d := &fakeDialer{events: []*nostr.Event{event("a")}}
	p, ctx := setup(t, d, "wss://a.test")
	s, err := p.Subscribe(ctx, nostr.Filters{{Kinds: []int{1}}})
	if err != nil {
		t.Fatal(err)
	}
	<-s.Events()
	<-s.EOSE()
	<-s.RelayEOSE()
	r, _ := p.Relay("wss://a.test")
	r.Reconnect()
	select {
	case <-s.RelayEOSE():
	case <-ctx.Done():
		t.Fatal("não reinscreveu")
	}
	d.mu.Lock()
	last := d.reqs[len(d.reqs)-1]
	d.mu.Unlock()
	if last[0].Since == nil {
		t.Fatal("deveria retomar com since")
	}
	s.Close()
	if _, ok := <-s.Events(); ok {
		t.Fatal("canal deveria estar fechado e sem duplicata")
	}
}

func TestPublishRetryAndReject(t *testing.T) {
	d := &fakeDialer{pubErrs: []error{ErrUnconfirmed}}
	p, ctx := setup(t, d, "wss://a.test")
	rep, err := p.Publish(ctx, *event("a"))
	if err != nil || rep.Results[0].Attempts != 2 {
		t.Fatalf("%+v %v", rep, err)
	}
	d.mu.Lock()
	d.pubErrs = []error{&RejectedError{"blocked: não"}}
	d.mu.Unlock()
	rep, err = p.Publish(ctx, *event("b"))
	if !errors.Is(err, ErrQuorum) || rep.Results[0].Attempts != 1 {
		t.Fatalf("%+v %v", rep, err)
	}
}

func TestAggregateDropOldestAndClose(t *testing.T) {
	d := &fakeDialer{events: []*nostr.Event{event("a"), event("b"), event("c")}}
	p, ctx := setup(t, d)
	p.cfg.AggregateBuffer = 1
	p.agg = make(chan Delivery, 1)
	if _, err := p.Add("wss://a.test"); err != nil {
		t.Fatal(err)
	}
	s, err := p.Subscribe(ctx, nostr.Filters{{}}, ToAggregate(), OnOverflow(DropOldest))
	if err != nil {
		t.Fatal(err)
	}
	<-s.EOSE()
	if s.Dropped() != 2 || (<-p.Events()).Event.Content != "c" {
		t.Fatal("política de descarte incorreta")
	}
	p.Close()
	if _, ok := <-p.Events(); ok {
		t.Fatal("agregado deveria fechar")
	}
}
