package nostrpool

import "time"

// Overflow define o comportamento com o consumidor lento.
type Overflow uint8

const (
	Block      Overflow = iota // contrapressão (padrão)
	DropNewest                 // descarta o que chegou
	DropOldest                 // descarta o mais antigo do buffer
)

type subConfig struct {
	label       string
	relays      []string // nil = todos, inclusive os adicionados depois
	buffer      int
	dedupSize   int
	overflow    Overflow
	aggregate   bool
	closeOnEOSE bool
	eoseTimeout time.Duration
	overlap     time.Duration
}

func defaultSubConfig() subConfig {
	return subConfig{
		label: "sub", buffer: 128, dedupSize: 8192,
		eoseTimeout: 10 * time.Second, overlap: 30 * time.Second,
	}
}

type SubOption func(*subConfig)

func Label(s string) SubOption { return func(c *subConfig) { c.label = s } }
func On(urls ...string) SubOption {
	return func(c *subConfig) { c.relays = append([]string{}, urls...) }
}
func Buffer(n int) SubOption          { return func(c *subConfig) { c.buffer = max(n, 1) } }
func DedupSize(n int) SubOption       { return func(c *subConfig) { c.dedupSize = n } }
func OnOverflow(o Overflow) SubOption { return func(c *subConfig) { c.overflow = o } }
func ToAggregate() SubOption          { return func(c *subConfig) { c.aggregate = true } }
func CloseOnEOSE() SubOption          { return func(c *subConfig) { c.closeOnEOSE = true } }

// EOSETimeout limita a espera pelo EOSE agregado; 0 desliga.
func EOSETimeout(d time.Duration) SubOption { return func(c *subConfig) { c.eoseTimeout = d } }

// ResumeOverlap é a folga subtraída de "since" ao reinscrever.
func ResumeOverlap(d time.Duration) SubOption { return func(c *subConfig) { c.overlap = d } }
