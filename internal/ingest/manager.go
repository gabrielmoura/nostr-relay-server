package ingest

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	json "github.com/gabrielmoura/nostr-relay-server/internal/jsonx"
	"github.com/gabrielmoura/nostr-relay-server/pkg/nostrpool"
	"github.com/nbd-wtf/go-nostr"
	"go.uber.org/zap"
)

// Relay worker states exposed by Status.
const (
	StateStopped      = "stopped"
	StateConnecting   = "connecting"
	StateConnected    = "connected"
	StateReconnecting = "reconnecting"
)

const (
	defaultInitialBackoff = time.Second
	defaultMaxBackoff     = 60 * time.Second
	connectTimeout        = 15 * time.Second
	stableConnection      = 30 * time.Second
)

// RelayStatus is the observable state of one remote relay worker.
type RelayStatus struct {
	URL         string    `json:"url"`
	State       string    `json:"state"`
	Connected   bool      `json:"connected"`
	LastError   string    `json:"last_error,omitempty"`
	ConnectedAt time.Time `json:"connected_at,omitempty"`
	LastEventAt time.Time `json:"last_event_at,omitempty"`
	Reconnects  int64     `json:"reconnects"`
	Received    int64     `json:"received"`
	Stored      int64     `json:"stored"`
	Duplicates  int64     `json:"duplicates"`
	Rejected    int64     `json:"rejected"`
	Uncertain   int64     `json:"uncertain"`
}

// Status is the aggregate snapshot served to the admin surface.
type Status struct {
	Enabled   bool           `json:"enabled"`
	Running   bool           `json:"running"`
	UserAgent string         `json:"user_agent"`
	Filters   []nostr.Filter `json:"filters"`
	Relays    []RelayStatus  `json:"relays"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// Manager owns one connection worker per configured relay and applies settings
// changes without restarting the process.
type Manager struct {
	store *Store
	sink  Sink

	initialBackoff time.Duration
	maxBackoff     time.Duration

	mu        sync.RWMutex
	settings  Settings
	spec      string
	workers   map[string]*relayWorker
	ctx       context.Context
	cancel    context.CancelFunc
	running   bool
	updatedAt time.Time
}

// ManagerOption customizes the manager, mainly for tests.
type ManagerOption func(*Manager)

// WithBackoff overrides the reconnection backoff bounds.
func WithBackoff(initial, max time.Duration) ManagerOption {
	return func(m *Manager) {
		if initial > 0 {
			m.initialBackoff = initial
		}
		if max > 0 {
			m.maxBackoff = max
		}
	}
}

// NewManager builds a manager. store may be nil to disable persistence.
func NewManager(store *Store, sink Sink, options ...ManagerOption) *Manager {
	m := &Manager{
		store:          store,
		sink:           sink,
		initialBackoff: defaultInitialBackoff,
		maxBackoff:     defaultMaxBackoff,
		workers:        make(map[string]*relayWorker),
	}
	for _, option := range options {
		if option != nil {
			option(m)
		}
	}
	return m
}

// Start applies the settings and starts workers when ingestion is enabled.
func (m *Manager) Start(ctx context.Context, settings Settings) error {
	if ctx == nil {
		return errors.New("ingest: nil context")
	}
	normalized, err := settings.Normalize()
	if err != nil {
		return err
	}

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return m.Apply(normalized)
	}
	m.ctx, m.cancel = context.WithCancel(ctx)
	m.settings = normalized
	m.spec = subscriptionSpec(normalized)
	m.running = true
	m.updatedAt = time.Now().UTC()
	m.mu.Unlock()

	m.reconcile()
	return nil
}

// Apply validates and persists the new settings, then reconciles the running
// workers. Persistence failures are returned before any runtime change so the
// operator never sees an applied change that would be lost on restart.
func (m *Manager) Apply(settings Settings) error {
	normalized, err := settings.Normalize()
	if err != nil {
		return err
	}

	if m.store != nil {
		if err := m.store.Save(normalized); err != nil {
			return err
		}
	}

	m.mu.Lock()
	previousSpec := m.spec
	m.settings = normalized
	m.spec = subscriptionSpec(normalized)
	m.updatedAt = time.Now().UTC()
	running := m.running
	m.mu.Unlock()

	if !running {
		return nil
	}
	if previousSpec != m.spec {
		m.restartAll()
		return nil
	}
	m.reconcile()
	return nil
}

// Stop cancels every worker and waits for their goroutines to exit.
func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	m.running = false
	cancel := m.cancel
	workers := m.detachWorkersLocked()
	m.cancel = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	for _, worker := range workers {
		worker.stop()
	}
}

// Settings returns the current normalized settings.
func (m *Manager) Settings() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneSettings(m.settings)
}

// Status returns a point-in-time snapshot for the admin panel.
func (m *Manager) Status() Status {
	m.mu.RLock()
	settings := cloneSettings(m.settings)
	running := m.running
	updatedAt := m.updatedAt
	workers := make([]*relayWorker, 0, len(m.workers))
	for _, worker := range m.workers {
		workers = append(workers, worker)
	}
	m.mu.RUnlock()

	relays := make([]RelayStatus, 0, len(workers))
	for _, worker := range workers {
		relays = append(relays, worker.status())
	}
	sort.Slice(relays, func(i, j int) bool { return relays[i].URL < relays[j].URL })

	return Status{
		Enabled:   settings.Enabled,
		Running:   running,
		UserAgent: settings.UserAgent,
		Filters:   settings.Filters,
		Relays:    relays,
		UpdatedAt: updatedAt,
	}
}

func (m *Manager) reconcile() {
	m.mu.Lock()
	desired := make(map[string]struct{})
	if m.settings.Enabled {
		for _, url := range m.settings.Relays {
			desired[url] = struct{}{}
		}
	}

	stopping := make([]*relayWorker, 0, len(m.workers))
	for url, worker := range m.workers {
		if _, keep := desired[url]; keep {
			continue
		}
		stopping = append(stopping, worker)
		delete(m.workers, url)
	}

	for url := range desired {
		if _, exists := m.workers[url]; exists {
			continue
		}
		worker := m.newWorkerLocked(url)
		m.workers[url] = worker
		// Start under the lock so a concurrent Stop always finds a running
		// goroutine to wait for.
		worker.start()
	}
	m.mu.Unlock()

	for _, worker := range stopping {
		worker.stop()
	}
}

func (m *Manager) restartAll() {
	m.mu.Lock()
	workers := m.detachWorkersLocked()
	m.mu.Unlock()

	for _, worker := range workers {
		worker.stop()
	}
	m.reconcile()
}

func (m *Manager) detachWorkersLocked() []*relayWorker {
	workers := make([]*relayWorker, 0, len(m.workers))
	for url, worker := range m.workers {
		workers = append(workers, worker)
		delete(m.workers, url)
	}
	return workers
}

func (m *Manager) newWorkerLocked(url string) *relayWorker {
	ctx, cancel := context.WithCancel(m.ctx)
	worker := &relayWorker{
		manager:   m,
		url:       url,
		userAgent: m.settings.UserAgent,
		filters:   append([]nostr.Filter(nil), m.settings.Filters...),
		ctx:       ctx,
		cancel:    cancel,
		done:      make(chan struct{}),
		state:     StateStopped,
	}
	return worker
}

func subscriptionSpec(settings Settings) string {
	encoded, err := json.Marshal(struct {
		UserAgent string         `json:"user_agent"`
		Filters   []nostr.Filter `json:"filters"`
	}{
		UserAgent: settings.UserAgent,
		Filters:   settings.Filters,
	})
	if err != nil {
		return settings.UserAgent
	}
	return string(encoded)
}

func cloneSettings(settings Settings) Settings {
	clone := settings
	clone.Relays = append([]string(nil), settings.Relays...)
	clone.Filters = append([]nostr.Filter(nil), settings.Filters...)
	return clone
}

type relayWorker struct {
	manager   *Manager
	url       string
	userAgent string
	filters   []nostr.Filter

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once

	mu          sync.RWMutex
	state       string
	lastError   string
	connectedAt time.Time
	lastEventAt time.Time

	received   atomic.Int64
	stored     atomic.Int64
	duplicates atomic.Int64
	rejected   atomic.Int64
	uncertain  atomic.Int64
	reconnects atomic.Int64
}

func (w *relayWorker) start() {
	go w.run()
}

func (w *relayWorker) stop() {
	w.once.Do(func() {
		w.cancel()
		<-w.done
	})
}

func (w *relayWorker) run() {
	defer close(w.done)

	attempt := 0
	for {
		if w.ctx.Err() != nil {
			w.setState(StateStopped)
			return
		}

		w.setState(StateConnecting)
		startedAt := time.Now()
		err := w.serve()
		if w.ctx.Err() != nil {
			w.setState(StateStopped)
			return
		}

		w.setError(err)
		if time.Since(startedAt) >= stableConnection {
			attempt = 0
		}
		w.setState(StateReconnecting)
		w.reconnects.Add(1)

		delay := backoffDelay(attempt, w.manager.initialBackoff, w.manager.maxBackoff)
		attempt++
		if !sleepContext(w.ctx, delay) {
			w.setState(StateStopped)
			return
		}
	}
}

func (w *relayWorker) serve() error {
	if pool := nostrpool.Default(); pool != nil {
		return w.servePool(pool)
	}
	return w.serveDirect()
}

// servePool keeps the ingest subscription on the process-wide relay pool. The
// subscription may be restarted independently, while the physical WebSocket
// stays available to stream and download consumers.
func (w *relayWorker) servePool(pool *nostrpool.Pool) error {
	if _, err := pool.Add(w.url); err != nil {
		return fmt.Errorf("add relay to pool: %w", err)
	}

	subscription, err := pool.Subscribe(w.ctx, nostr.Filters(w.filters), nostrpool.On(w.url), nostrpool.Label("ingest"))
	if err != nil {
		return fmt.Errorf("subscribe through pool: %w", err)
	}
	defer subscription.Close()

	poolRelay, ok := pool.Relay(w.url)
	if !ok {
		return fmt.Errorf("relay %q disappeared from pool", w.url)
	}
	w.setState(StateConnecting)
	wasConnected, everConnected := false, false
	updateConnectionState := func() {
		if poolRelay.Status().Connected {
			if !wasConnected {
				if everConnected {
					w.reconnects.Add(1)
				}
				w.markConnected()
				wasConnected = true
				everConnected = true
			}
			return
		}
		wasConnected = false
		w.setState(StateReconnecting)
	}
	updateConnectionState()
	statusTicker := time.NewTicker(250 * time.Millisecond)
	defer statusTicker.Stop()
	for {
		select {
		case <-w.ctx.Done():
			return nil
		case <-statusTicker.C:
			updateConnectionState()
		case <-subscription.Done():
			if err := subscription.Err(); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("pooled subscription closed: %w", err)
			}
			return nil
		case delivery, ok := <-subscription.Events():
			if !ok {
				if err := subscription.Err(); err != nil && !errors.Is(err, context.Canceled) {
					return fmt.Errorf("pooled subscription event stream closed: %w", err)
				}
				return nil
			}
			w.handleEvent(delivery.Event)
		}
	}
}

// serveDirect is retained for standalone ingest command/test execution, where
// no process-wide relay pool has been initialized.
func (w *relayWorker) serveDirect() error {
	header := http.Header{}
	header.Set("User-Agent", w.userAgent)

	relay := nostr.NewRelay(w.ctx, w.url, nostr.WithRequestHeader(header))
	defer func() {
		if closeErr := relay.Close(); closeErr != nil && w.ctx.Err() == nil {
			logger().Debug("ingest relay close failed", zap.String("relay", w.url), zap.Error(closeErr))
		}
	}()

	connectCtx, cancel := context.WithTimeout(w.ctx, connectTimeout)
	err := relay.Connect(connectCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}

	subscription, err := relay.Subscribe(w.ctx, w.filters)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	defer subscription.Unsub()

	w.markConnected()

	for {
		select {
		case <-w.ctx.Done():
			return nil
		case <-relay.Context().Done():
			return errors.New("relay connection closed")
		case <-subscription.Context.Done():
			return errors.New("subscription closed")
		case reason := <-subscription.ClosedReason:
			if reason == "" {
				reason = "no reason provided"
			}
			return fmt.Errorf("subscription closed by relay: %s", reason)
		case <-subscription.EndOfStoredEvents:
			// Stored events finished; the live stream continues on the same
			// subscription.
		case event, ok := <-subscription.Events:
			if !ok {
				return errors.New("subscription event stream closed")
			}
			w.handleEvent(event)
		}
	}
}

func (w *relayWorker) handleEvent(event *nostr.Event) {
	if event == nil {
		return
	}
	w.received.Add(1)
	w.mu.Lock()
	w.lastEventAt = time.Now().UTC()
	w.mu.Unlock()

	if w.manager.sink == nil {
		w.rejected.Add(1)
		return
	}

	outcome := w.manager.sink.Ingest(w.ctx, event)
	switch {
	case outcome.Rejected:
		w.rejected.Add(1)
	case outcome.Uncertain:
		w.uncertain.Add(1)
	case outcome.Duplicate:
		w.duplicates.Add(1)
	case outcome.Stored:
		w.stored.Add(1)
	}
}

func (w *relayWorker) setState(state string) {
	w.mu.Lock()
	w.state = state
	w.mu.Unlock()
}

func (w *relayWorker) setError(err error) {
	w.mu.Lock()
	if err == nil {
		w.lastError = ""
	} else {
		w.lastError = err.Error()
	}
	w.mu.Unlock()

	if err != nil {
		logger().Warn("ingest relay disconnected",
			zap.String("relay", w.url),
			zap.Error(err))
	}
}

func (w *relayWorker) markConnected() {
	w.mu.Lock()
	w.state = StateConnected
	w.lastError = ""
	w.connectedAt = time.Now().UTC()
	w.mu.Unlock()
}

func (w *relayWorker) status() RelayStatus {
	w.mu.RLock()
	state := w.state
	lastError := w.lastError
	connectedAt := w.connectedAt
	lastEventAt := w.lastEventAt
	w.mu.RUnlock()

	return RelayStatus{
		URL:         w.url,
		State:       state,
		Connected:   state == StateConnected,
		LastError:   lastError,
		ConnectedAt: connectedAt,
		LastEventAt: lastEventAt,
		Reconnects:  w.reconnects.Load(),
		Received:    w.received.Load(),
		Stored:      w.stored.Load(),
		Duplicates:  w.duplicates.Load(),
		Rejected:    w.rejected.Load(),
		Uncertain:   w.uncertain.Load(),
	}
}

func backoffDelay(attempt int, initial, maximum time.Duration) time.Duration {
	if initial <= 0 {
		initial = defaultInitialBackoff
	}
	if maximum <= 0 {
		maximum = defaultMaxBackoff
	}
	if maximum < initial {
		maximum = initial
	}
	if attempt < 0 {
		attempt = 0
	}

	delay := initial
	for step := 0; step < attempt; step++ {
		if delay >= maximum/2 {
			delay = maximum
			break
		}
		delay *= 2
	}
	if delay > maximum {
		delay = maximum
	}

	jitter := float64(delay) * 0.2
	return time.Duration(float64(delay) - jitter + rand.Float64()*2*jitter)
}

func sleepContext(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

var (
	globalMu      sync.RWMutex
	globalManager *Manager
)

// SetManager publishes the process-wide manager so the admin GraphQL surface
// can read status and apply settings. Passing nil disables admin control.
func SetManager(manager *Manager) {
	globalMu.Lock()
	globalManager = manager
	globalMu.Unlock()
}

// GetManager returns the process-wide manager, or nil when ingestion is not
// running in this process.
func GetManager() *Manager {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalManager
}
