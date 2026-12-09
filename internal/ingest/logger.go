package ingest

import (
	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"go.uber.org/zap"
)

// logger returns the process logger or a no-op logger, so the package stays
// usable in tests and in the CLI before logging is initialized.
func logger() *zap.Logger {
	if log.Logger == nil {
		return zap.NewNop()
	}
	return log.Logger
}
