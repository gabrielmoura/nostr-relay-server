package nostrpool

import (
	"sync"
	"time"
)

type Kind uint8

const (
	RelayConnected Kind = iota + 1
	RelayDisconnected
	RelayDialFailed
	RelaySuspended
	RelayNotice
	SubEOSE
	SubClosed // CLOSED vindo do relay
	SubError
	PublishDone
)

// Notification descreve um fato do ciclo de vida. Campos não usados ficam zerados.
type Notification struct {
	Kind    Kind
	Relay   string
	SubID   string
	Attempt int
	Delay   time.Duration
	Message string
	Err     error
}

// Observer é notificado de forma síncrona: não bloqueie dentro de Notify.
type Observer interface{ Notify(Notification) }

type ObserverFunc func(Notification)

func (f ObserverFunc) Notify(n Notification) { f(n) }

type hub struct {
	mu   sync.RWMutex
	next int
	obs  map[int]Observer
}

func newHub(initial []Observer) *hub {
	h := &hub{obs: make(map[int]Observer)}
	for _, o := range initial {
		h.add(o)
	}
	return h
}

func (h *hub) add(o Observer) (remove func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.next++
	id := h.next
	h.obs[id] = o
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.obs, id)
	}
}

func (h *hub) emit(n Notification) {
	h.mu.RLock()
	list := make([]Observer, 0, len(h.obs))
	for _, o := range h.obs {
		list = append(list, o)
	}
	h.mu.RUnlock()
	for _, o := range list {
		func() {
			defer func() { _ = recover() }() // observer com defeito não derruba o pool
			o.Notify(n)
		}()
	}
}
