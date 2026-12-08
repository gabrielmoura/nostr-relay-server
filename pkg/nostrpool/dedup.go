package nostrpool

import (
	"encoding/hex"
	"sync"
)

// dedup é um conjunto FIFO de tamanho fixo com chaves binárias de 32 bytes.
type dedup struct {
	mu   sync.Mutex
	size int
	next int
	ring [][32]byte
	set  map[[32]byte]struct{}
}

func newDedup(size int) *dedup {
	return &dedup{size: size, set: make(map[[32]byte]struct{})}
}

// add retorna true se o ID é inédito. size <= 0 desliga a deduplicação.
func (d *dedup) add(id string) bool {
	if d.size <= 0 {
		return true
	}
	var k [32]byte
	if len(id) != 64 {
		return false
	}
	if _, err := hex.Decode(k[:], []byte(id)); err != nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.set[k]; ok {
		return false
	}
	if len(d.ring) < d.size {
		d.ring = append(d.ring, k)
	} else {
		delete(d.set, d.ring[d.next])
		d.ring[d.next] = k
		d.next = (d.next + 1) % d.size
	}
	d.set[k] = struct{}{}
	return true
}
