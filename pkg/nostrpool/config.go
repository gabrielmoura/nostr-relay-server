package nostrpool

import (
	"net/http"
	"time"
)

// Config concentra o ajuste fino. Relays herdam e podem sobrescrever via RelayOption.
type Config struct {
	Dialer          Dialer
	Header          http.Header
	Signer          Signer  // NIP-42
	Backoff         Backoff // reconexão, reinscrição e republicação
	DialTimeout     time.Duration
	MaxAttempts     int           // falhas seguidas até suspender; 0 = nunca
	Cooldown        time.Duration // pausa de um relay suspenso (nunca é removido)
	StableAfter     time.Duration // conexão mais curta que isso conta como falha
	PublishTimeout  time.Duration // por tentativa
	PublishAttempts int
	AggregateBuffer int
	Observers       []Observer
}

func defaultConfig() Config {
	return Config{
		Dialer:          GoNostrDialer{},
		Header:          http.Header{},
		Backoff:         Exponential{Initial: 500 * time.Millisecond, Max: time.Minute, Factor: 2, Jitter: 0.2},
		DialTimeout:     7 * time.Second,
		MaxAttempts:     MaxFailures,
		Cooldown:        5 * time.Minute,
		StableAfter:     30 * time.Second,
		PublishTimeout:  5 * time.Second,
		PublishAttempts: 3,
		AggregateBuffer: 256,
	}
}

// MaxFailures é o padrão de falhas seguidas antes de suspender um relay.
const MaxFailures = 5

type Option func(*Config)

func WithDialer(d Dialer) Option      { return func(c *Config) { c.Dialer = d } }
func WithHeader(h http.Header) Option { return func(c *Config) { c.Header = h.Clone() } }
func WithUserAgent(userAgent string) Option {
	return func(c *Config) {
		if c.Header == nil {
			c.Header = make(http.Header)
		}
		c.Header.Set("User-Agent", userAgent)
	}
}
func WithSigner(s Signer) Option         { return func(c *Config) { c.Signer = s } }
func WithBackoff(b Backoff) Option       { return func(c *Config) { c.Backoff = b } }
func WithObserver(o Observer) Option     { return func(c *Config) { c.Observers = append(c.Observers, o) } }
func WithAggregateBuffer(n int) Option   { return func(c *Config) { c.AggregateBuffer = max(n, 1) } }
func WithConfig(fn func(*Config)) Option { return fn }

type relayConfig struct {
	Config
	read, write bool
}

// RelayOption ajusta um relay específico.
type RelayOption func(*relayConfig)

// ReadOnly / WriteOnly seguem o modelo de marcadores do NIP-65.
func ReadOnly() RelayOption  { return func(c *relayConfig) { c.write = false } }
func WriteOnly() RelayOption { return func(c *relayConfig) { c.read = false } }

func RelayBackoff(b Backoff) RelayOption { return func(c *relayConfig) { c.Backoff = b } }
func RelaySigner(s Signer) RelayOption   { return func(c *relayConfig) { c.Signer = s } }
func RelayHeader(h http.Header) RelayOption {
	return func(c *relayConfig) { c.Header = h.Clone() }
}
