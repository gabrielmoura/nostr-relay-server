package magic

var defaultDetector = NewDetector(Types)

// Lookup returns the file type of data using the built-in Types.
func Lookup(data []byte) (*FileType, error) {
	return defaultDetector.Detect(data)
}

// LookupSync is equivalent to Lookup.
//
// Deprecated: use Lookup.
func LookupSync(data []byte) (*FileType, error) {
	return Lookup(data)
}

// LookupConfig is kept for backward compatibility.
//
// Deprecated: lookup is always sequential.
type LookupConfig struct {
	ConcurrencyEnabled bool
	WorkerCount        int
}

// LookupWithConfig ignores the configuration.
//
// Deprecated: use Lookup.
func LookupWithConfig(data []byte, _ LookupConfig) (*FileType, error) {
	return Lookup(data)
}
