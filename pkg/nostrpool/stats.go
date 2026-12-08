package nostrpool

import "time"

type RelayStatus struct {
	URL          string    `json:"url"`
	Connected    bool      `json:"connected"`
	FailureCount int       `json:"failure_count"`
	LastError    string    `json:"last_error,omitempty"`
	State        State     `json:"state"`
	ConnectedAt  time.Time `json:"connected_at,omitzero"`
	Read         bool      `json:"read"`
	Write        bool      `json:"write"`
}

type PoolStats struct {
	Initialized     bool          `json:"initialized"`
	ConnectedRelays int           `json:"connected_relays"`
	TotalRelays     int           `json:"total_relays"`
	Relays          []RelayStatus `json:"relays"`
	Subscriptions   int           `json:"subscriptions"`
	Duplicates      uint64        `json:"duplicates"`
	Dropped         uint64        `json:"dropped"`
	Invalid         uint64        `json:"invalid"`
	SharedEvents    uint64        `json:"shared_events"`
}

// Status é um retrato do relay.
func (r *Relay) Status() RelayStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := RelayStatus{
		URL: r.url, Connected: r.conn != nil && alive(r.conn), FailureCount: r.failures,
		State: r.state, Read: r.cfg.read, Write: r.cfg.write,
	}
	if s.Connected {
		s.ConnectedAt = r.connectedAt
	}
	if r.lastErr != nil {
		s.LastError = r.lastErr.Error()
	}
	return s
}

func (p *Pool) Stats() PoolStats {
	relays := p.Relays()
	p.mu.Lock()
	subs := len(p.subs)
	p.mu.Unlock()
	st := PoolStats{
		Initialized: true, TotalRelays: len(relays), Relays: make([]RelayStatus, 0, len(relays)),
		Subscriptions: subs, Duplicates: p.duplicates.Load(), Dropped: p.dropped.Load(),
		Invalid: p.invalid.Load(), SharedEvents: p.store.shared.Load(),
	}
	for _, r := range relays {
		rs := r.Status()
		if rs.Connected {
			st.ConnectedRelays++
		}
		st.Relays = append(st.Relays, rs)
	}
	return st
}
