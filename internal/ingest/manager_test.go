package ingest

import (
	"context"
	stdjson "encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/require"
)

type recordingSink struct {
	mu      sync.Mutex
	events  []*nostr.Event
	outcome Outcome
}

func (s *recordingSink) Ingest(_ context.Context, event *nostr.Event) Outcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
	return s.outcome
}

func (s *recordingSink) received() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

type relayObservation struct {
	userAgent string
	request   string
}

func newTestRelayServer(t *testing.T, handle func(conn *websocket.Conn, request *http.Request)) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		handle(conn, r)
	}))
	t.Cleanup(server.Close)

	return "ws://" + strings.TrimPrefix(server.URL, "http://")
}

// readREQ returns the raw REQ payload and the subscription id chosen by the
// client. It never fails the test: it runs inside the server goroutine.
func readREQ(conn *websocket.Conn) (payload []byte, subscriptionID string, ok bool) {
	_, payload, err := conn.Read(context.Background())
	if err != nil {
		return nil, "", false
	}

	var message []stdjson.RawMessage
	if err := stdjson.Unmarshal(payload, &message); err != nil || len(message) < 3 {
		return nil, "", false
	}
	var kind string
	if err := stdjson.Unmarshal(message[0], &kind); err != nil || kind != "REQ" {
		return nil, "", false
	}
	if err := stdjson.Unmarshal(message[1], &subscriptionID); err != nil || subscriptionID == "" {
		return nil, "", false
	}
	return payload, subscriptionID, true
}

func sendTestEvent(conn *websocket.Conn, subscriptionID string, event *nostr.Event) error {
	payload, err := stdjson.Marshal([]any{"EVENT", subscriptionID, event})
	if err != nil {
		return err
	}
	return conn.Write(context.Background(), websocket.MessageText, payload)
}

func signedTestEvent(t *testing.T) *nostr.Event {
	t.Helper()

	secret := nostr.GeneratePrivateKey()
	public, err := nostr.GetPublicKey(secret)
	require.NoError(t, err)

	event := &nostr.Event{
		PubKey:    public,
		CreatedAt: nostr.Now(),
		Kind:      1,
		Tags:      nostr.Tags{},
		Content:   "hello from remote relay",
	}
	require.NoError(t, event.Sign(secret))
	return event
}

func TestManagerConnectsSubscribesAndIngests(t *testing.T) {
	event := signedTestEvent(t)
	observations := make(chan relayObservation, 4)
	relayURL := newTestRelayServer(t, func(conn *websocket.Conn, request *http.Request) {
		payload, subscriptionID, ok := readREQ(conn)
		if !ok {
			return
		}
		observations <- relayObservation{
			userAgent: request.Header.Get("User-Agent"),
			request:   string(payload),
		}
		if err := sendTestEvent(conn, subscriptionID, event); err != nil {
			return
		}
		_, _, _ = conn.Read(context.Background())
	})

	sink := &recordingSink{outcome: Outcome{Stored: true}}
	manager := NewManager(nil, sink, WithBackoff(20*time.Millisecond, 40*time.Millisecond))
	t.Cleanup(manager.Stop)

	require.NoError(t, manager.Start(t.Context(), Settings{
		Enabled:   true,
		Relays:    []string{relayURL},
		Filters:   []nostr.Filter{{Kinds: []int{1}}},
		UserAgent: "ingest-test-agent",
	}))

	require.Eventually(t, func() bool { return sink.received() == 1 }, 5*time.Second, 10*time.Millisecond)

	observation := <-observations
	require.Equal(t, "ingest-test-agent", observation.userAgent)
	require.Contains(t, observation.request, `"kinds":[1]`)

	require.Eventually(t, func() bool {
		status := manager.Status()
		if len(status.Relays) != 1 {
			return false
		}
		relay := status.Relays[0]
		return relay.State == StateConnected && relay.Stored == 1 && relay.Received == 1
	}, 5*time.Second, 10*time.Millisecond)
}

func TestManagerReconnectsAfterRelayClosesConnection(t *testing.T) {
	event := signedTestEvent(t)
	var connections atomic.Int64
	relayURL := newTestRelayServer(t, func(conn *websocket.Conn, _ *http.Request) {
		connections.Add(1)
		_, subscriptionID, ok := readREQ(conn)
		if !ok {
			return
		}
		_ = sendTestEvent(conn, subscriptionID, event)
	})

	manager := NewManager(nil, &recordingSink{outcome: Outcome{Stored: true}}, WithBackoff(10*time.Millisecond, 20*time.Millisecond))
	t.Cleanup(manager.Stop)

	require.NoError(t, manager.Start(t.Context(), Settings{
		Enabled: true,
		Relays:  []string{relayURL},
		Filters: []nostr.Filter{{Kinds: []int{1}}},
	}))

	require.Eventually(t, func() bool { return connections.Load() >= 2 }, 5*time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool {
		status := manager.Status()
		return len(status.Relays) == 1 && status.Relays[0].Reconnects >= 1
	}, 5*time.Second, 10*time.Millisecond)
}

func TestManagerApplyDisablesAndPersists(t *testing.T) {
	closed := make(chan struct{}, 1)
	relayURL := newTestRelayServer(t, func(conn *websocket.Conn, _ *http.Request) {
		if _, _, ok := readREQ(conn); !ok {
			return
		}
		// Block until the client closes the connection.
		_, _, _ = conn.Read(context.Background())
		select {
		case closed <- struct{}{}:
		default:
		}
	})

	store := NewStore(filepath.Join(t.TempDir(), "ingest.json"))
	manager := NewManager(store, &recordingSink{}, WithBackoff(10*time.Millisecond, 20*time.Millisecond))
	t.Cleanup(manager.Stop)

	require.NoError(t, manager.Start(t.Context(), Settings{
		Enabled: true,
		Relays:  []string{relayURL},
		Filters: []nostr.Filter{{Kinds: []int{1}}},
	}))
	require.Eventually(t, func() bool {
		status := manager.Status()
		return len(status.Relays) == 1 && status.Relays[0].State == StateConnected
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, manager.Apply(Settings{Enabled: false, UserAgent: "custom"}))

	require.Eventually(t, func() bool { return len(manager.Status().Relays) == 0 }, 5*time.Second, 10*time.Millisecond)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("relay connection was not closed after disabling ingest")
	}

	stored, found, err := store.Load()
	require.NoError(t, err)
	require.True(t, found)
	require.False(t, stored.Enabled)
	require.Equal(t, "custom", stored.UserAgent)
}

func TestManagerApplyRejectsInvalidSettings(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "ingest.json"))
	manager := NewManager(store, &recordingSink{})
	t.Cleanup(manager.Stop)

	err := manager.Apply(Settings{Enabled: true, Relays: []string{"https://relay.example.com"}})
	require.Error(t, err)

	_, found, loadErr := store.Load()
	require.NoError(t, loadErr)
	require.False(t, found, "invalid settings must not be persisted")
}

func TestManagerStopClearsWorkers(t *testing.T) {
	relayURL := newTestRelayServer(t, func(conn *websocket.Conn, _ *http.Request) {
		if _, _, ok := readREQ(conn); !ok {
			return
		}
		_, _, _ = conn.Read(context.Background())
	})

	manager := NewManager(nil, &recordingSink{})
	require.NoError(t, manager.Start(t.Context(), Settings{
		Enabled: true,
		Relays:  []string{relayURL},
		Filters: []nostr.Filter{{Kinds: []int{1}}},
	}))

	manager.Stop()

	status := manager.Status()
	require.False(t, status.Running)
	require.Empty(t, status.Relays)
}

func TestBackoffDelayGrowsAndCaps(t *testing.T) {
	initial := 10 * time.Millisecond
	maximum := 80 * time.Millisecond

	first := backoffDelay(0, initial, maximum)
	require.GreaterOrEqual(t, first, 8*time.Millisecond)
	require.LessOrEqual(t, first, 12*time.Millisecond)

	capped := backoffDelay(20, initial, maximum)
	require.GreaterOrEqual(t, capped, 64*time.Millisecond)
	require.LessOrEqual(t, capped, 96*time.Millisecond)
}
