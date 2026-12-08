package nostrpool

import (
	"runtime"
	"sync"
	"sync/atomic"
	"weak"

	"github.com/nbd-wtf/go-nostr"
)

// eventStore mantém uma única instância por ID entre inscrições (Flyweight).
// Referências fracas: o GC libera o evento quando nenhum consumidor o retém.
type eventStore struct {
	m      sync.Map // ID -> weak.Pointer[nostr.Event]
	shared atomic.Uint64
}

type storeKey struct {
	id  string
	ptr weak.Pointer[nostr.Event]
}

// intern exige ID já validado, senão um relay malicioso envenena o cache.
func (s *eventStore) intern(in *nostr.Event) *nostr.Event {
	if v, ok := s.m.Load(in.ID); ok {
		if ev := v.(weak.Pointer[nostr.Event]).Value(); ev != nil {
			s.shared.Add(1)
			return ev
		}
	}
	ev := new(nostr.Event)
	*ev = *in // cópia solta o envelope original
	ptr := weak.Make(ev)
	for {
		v, loaded := s.m.LoadOrStore(ev.ID, ptr)
		if !loaded {
			runtime.AddCleanup(ev, func(k storeKey) { s.m.CompareAndDelete(k.id, k.ptr) }, storeKey{ev.ID, ptr})
			return ev
		}
		old := v.(weak.Pointer[nostr.Event])
		if cur := old.Value(); cur != nil {
			s.shared.Add(1)
			return cur
		}
		s.m.CompareAndDelete(ev.ID, old)
	}
}
